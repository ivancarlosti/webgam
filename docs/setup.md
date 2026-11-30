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

## Troubleshooting

| Symptom | Cause |
|---|---|
| `configuration errors: …` at boot | Read every line; all problems are listed together. |
| `database: cannot connect after 15 attempts` | Wrong host/credentials, or the database is not reachable from the container (`host.docker.internal` needs the compose `extra_hosts`). |
| `gam: no executable found` | The image lost `/opt/gam/current`; reinstall from the GAM page or rebuild. |
| Verify reports `mismatch` | `GAMCFGSECTION` is not honoured; check that the section exists and the container is not overriding the environment. |
| OAuth never finishes | Use interactive mode and paste the URL into a browser, then type the code; or switch the project to a service account. |
| SSE stream stops | A proxy is buffering; disable buffering for `/api/runs/*/stream`. |
