# webgam

A web GUI for [GAM](https://github.com/GAM-team/GAM), the Google Workspace admin
CLI, packaged as a single container.

`webgam` gives every Google Workspace project its own GAM section and credential
directory, runs commands without a shell, streams their output to the browser,
accepts interactive input (OAuth verification codes, confirmations), schedules
recurring commands and can update the bundled GAM binary from the UI after
verifying the release digest.

- **Stack:** Go 1.27 + Gin + GORM, an embedded Vue 3 / Vite / Tailwind SPA,
  external MariaDB/MySQL.
- **Auth:** `none`, a local account with optional reCAPTCHA, or Keycloak (OIDC)
  with an allow-list; API tokens for scripts.
- **Interface:** seven locales (including Arabic, RTL), light/dark/system themes.
- **Runtime:** Debian slim (GAM is a glibc PyInstaller binary), non-root UID
  10001, read-only root filesystem, only `/data/gam` writable. The entrypoint
  hands a data volume owned by another UID to 10001 and drops privileges before
  the server starts; the compose file does the same handover in a one-shot
  `data-init` service and pins the app to UID 10001.

## Quick start

```bash
cd docker
cp .env.example .env          # fill in every CHANGE_ME value
openssl rand -base64 32       # -> ENCRYPTION_KEY
docker compose up -d
```

Open `http://localhost:3000`, sign in, create a project, upload
`client_secrets.json` (OAuth) or `oauth2service.json` (service account), then use
the console.

The database must already exist: create the schema once and let the container
run its migrations on boot.

```sql
CREATE DATABASE webgam CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE USER 'webgam'@'%' IDENTIFIED BY '…';
GRANT ALL PRIVILEGES ON webgam.* TO 'webgam'@'%';
```

## Documentation

| Document | Contents |
|---|---|
| [docs/setup.md](docs/setup.md) | Deployment, reverse proxy, first project |
| [docs/configuration.md](docs/configuration.md) | Every environment variable |
| [docs/authentication.md](docs/authentication.md) | The three auth modes, reCAPTCHA, OIDC, API tokens |
| [docs/gam.md](docs/gam.md) | The multi-project model, gam.cfg editing, runner, guard |
| [docs/updating-gam.md](docs/updating-gam.md) | Build-time fetch and runtime updates/rollback |
| [docs/database.md](docs/database.md) | Schema, pool, migrations, retention |
| [docs/api.md](docs/api.md) | REST endpoints and the SSE stream |
| [docs/development.md](docs/development.md) | Local build, dev server, Docker |
| [docs/testing.md](docs/testing.md) | Go tests, i18n gate, image smoke tests |
| [docs/i18n.md](docs/i18n.md) | Catalogs, parity checker, RTL |
| [docs/branding.md](docs/branding.md) | Name, logo, colours |

## Security posture

- No shell is ever invoked: the console tokenises argv itself and rejects
  `select`, `config … save` and control characters.
- The project section is pinned through `GAMCFGSECTION`; GAM therefore refuses a
  mid-run `select` and cannot touch another project's credentials.
- The container drops every capability, forbids privilege escalation, runs
  read-only and keeps secrets in `/data/gam` (0600).
- Every state-changing action is audited with operator, address and duration.
- GAM updates require the sha256 digest published by GitHub and pass a
  `gam version` smoke test before the symlink flips.

See [docs/authentication.md](docs/authentication.md) and
[docs/gam.md](docs/gam.md) for the details.

## Licence

MIT. GAM is a separate project by the GAM team and is downloaded at build time
under its own licence.
