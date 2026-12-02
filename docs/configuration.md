# Configuration

Everything is read from the environment at start (`internal/config`), with
`.env` and `docker/.env` loaded first when present — a missing file is not an
error, which is how the image runs with compose's `env_file`. Invalid values are
reported all at once, so a bad deployment fails on the first start instead of on
the first request:

```
invalid configuration:
  - ENCRYPTION_KEY: must decode to at least 32 bytes
  - DB_HOST: required
```

Boolean values accept `1/0`, `true/false`, `yes/no`, `on/off`. CIDR lists are
comma separated and accept IPv4 and IPv6 (`10.0.0.0/8,2001:db8::/32`).

## Application

| Variable | Default | Meaning |
| --- | --- | --- |
| `APP_URL` | `http://localhost:3000` | Public URL, no trailing slash. `https://` turns on `Secure` cookies and is required for a correct Keycloak redirect. |
| `APP_PORT` | `3000` | Listening port; the healthcheck probes the same port. |
| `APP_TRUST_PROXY` | `false` | Honour `X-Forwarded-For` from `TRUSTED_PROXIES`. |
| `TRUSTED_PROXIES` | empty | CIDR list of proxies. Required when `APP_TRUST_PROXY=true`, otherwise client IPs (and the API allow-lists) can be spoofed. |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |
| `ENCRYPTION_KEY` | — | Base64 of at least 32 random bytes (`openssl rand -base64 32`). Signs session cookies; rotating it signs everyone out. |
| `SESSION_TTL_HOURS` | `12` | Login lifetime, 1–720. |
| `DEFAULT_LOCALE` | `en-US` | `en-US`, `pt-BR`, `es-ES`, `fr-FR`, `zh-CN`, `hi-IN`, `ar-SA`. |
| `DEFAULT_THEME` | `system` | `system`, `light` or `dark`. |

`APP_URL`, `ENCRYPTION_KEY`, `DEFAULT_LOCALE`, `DEFAULT_THEME` and `LOG_LEVEL`
are validated at start; a visitor's own language and theme choices are stored in
the browser and win over the defaults.

## Database

| Variable | Default | Meaning |
| --- | --- | --- |
| `DB_HOST` | — | MariaDB/MySQL host. `host.docker.internal` reaches the Docker host through the compose `extra_hosts` entry. |
| `DB_PORT` | `3306` | Port. |
| `DB_NAME` | — | Database name; it must exist. |
| `DB_USER` | — | User. |
| `DB_PASSWORD` | — | Password; a placeholder such as `CHANGE_ME` is rejected. |
| `DB_TLS` | `none` | `none`, `skip-verify` or `verify-full`. MariaDB with a self-signed certificate needs `skip-verify`. |

## Authentication

| Variable | Default | Meaning |
| --- | --- | --- |
| `AUTH_METHOD` | `account` | `none`, `account` or `keycloak`. See [authentication.md](authentication.md). |
| `ACCOUNT_LOGIN` | empty | Operator login; required for `account`. |
| `ACCOUNT_PASSWORD` | empty | At least 12 characters, no placeholder; required for `account`. |
| `RECAPTCHA_SITE_KEY` / `RECAPTCHA_SECRET_KEY` | empty | Optional reCAPTCHA v2/v3 on the login form; set both or neither. |
| `KEYCLOAK_ISSUER` | empty | Issuer **URL**, not a realm name: `https://<host>/realms/<realm>` (Keycloak ≥17) or `https://<host>/auth/realms/<realm>` (≤16). Must start with `http://`/`https://` and be reachable from the container. |
| `KEYCLOAK_CLIENT_ID` / `KEYCLOAK_CLIENT_SECRET` | empty | Confidential OIDC client; the secret is used server-side only. |
| `KEYCLOAK_ACCOUNTS` | empty | Comma separated subjects/emails/usernames allowed in; empty allows everyone the provider authenticates. |
| `KEYCLOAK_POST_LOGOUT_REDIRECT_URI` | empty | Where the provider sends the browser after the logout; it must also be registered in the client's *Valid post logout redirect URIs*. Empty omits the parameter, so the user stays on the provider's logged-out page. |

Keycloak has no counterpart in the console UI: the realm is part of
`KEYCLOAK_ISSUER`. The step-by-step client setup is in
[authentication.md](authentication.md#configuring-keycloak).

## GAM

| Variable | Default | Meaning |
| --- | --- | --- |
| `GAM_BIN` | empty | Absolute path overriding binary discovery. Empty resolves `/opt/gam/current/gam`, then `/opt/gam/gam`, then `gam` from `PATH`. |
| `GAM_TIMEOUT_SECONDS` | `300` | Default wall-clock limit of one execution, 5–`GAM_RUN_TIMEOUT_MAX`. A caller may ask for a longer one per run, up to that ceiling. |
| `GAM_RUN_TIMEOUT_MAX` | `14400` | Ceiling of a per-run `timeout_seconds`, 5–86400. It must be at least `GAM_TIMEOUT_SECONDS`; a request above it is clamped, never rejected. |
| `GAM_MAX_CONCURRENT_RUNS` | `2` | GAM processes across all projects, 1–16. A run that finds no free slot is queued, never dropped. |
| `GAM_PROJECT_MAX_CONCURRENT_RUNS` | `1` | Runs one project may have in flight at the same time, 1–16, never above `GAM_MAX_CONCURRENT_RUNS`. Keep it at 1 unless the project uses a service account: GAM writes `cache/` inside the configuration folder and rewrites `oauth2.txt` when it refreshes a token. A refused run answers `409 project_busy` with the limit in the message. |
| `GAM_MAX_OUTPUT_BYTES` | `262144` | Bytes of stdout/stderr kept **in memory** per stream, 4096 – 67108864; beyond it the transcript is flagged `truncated`. This is what the console renders. |
| `GAM_RUN_OUTPUT_MAX_BYTES` | `268435456` | Bytes of stdout/stderr spooled **per run and per stream** to `runs/<id>/`, 0 – 4294967296. `0` disables the artifacts and keeps only the transcript. `max_output_bytes` on a run or a batch may lower it, never raise it. |
| `GAM_RUN_REPLAY_EVENTS` | `8192` | Events of one run kept in memory for the SSE replay, 1–1048576. Beyond the window the replay is read from `runs/<id>/events.jsonl`. |
| `GAM_BATCH_MAX_ITEMS` | `100` | Commands one batch may queue, 1–1000. |
| `GAM_ALLOW_RAW_COMMANDS` | `true` | `false` restricts the console and the API to the read-only families listed in [gam.md](gam.md#command-guard). |
| `GAM_RETENTION_DAYS` | `30` | Finished runs, their artifact folders and audit entries older than this are pruned hourly; `0` keeps everything. |
| `WEBGAM_CHOWN_DATA` | `true` | Image only: hand `GAM_CONFIG_DIR` to UID 10001 on start, then drop privileges. Set `false` when the folder is already owned by 10001. |

`GAM_TIMEOUT_SECONDS`, `GAM_MAX_CONCURRENT_RUNS` and `GAM_MAX_OUTPUT_BYTES` are
defaults a stored setting can override; the ceilings above are deployment
policy and need a restart, which is why the console shows them as read-only.

## Runtime settings

Seven of the values above can be changed from Settings without a restart:
`default_theme`, `default_locale`, `gam_timeout_seconds`,
`gam_max_concurrent_runs`, `gam_max_output_bytes`, `retention_days` and
`allow_raw_commands`. They are stored in the `settings` table, which overrides
the environment; the environment values keep showing as the defaults. `PUT
/api/settings` replaces all seven at once, so a partial body is rejected — the
console always sends the whole set. Saving the defaults back restores the
environment behaviour, because whatever is saved is what the server uses. Every
change lands in the audit log.

## Health

| Endpoint | Auth | Purpose |
| --- | --- | --- |
| `GET /healthz` | none | `200` when the database answered; used by the container healthcheck. |
| `GET /api/v1/health` | token | The same probe for automation, plus `running` and `version`; `503` when the database is down. |
