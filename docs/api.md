# API

Two surfaces, one implementation:

- **Console API** — `/api/...`, authenticated by the session cookie plus
  `X-CSRF-Token`, used by the embedded SPA.
- **Token API** — `/api/v1/...`, authenticated by
  `Authorization: Bearer wg_...` (or `X-API-Token`), filtered by the CIDR list of
  that token (`203.0.113.0/24`, `2001:db8::/32`).

Both speak JSON and never need a form post. Successful responses carry the
payload itself; collections use a `{ "items": [...], "total": N }` envelope, and
the run history adds the pagination echo:

```json
{ "items": [], "total": 128, "limit": 50, "offset": 0 }
```

Failures are always

```json
{ "error": { "code": "project_disabled", "message": "the project is disabled" } }
```

with `code` stable (see [error codes](#error-codes)) and `message` a
human-readable English string the SPA replaces with its own translation.

## Public endpoints

| Method | Path | Body / query | Notes |
| --- | --- | --- | --- |
| `GET` | `/healthz` | — | `200 {"status":"ok","database":true,"version":"..."}`, `503` when the database is unreachable. No auth; used by the healthcheck. |
| `GET` | `/api/session` | — | Mode, `authenticated`, `user` (or `null`), `keycloak` flag, `defaults` (`theme`, `locale`, `locales`, `themes`), `app` (`version`, `commit`) and — only when reCAPTCHA is configured — `recaptcha.site_key`. Also seeds `webgam_csrf`. |
| `POST` | `/api/session` | `{"login":"...","password":"...","captcha":"..."}` | Local login (`AUTH_METHOD=account`). Needs the `webgam_csrf` cookie seeded by the `GET` above, echoed in `X-CSRF-Token`. Sets `webgam_session`. |
| `DELETE` | `/api/session` | — | Logout (`AUTH_METHOD=account`). |
| `GET` | `/api/auth/keycloak/start` | — | Redirects to the identity provider. |
| `GET` | `/api/auth/keycloak/callback` | `?code=&state=` | Finishes the OIDC flow and redirects back into the SPA. |
| `GET` | `/api/auth/keycloak/logout` | — | Keycloak logout: clears the session and redirects (`302`) to the provider's `end_session_endpoint`. The local cookies are cleared even when the provider is unreachable. |
| `GET` | `/api/meta` | — | Name, version, commit, locales, themes, database name. |

## Console API

Requires the session cookie; mutating calls also require `X-CSRF-Token` equal to
the `webgam_csrf` cookie.

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/stats` | Dashboard counters: `projects`, `enabled_projects`, `running`, `runs_24h`, `failed_24h`, `token_active`, `active_tokens`, `auth_mode`, `gam_available`, `gam_version`, `database_ok`. |
| `GET` | `/api/gam` | GAM binary status: `available`, `path`, `version`, `checked_at`, `error`, `cached`. `?refresh=1` skips the ten-minute cache. |
| `POST` | `/api/gam/refresh` | Force a fresh `gam version` probe. |
| `GET` | `/api/projects` | Projects discovered in `gam.cfg` plus unmanaged/missing folders. |
| `POST` | `/api/projects` | `{"slug":"acme","admin_email":"admin@acme.example","customer_id":"C01abcd2e"}` — creates the folder and the `[acme]` section. |
| `GET` | `/api/projects/:slug` | One project. |
| `GET` | `/api/projects/:slug/limits` | The budgets a caller may use before starting anything: `timeout_seconds`, `run_timeout_max_seconds`, `run_output_max_bytes`, `artifacts_enabled`, `max_output_buffer_bytes`, `max_concurrent_runs`, `project_max_concurrent_runs`, `replay_events`, `batch_max_items`, `allow_raw_commands`. |
| `PATCH` | `/api/projects/:slug` | `{"admin_email":"...","customer_id":"...","enabled":false}` — omitted fields are untouched. |
| `DELETE` | `/api/projects/:slug` | Deletes a **disabled** project: the `gam.cfg` section and the cached row. `{"delete_files":true}` also purges the project folder. Answers `204`. Run history and audit rows are kept. |
| `POST` | `/api/projects/:slug/verify` | Runs `gam info domain`; returns `{"ok","exit_code","stdout","stderr","error"}`. |
| `GET` | `/api/projects/:slug/actions` | The preprogrammed GAM recipes with their parameters, steps, `destructive`, `requires_raw`, `min_timeout_seconds`, `timeout_ok` and — when blocked — `blocked_code` / `blocked_reason`. |
| `POST` | `/api/projects/:slug/actions/:action` | `{"params":{"user":"jane@example.com"},"confirmed":true}` — renders the recipe and starts one multi-step run. Answers `201` with the run. Destructive recipes need `confirmed: true`. |
| `GET` | `/api/projects/:slug/directory` | The users and groups behind the action parameter pickers: `{"users":[{"email","name"}],"groups":[{"email","name"}],"fetched_at","cached","truncated","error"}`. Cached for five minutes; `?refresh=1` bypasses the cache. A partial failure comes back in `error` while the other list is still returned. |
| `PUT` | `/api/projects/:slug/credentials/:kind` | Multipart upload (`file` field) of `client_secrets`, `service_account` or `oauth_token`; stored `0600`. |
| `DELETE` | `/api/projects/:slug/credentials/:kind` | Removes one credential file. |
| `GET` | `/api/projects/:slug/batches` | Batches of one project, newest first, without their items. `?limit=&offset=` |
| `POST` | `/api/projects/:slug/batches` | `{"argv_list":[["print","users"],["print","groups"]],"concurrency":1,"timeout_seconds":3600,"max_output_bytes":134217728,"stop_on_error":true}` — queues the commands and answers `201` with the batch. Each item is validated by the command guard when it starts, so one bad command fails its item, not the request. |
| `GET` | `/api/batches/:id` | One batch with its items: `status`, `concurrency`, `total`, the `queued`/`running`/`succeeded`/`failed`/`canceled` counts and, per item, `command`, `argv`, `status`, `run_id`, `exit_code`, `error`, `attempts`. |
| `POST` | `/api/batches/:id/cancel` | Stops taking new commands, cancels the runs in flight and marks everything still queued as canceled. |
| `POST` | `/api/batches/:id/retry` | `{"failed_only":true}` — queues the failed commands again (`false` repeats every command that did not succeed). `failed_only` defaults to `true`; the body is optional. Answers `201` with the batch. |
| `GET` | `/api/runs` | History, newest first. `?project=&status=&since=&limit=&offset=`; `since` returns only the runs with a greater id, which is what a polling client needs. |
| `POST` | `/api/runs` | `{"project":"acme","command":"print users","argv":["print","users"],"interactive":false,"timeout_seconds":3600,"max_output_bytes":134217728}` — `argv` wins over `command`. `timeout_seconds` is clamped to `run_timeout_max_seconds`; `max_output_bytes` is clamped to `run_output_max_bytes` and rejected when the artifacts are disabled. |
| `GET` | `/api/runs/:id` | One run, live or stored, with its progress: `output_truncated`, `output_complete`, `bytes_stdout`, `bytes_stderr`, `lines_stdout`, `lines_stderr`, `last_output_at`, `timeout_seconds`, `max_output_bytes`, `batch_id`. |
| `POST` | `/api/runs/:id/cancel` | SIGTERM to the process group, SIGKILL five seconds later. |
| `POST` | `/api/runs/:id/input` | `{"input":"y\n"}` — forwards a line to an interactive run. |
| `GET` | `/api/runs/:id/stream` | Server-Sent Events. `?since=<sequence>` resumes, from memory or from the event log. |
| `GET` | `/api/runs/:id/output/:stream` | Downloads `stdout` or `stderr` as `text/plain`. `Range`, `HEAD` and `If-Modified-Since` work; `X-Output-Source` is `artifact` or `transcript` and `X-Output-Complete` says whether the file holds everything GAM wrote. Answered from the artifact when it exists, from the stored transcript otherwise. Every download is audited. |
| `GET` | `/api/settings` | `{"values":{...},"defaults":{...},"locales":[...],"themes":[...]}` |
| `PUT` | `/api/settings` | The complete set of seven runtime settings in one body — a partial body fails validation (`invalid_request`), because the values that are sent replace the stored ones. Answers the same shape as `GET /api/settings` (`values`, `defaults`, `locales`, `themes`), so the form keeps its theme and language options after a save; the change is audited. |
| `GET` | `/api/tokens` | Every token without its secret, oldest first: `{"items":[...],"total":N}`. A revoked token stays with `active: false` and its `revoked_at`. A row is `id`, `name`, `labels`, `prefix`, `allowed_cidrs`, `has_allowlist`, `created_by`, `created_at`, `rotated_at`, `last_used_at`, `last_used_ip`, `revoked_at`, `active`. |
| `POST` | `/api/tokens` | `{"name":"ci","labels":["ci","monitoring"],"allowed_cidrs":["10.0.0.0/8"]}` — every field is optional: an empty `name` defaults to the prefix, empty CIDRs accept any address. A name is unique. Answers `201 {"token":{...},"secret":"wg_..."}`, the only response that ever carries `secret`. |
| `PATCH` | `/api/tokens/:id` | `{"name":"ci-2","labels":["ci"],"allowed_cidrs":[]}` — omitted fields are untouched and an empty `allowed_cidrs` clears the list. Answers `200` with the updated row; the secret keeps working. |
| `POST` | `/api/tokens/:id/rotate` | New secret, same name, labels and CIDRs. Answers `{"token":{...},"secret":"wg_..."}`; a revoked token cannot be rotated. |
| `DELETE` | `/api/tokens/:id` | Revoke: the row stays for the audit trail and the secret stops working immediately. Answers `204`. |
| `GET` | `/api/audit` | Audit trail, newest first. `?action=&project=&limit=&offset=`; each row is `id`, `at`, `operator`, `client_ip`, `action`, `project`, `target`, `detail`. |

## Token API

Same handlers, no cookies, no CSRF:

```
GET  /api/v1/health
GET  /api/v1/version
GET  /api/v1/projects
GET  /api/v1/projects/:slug
GET  /api/v1/projects/:slug/limits
GET  /api/v1/projects/:slug/actions
POST /api/v1/projects/:slug/actions/:action
GET  /api/v1/projects/:slug/batches
POST /api/v1/projects/:slug/batches
GET  /api/v1/runs
POST /api/v1/runs
GET  /api/v1/runs/:id
POST /api/v1/runs/:id/cancel
POST /api/v1/runs/:id/input
GET  /api/v1/runs/:id/stream
GET  /api/v1/runs/:id/output/:stream
GET  /api/v1/batches/:id
POST /api/v1/batches/:id/cancel
POST /api/v1/batches/:id/retry
```

The token API is read/execute only: deleting a project, credentials, settings,
tokens, the audit trail and the parameter directory are console-only. The
recipes themselves are reachable, destructive ones included — see
[security.md](security.md#preprogrammed-actions).

## Streaming

```
GET /api/v1/runs/42/stream?since=0
Content-Type: text/event-stream
```

```
retry: 2000

id: 1
event: snapshot
data: {"sequence":1,"type":"snapshot","status":"running","at":"2026-12-01T12:00:00Z"}

id: 2
event: stdout
data: {"sequence":2,"type":"stdout","stream":"stdout","data":"Getting all Users ...","at":"..."}

id: 3
event: status
data: {"sequence":3,"type":"status","status":"succeeded","exit_code":0,"at":"..."}

id: 4
event: end
data: {"sequence":4,"type":"end","status":"succeeded","exit_code":0,"at":"..."}
```

- Event types: `snapshot` (state marker for a run this server is not attached
  to), `stdout`, `stderr`, `meta`, `status`, `end`.
- `meta` carries the transcript lines the server writes itself: the `$ gam ...`
  line of each step, the wait between steps and the values scraped from the
  output. The same lines are appended to the stored `stdout`, so the history
  page shows the whole story.
- The SSE `id` is the sequence number; reconnect with `?since=<last id>` to
  resume without duplicates. A live run replays its in-memory window
  (`GAM_RUN_REPLAY_EVENTS`, 8192 events by default) and then follows the
  process. When `since` is older than the window, the events are replayed from
  `runs/<id>/events.jsonl` instead of from memory, so a reconnect after a long
  run is still lossless.
- Output is **coalesced**: the process's reads are buffered and published as one
  `stdout` frame (and one `stderr` frame) per 60 ms. A chatty command such as
  `show filelist` therefore costs a few frames per second instead of one per
  PTY read, and the browser keeps up. The sequencing rules do not change — the
  buffer is flushed before every `meta`, `status` and `end` frame, so a
  listener never sees a transcript out of order.
- A run that already finished on a previous process replays its event log (when
  it was spooled), then a `snapshot` and an `end` frame; a run with no event log
  answers with the snapshot and the end only. Read `GET /api/runs/:id` for the
  stored output and `GET /api/runs/:id/output/stdout` for the whole artifact.
- `end` carries `status`, `exit_code`, `error` and `truncated`; the stream
  closes right after it.
- `X-Accel-Buffering: no` is set so nginx does not buffer the frames.

## Examples

```bash
BASE=http://localhost:3000
TOKEN=wg_xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx

# list projects
curl -s -H "Authorization: Bearer $TOKEN" $BASE/api/v1/projects | jq '.items[].slug'

# start a run and follow it
ID=$(curl -s -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
      -d '{"project":"acme","command":"print users"}' \
      $BASE/api/v1/runs | jq -r .id)
curl -sN -H "Authorization: Bearer $TOKEN" $BASE/api/v1/runs/$ID/stream

# cancel it
curl -s -X POST -H "Authorization: Bearer $TOKEN" $BASE/api/v1/runs/$ID/cancel
```

```bash
# console login: the GET seeds webgam_csrf, the POST echoes it
curl -s -c jar -b jar $BASE/api/session >/dev/null
CSRF=$(awk '$6=="webgam_csrf"{print $7}' jar)
curl -s -c jar -b jar -X POST -H 'Content-Type: application/json' \
     -H "X-CSRF-Token: $CSRF" \
     -d '{"login":"admin","password":"..."}' $BASE/api/session
CSRF=$(awk '$6=="webgam_csrf"{print $7}' jar)

# a cookie-authenticated settings update
curl -s -b jar -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
     -X PUT -d '{"default_theme":"dark","default_locale":"en-US","gam_timeout_seconds":300,
               "gam_max_concurrent_runs":2,"gam_max_output_bytes":262144,
               "retention_days":30,"allow_raw_commands":true}' \
     $BASE/api/settings

# delete a disabled project, keeping its folder
curl -s -o /dev/null -w '%{http_code}\n' -b jar -H "X-CSRF-Token: $CSRF" \
     -X DELETE -H 'Content-Type: application/json' -d '{"delete_files":false}' \
     $BASE/api/projects/acme

# list the preprogrammed actions of a project
curl -s -b jar $BASE/api/projects/acme/actions | jq '.items[] | {id, available, destructive}'

# the parameter pickers: users and groups of the project
curl -s -b jar "$BASE/api/projects/acme/directory?refresh=1" \
     | jq '{users: (.users|length), groups: (.groups|length), truncated}'
```

```bash
# run a recipe with the API token and follow the transcript
ID=$(curl -s -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
      -d '{"params":{"user":"jane@example.com"}}' \
      $BASE/api/v1/projects/acme/actions/inspect-user | jq -r .id)
curl -sN -H "Authorization: Bearer $TOKEN" $BASE/api/v1/runs/$ID/stream
```

```bash
# a bulk export: three commands, one worker, a two hour timeout and a 128 MiB
# artifact each
BATCH=$(curl -s -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
      -d '{"argv_list":[["print","users"],["print","groups"],["print","aliases"]],
           "concurrency":1,"timeout_seconds":7200,"max_output_bytes":134217728,
           "stop_on_error":false}' \
      $BASE/api/v1/projects/acme/batches | jq -r .id)

# follow it without downloading anything
curl -s -H "Authorization: Bearer $TOKEN" $BASE/api/v1/batches/$BATCH \
     | jq '{status, total, queued, running, succeeded, failed}'

# download the whole CSV of the first command, resuming a broken transfer
curl -s -H "Authorization: Bearer $TOKEN" -o users.csv \
     $BASE/api/v1/runs/$(curl -s -H "Authorization: Bearer $TOKEN" \
       $BASE/api/v1/batches/$BATCH | jq -r '.items[0].run_id')/output/stdout
curl -s -H "Authorization: Bearer $TOKEN" -H 'Range: bytes=1024-2047' \
     -D - -o /dev/null $BASE/api/v1/runs/42/output/stdout | grep -i '^content-range'

# only the commands that failed
curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
     -d '{"failed_only":true}' $BASE/api/v1/batches/$BATCH/retry | jq .status
```

## Error codes

| Code | Status | Meaning |
| --- | --- | --- |
| `unauthorized` | 401 | No session cookie, or a missing/invalid token. |
| `invalid_credentials` | 401 | Wrong login or password. |
| `captcha_failed` | 400 / 403 | reCAPTCHA token missing, rejected or scored too low. |
| `rate_limited` | 429 | Too many failed logins inside the window. |
| `csrf_failed` | 403 | `X-CSRF-Token` missing or different from the `webgam_csrf` cookie. |
| `forbidden` / `ip_not_allowed` | 403 | Address outside the allow-lists, or a disabled capability. |
| `project_unknown` | 404 / 409 | No such project, or the folder is not ready (refresh the list). |
| `project_disabled` | 403 | The project is disabled in the console. |
| `project_enabled` | 409 | Deleting a project that is still enabled: disable it first. |
| `project_busy` | 409 | The project already has `project_max_concurrent_runs` runs in flight; the message names the limit. |
| `batch_finished` | 409 | A cancel or a retry arrived for a batch that is finished (or still running, for a retry). |
| `action_unknown` | 404 | No such preprogrammed action. |
| `action_blocked` | 409 | The recipe needs `GAM_ALLOW_RAW_COMMANDS=true`; the reason is in the message. |
| `run_finished` | 409 | Input or cancel arrived for a run that already ended. |
| `not_found` | 404 | Unknown resource, or an unknown API path (JSON, not the SPA shell). |
| `invalid_request` | 400 / 409 | Malformed body, bad argv, bad locale/theme, unknown credential kind — or, with 409, a `gam.cfg` section that already exists. |
| `gam_rejected` | 400 | The command guard refused the arguments (see [gam.md](gam.md#command-guard)). |
| `token_exists` / `token_missing` | 409 / 404 | A token with that name already exists, the id is unknown, or the token was revoked already. |
| `gam_missing` | 503 | No executable GAM binary was found. |
| `unavailable` | 503 | The database or the filesystem refused the operation. |
| `internal_error` | 500 | Unexpected failure; the request id is in the log. |

Every response carries `X-Request-Id`; the logs use the same value.
