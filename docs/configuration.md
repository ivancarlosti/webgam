# Configuration

Every variable is read once by `internal/config`; boot fails with **all**
problems listed at once. Nothing else in the code reads `os.Getenv` (the
Dockerfile and tests excepted).

## Public address

| Variable | Default | Notes |
|---|---|---|
| `APP_URL` | `http://localhost:3000` | Browser-facing URL; also the base of the OIDC redirect URI. |
| `APP_PORT` | `3000` | HTTP port inside the container. |
| `APP_TRUST_PROXY` | `false` | Trust `X-Forwarded-*`. Enable only behind your own proxy. |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error`. |
| `SESSION_TTL_HOURS` | `8` | 1–720. |

## Secrets

| Variable | Required | Notes |
|---|---|---|
| `ENCRYPTION_KEY` | yes | 32 bytes: 64 hex characters, base64 or raw. `openssl rand -base64 32`. Keys from the template are rejected. |

The key signs session and OAuth-state cookies (derived sub-keys) and protects any
secret stored in the database.

## Authentication

| Variable | Default | Notes |
|---|---|---|
| `AUTH_METHOD` | `account` | `none`, `account` or `keycloak`. |
| `ACCOUNT_LOGIN` | — | E-mail of the local operator (account mode). |
| `ACCOUNT_PASSWORD` | — | ≥ 12 characters, not a published placeholder. |
| `RECAPTCHA_CLIENTID` | — | Public site key; set together with the secret. |
| `RECAPTCHA_CLIENTSECRET` | — | Server-side verification secret. |
| `KEYCLOAK_BASE_URL` | — | e.g. `https://sso.example.com`. |
| `KEYCLOAK_REALM` | — | Realm name. |
| `KEYCLOAK_CLIENT_ID` | — | OIDC client. |
| `KEYCLOAK_CLIENT_SECRET` | — | Confidential client secret. |
| `KEYCLOAK_REDIRECT_URI` | `${APP_URL}/api/auth/callback` | Must be registered in the provider. |
| `KEYCLOAK_ACCOUNTS` | — | Allow-list: `admin@example.com,@example.com`. |

## Database (external)

| Variable | Default | Notes |
|---|---|---|
| `DB_HOST` | — | Required. `host.docker.internal` for a host database. |
| `DB_PORT` | `3306` | |
| `DB_DATABASE` | — | Required. |
| `DB_USERNAME` | — | Required. |
| `DB_PASSWORD` | — | Required. |
| `DB_SSL` | `false` | Adds `tls=skip-verify` (encrypted, certificate not verified). |

## GAM

| Variable | Default | Notes |
|---|---|---|
| `GAM_CONFIG_DIR` | `/data/gam` | `GAMCFGDIR`; holds `gam.cfg`, projects and installs. |
| `GAM_BIN` | `/opt/gam/current/gam` | Image binary, used when `/data/gam/current` is absent. |
| `GAM_GLIBC` | detected | Overrides `ldd --version` (tests, exotic hosts). |
| `GAM_UPDATE_REPO` | `GAM-team/GAM` | GitHub repository of the releases. |
| `GAM_UPDATE_CHECK_ENABLED` | `true` | `false` hides the banner and refuses the lookup. |
| `GAM_GITHUB_TOKEN` | — | Lifts the 60 requests/hour unauthenticated limit. |
| `GAM_RUN_TIMEOUT_MINUTES` | `30` | 1–1440. |
| `GAM_INTERACTIVE_TIMEOUT_MINUTES` | `15` | 1–1440. |
| `GAM_MAX_CONCURRENT_RUNS` | `2` | Hard ceiling for the settings page (1–16). |
| `GAM_MAX_OUTPUT_KB` | `2048` | Hard ceiling (64–65536). |
| `GAM_RETENTION_DAYS` | `30` | Run history and audit log. |
| `GAM_ALLOW_RAW_COMMANDS` | `true` | `false` restricts to read-only verbs. |
| `GAM_ALLOW_UNVERIFIED_UPDATE` | `false` | Never enable in production. |

## Interface defaults

| Variable | Default | Notes |
|---|---|---|
| `DEFAULT_LOCALE` | `en-US` | `en-US`, `pt-BR`, `es-MX`, `fr-FR`, `h-CN`, `hi-IN`, `ar-SA`. |
| `DEFAULT_THEME` | `system` | `light`, `dark`, `system`. |

## Runtime settings

The settings page (`/settings`) persists nine values in the `settings` table:
default locale and theme, both timeouts, concurrent runs, output cap, retention,
raw commands and update checks. Environment variables provide the defaults and
the ceilings: the page can only tighten them, never widen them.
