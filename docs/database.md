# Database

MariaDB 10.6+ or MySQL 8.0+, external to the container. The database holds the
state that is not in the mounted folder: project cache, run history, the API
token, runtime settings and the audit trail. Google credentials never reach it.

## Connection

`DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER`, `DB_PASSWORD`, `DB_TLS` — see
[configuration.md](configuration.md). The DSN is built with
`go-sql-driver/mysql`: `tcp`, `utf8mb4`, `parseTime`, UTC, 10 s connect timeout,
120 s read timeout, 60 s write timeout. The pool is capped at 20 open and 5 idle
connections, with a 30-minute max lifetime.

`DB_TLS`: `none` for a local socket/private network, `skip-verify` for MariaDB
with a self-signed certificate, `verify-full` for a provider with a valid chain.

## Migrations

`Migrate` runs on every start (`gorm.AutoMigrate` over seven models) and is
idempotent: it creates missing tables and adds missing columns, never drops
anything. There is no migration version table and no SQL file to apply by hand.

```
settings     key/value overrides of the runtime settings
projects     cache of the folders found in gam.cfg (gam.cfg stays the source of truth)
runs         one row per execution, with argv, status, exit code and output
batches      one request that queued several commands for one project
batch_items  the commands of a batch, with the run each one produced
api_tokens   the active token: hash, prefix, CIDR list, usage metadata
audit_logs   append-only trail of every mutation
```

## Tables

### `projects`

| Column | Type | Notes |
| --- | --- | --- |
| `slug` | `varchar(32)` unique | The folder name and the `gam.cfg` section. |
| `name`, `admin_email`, `customer_id`, `config_dir` | strings | Mirrors of the section, refreshed on every listing. |
| `enabled` | bool | Disables runs without touching `gam.cfg`. |
| `missing` | bool | The section exists but the folder does not. |
| `last_seen_at`, `created_at`, `updated_at` | timestamps | |

The table is a cache: deleting a row loses nothing but the `enabled` flag and
the timestamps, and the next listing rebuilds it from disk. Deleting a project
removes its row after the `gam.cfg` section is gone; run history and audit rows
are never cascaded.

### `runs`

`id`, `project_slug`, `command` (display), `argv_json` (exact vector), `status`
(`queued`, `running`, `succeeded`, `failed`, `canceled`), `exit_code`, `stdout`,
`stderr` (`mediumtext`), `truncated`, `interactive`, `error`, `operator`,
`client_ip`, `source` (`ui`/`api`), `started_at`, `finished_at`, `duration_ms`,
`created_at`, plus `action` and `steps_json` for a preprogrammed action:

- `action` is the recipe id (`inspect-user`), empty for a typed command;
- `steps_json` is the rendered plan — `[{"title","argv","command"}]` — so the run
  page can show exactly which invocations were executed. `argv_json` keeps the
  first step, `command` becomes `"<action> (N steps)"`.

The `stdout` column is the whole transcript: the `$ gam ...` header of each step,
the waits and the captured values are appended to it by the server, so the
stored run reads like the console did.

The progress columns separate the two budgets:

| Column | Meaning |
| --- | --- |
| `truncated`, `output_truncated` | The in-memory transcript lost bytes (`GAM_MAX_OUTPUT_BYTES`). `truncated` is the 1.x name and keeps its meaning; both are written. |
| `output_complete` | The artifact in `runs/<id>/` holds **everything** GAM wrote. `false` when the artifacts are disabled, when a stream hit `GAM_RUN_OUTPUT_MAX_BYTES`, or when a write failed. |
| `bytes_stdout`, `bytes_stderr` | Bytes GAM wrote, counted before the buffers drop anything. |
| `lines_stdout`, `lines_stderr` | Newlines seen plus one for an unfinished line. |
| `last_output_at` | The last chunk, so a watchdog can tell a slow command from a dead one. |
| `timeout_seconds`, `max_output_bytes` | The effective budgets of this run, after clamping. |
| `batch_id` | The batch that queued the run, when there is one. |

### `batches` and `batch_items`

`batches` holds one row per request: `project_slug`, `status` (`queued`,
`running`, `succeeded`, `failed`, `canceled`, `interrupted`), `concurrency`,
`timeout_seconds`, `max_output_bytes`, `stop_on_error`, `total`, `error`,
`operator`, `client_ip`, `source`, `created_at`, `started_at`, `finished_at`.

`batch_items` holds the commands: `batch_id`, `position`, `argv_json`,
`command`, `status` (`queued`, `running`, `succeeded`, `failed`, `canceled`),
`run_id`, `exit_code`, `error`, `attempts`, `created_at`, `started_at`,
`finished_at`.

The workers live in memory and the rows are what a restart leaves behind:
`Recover` marks a batch a previous process was running as `interrupted` and
fails the items that never finished, so nothing is silently retried. `retry`
reuses the stored argv, which is why the vector is kept next to the readable
command.

### `api_tokens`

`id`, `name` (unique), `labels` (comma separated lowercase tags), `prefix`
(display), `hash` (sha256, unique), `allowed_cidrs` (newline or comma
separated), `created_by`, `created_at`, `rotated_at`, `last_used_at`,
`last_used_ip`, `revoked_at`. The secret itself is never stored; a revoked row
stays and is excluded from authentication.

Release 1.x left the allow-list in a column GORM spelled `allowed_c_id_rs`; the
startup migration copies those values into `allowed_cidrs` and drops the old
column, so an upgrade never turns a restricted token into "any address".

### `settings`

`key` (primary), `value` (text), `updated_at`. Keys: `default_theme`,
`default_locale`, `gam_timeout_seconds`, `gam_max_concurrent_runs`,
`gam_max_output_bytes`, `retention_days`, `allow_raw_commands`.

### `audit_logs`

`at` (indexed), `operator`, `client_ip`, `action` (indexed), `project`,
`target`, `detail`. Append-only: the server never updates or deletes a row
except through retention pruning.

## Retention

The server prunes hourly: `runs` and `audit_logs` older than
`retention_days` are deleted. The setting starts at `GAM_RETENTION_DAYS`
(30 by default) and can be changed from the console without a restart; `0`
disables pruning entirely. Projects, tokens and settings are never pruned.

## Backup

The mounted `gam` folder is the irreplaceable half (credentials, `oauth2.txt`,
`gam.cfg`); the database is the disposable half — except the API token hash and
the audit trail. A logical dump covers it:

```bash
mysqldump --single-transaction --routines webgam > webgam.sql
```

Restoring an older dump invalidates tokens created after it: rotate the token
after a restore.

## Troubleshooting

| Symptom | Cause |
| --- | --- |
| `database: cannot connect to host:3306/db` | Wrong host/port from inside the container; `host.docker.internal` requires the compose `extra_hosts` entry. |
| `database: migration failed` | The user lacks `CREATE`/`ALTER` on the schema, or the charset is not `utf8mb4`. |
| `/healthz` returns 503 `degraded` | The ping failed; the server keeps serving reads but writes fail. |
| `Error 1045` | Wrong `DB_USER`/`DB_PASSWORD`, or the user is not allowed from that host. |
| `Error 1049 unknown database` | `DB_NAME` does not exist — the server creates tables, never the database. |
