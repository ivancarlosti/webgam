# Database

`webgam` uses an external MySQL 8 / MariaDB 10.6+ database. The container never
starts one; `docker/docker-compose.yml` points at `host.docker.internal` by
default.

## Connection

`internal/database.DSN` builds the DSN with `go-sql-driver/mysql`'s own config
struct, so a password containing `@`, `/` or `:` is safe:

```
user:pass@tcp(host:3306)/webgam?parseTime=true&loc=UTC&interpolateParams=true&charset=utf8mb4&collation=utf8mb4_unicode_ci
```

`DB_SSL=true` adds `tls=skip-verify` (TLS without certificate verification).
`loc=UTC` and GORM's `NowFunc` keep every timestamp in UTC.

Pool: 25 open / 5 idle connections, 30-minute maximum lifetime, 5-minute idle
timeout. `Open` retries fifteen times, two seconds apart, so the container can
start before the database is ready.

## Schema

`AutoMigrate` runs on every boot and only adds columns and indexes.

| Table | Purpose |
|---|---|
| `settings` | Key/value runtime settings (`key` is a MySQL reserved word and is always quoted). |
| `projects` | One row per GAM section, with `config_dir`, `drive_dir`, auth mode and state. |
| `runs` | One row per execution: argv (JSON), status, exit code, timings, capped output. |
| `jobs` | Recurring commands and their schedule state. |
| `api_tokens` | Name, prefix and SHA-256 hash of each bearer token. |
| `audit_logs` | Operator, address, action, target, JSON detail. |
| `gam_installs` | Registered GAM versions (image and downloads). |

`runs.output`, `audit_logs.detail`, `settings.value` and the job/project text
columns use `MEDIUMTEXT`/`TEXT`: a long `print users` output exceeds MySQL's 64 KB
`TEXT` limit, and the application cap (`GAM_MAX_OUTPUT_KB`) sits below 16 MB.

## Retention

A maintenance goroutine runs at boot and every six hours:

- deletes terminal runs finished before `retention_days`;
- deletes audit entries older than the same window;
- never touches a run that is still queued or running.

The settings page can lower or raise the window up to 3650 days.

## Backups

The database holds the audit trail and the run history; `/data/gam` holds the
credentials and GAM itself. Back both up:

```bash
mysqldump --single-transaction webgam | gzip > webgam-$(date +%F).sql.gz
docker run --rm -v webgam-data:/data -v "$PWD":/backup alpine \
  tar czf /backup/webgam-data-$(date +%F).tgz -C /data .
```

Restoring `/data/gam` restores the projects, the credentials and the GAM binary;
the database restores the history and the settings.
