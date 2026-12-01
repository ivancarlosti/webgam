# Setup

## Requirements

- Docker 24+ (compose v2).
- An external MySQL 8 / MariaDB 10.6+ database.
- A Google Workspace project with either a service-account key with
  domain-wide delegation, or an OAuth client (`client_secrets.json`).

## 1. Database

```sql
CREATE DATABASE webgam CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE USER 'webgam'@'%' IDENTIFIED BY 'a-long-password';
GRANT ALL PRIVILEGES ON webgam.* TO 'webgam'@'%';
```

The container runs `AutoMigrate` on boot; no manual schema is needed.

## 2. Environment

```bash
cd docker
cp .env.example .env
openssl rand -base64 32     # paste into ENCRYPTION_KEY
```

Set at least `APP_URL`, `ENCRYPTION_KEY`, the authentication block and the `DB_*`
values. See [configuration.md](configuration.md) for every variable. Boot fails
with a list of every problem at once, so a typo is never silent.

## 3. Start

```bash
docker compose up -d
docker compose logs -f webgam
```

The first run executes a one-shot `data-init` container that hands the data
volume (`webgam-data`, mounted at `/data/gam`) to UID 10001; the application
waits for it and then starts as that user. Docker never changes the owner of data
that is already in a volume, so a volume written by an older release (or by
root) stays root-owned and the app cannot create its directories — the handover
repairs it, and a fresh volume works straight away.

The compose file pins the project name to `webgam`, so the stack owns
`webgam_default` and `webgam-data`. It shares nothing with other stacks started
from a `docker/` directory, so `docker compose down` removes only webgam's own
resources.

Open `APP_URL`. In `account` mode sign in with `ACCOUNT_LOGIN` /
`ACCOUNT_PASSWORD`; in `keycloak` mode with an account from
`KEYCLOAK_ACCOUNTS`; in `none` mode press Continue.

## 4. First project

1. **Projects → New project**: slug (the GAM section name), name, domain, admin
   e-mail and the authentication mode.
2. **Credentials**: upload `client_secrets.json` (OAuth) or
   `oauth2service.json` (service account). For a service account, set the admin
   e-mail — it is the super-admin GAM impersonates.
3. **Verify**: runs `gam version` with the section pinned and shows the output.
   It must report `Section: <slug>`.
4. **Console**: try `print users` (interactive OAuth needs the input box).

## 5. Reverse proxy

Terminate TLS in front of the container. `APP_URL` must be the public HTTPS URL;
the session cookie becomes `Secure` automatically.

```nginx
location / {
    proxy_pass http://127.0.0.1:3000;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    # SSE: never buffer the stream
    proxy_buffering off;
    proxy_read_timeout 3600s;
}
```

Set `APP_TRUST_PROXY=true` only when this proxy is the only way in. The SSE
endpoint already sends `X-Accel-Buffering: no` for nginx.

## Operations

- **Logs:** structured (slog) to stdout; `docker logs` is enough.
- **Health:** `GET /api/health` plus the built-in `HEALTHCHECK`.
- **Upgrades:** `docker compose pull && docker compose up -d`. The database
  migrations and the GAM bootstrap run automatically.
- **Backups:** see [database.md](database.md).
- **GAM updates:** the GAM page, or `GAM_VERSION` at build time; see
  [updating-gam.md](updating-gam.md).
- **Upgrading from a release without the pinned project name:** the data lived
  in `docker_webgam-data`. Copy it over once, then hand it to 10001:
  `docker volume create webgam-data && docker run --rm -v docker_webgam-data:/from -v webgam-data:/to alpine sh -c 'cp -a /from/. /to/'`
  followed by
  `docker run --rm -u 0 --entrypoint chown -v webgam-data:/data/gam ghcr.io/ivancarlosti/webgam -R 10001:10001 /data/gam`.

## Troubleshooting

| Symptom | Cause |
|---|---|
| `configuration errors: …` at boot | Read every line; all problems are listed together. |
| `database: cannot connect after 15 attempts` | Wrong host/credentials, or the database is not reachable from the container (`host.docker.internal` needs the compose `extra_hosts`). |
| `gam: cannot create /data/gam/installs: permission denied` in a restart loop | The data volume still belongs to another UID (usually root, from a volume created by an older release). The shipped compose file repairs it through `data-init`, and the image entrypoint does the same — look for the `webgam: handing /data/gam to 10001:10001` line. For a hand-rolled container: `docker run --rm -u 0 --entrypoint chown -v webgam-data:/data/gam ghcr.io/ivancarlosti/webgam -R 10001:10001 /data/gam`. |
| `down` fails with `network webgam_default has active endpoints`, or another stack lost its `docker_default` network | An older compose file without the pinned project name shared the `docker` project. Update the file and, until then, replace `down` with `docker compose -p docker rm -sf webgam`. |
| `gam: no executable found` | The image lost `/opt/gam/current`; reinstall from the GAM page or rebuild. |
| Verify reports `mismatch` | `GAMCFGSECTION` is not honoured; check that the section exists and the container is not overriding the environment. |
| OAuth never finishes | Use interactive mode and paste the URL into a browser, then type the code; or switch the project to a service account. |
| SSE stream stops | A proxy is buffering; disable buffering for `/api/runs/*/stream`. |
