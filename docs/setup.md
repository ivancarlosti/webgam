# Setup

## What you need

| Requirement | Notes |
| --- | --- |
| Docker Engine 24+ with the compose plugin | The image ships GAM, Node and Go are not needed on the host. |
| MariaDB 10.6+ or MySQL 8.0+ | External database, created before the first start. |
| A Google Workspace domain | The super-admin account that will authorise GAM. |
| A `client_secrets.json` **or** `oauth2service.json` | Per project, dropped into the mounted folder. |

## 1. Get the repository

```bash
git clone https://github.com/ivancarlosti/webgam
cd webgam
```

The `gam` folder at the repository root is the bind mount. It is tracked with a
README and a `.gitkeep`, and `.gitignore` ignores everything else that appears
there, so credentials can never be committed by accident.

## 2. Create the database

```sql
CREATE DATABASE webgam CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE USER 'webgam'@'%' IDENTIFIED BY 'a-long-password';
GRANT ALL PRIVILEGES ON webgam.* TO 'webgam'@'%';
FLUSH PRIVILEGES;
```

The schema is created and migrated on every start (`internal/database`), so no
SQL file has to be applied by hand.

## 3. Configure

```bash
cd docker
cp .env.example .env
```

Every value is documented in [configuration.md](configuration.md). The three
that matter first:

```ini
APP_URL=http://localhost:3000          # https://gam.example.com in production
ENCRYPTION_KEY=<openssl rand -base64 32>
DB_HOST=host.docker.internal           # or your database host
```

`ENCRYPTION_KEY` signs session cookies. Changing it logs every operator out; it
must be 32 random bytes in base64 and must never be rotated casually.

## 4. Start

```bash
docker compose up -d
docker compose logs -f webgam
```

`http://localhost:3000/healthz` answers `{"status":"ok","database":true,...}`
once the server, the database and the embedded SPA are ready; with an
unreachable database it returns `503 {"status":"degraded"}`. The container
healthcheck calls `/app/webgam healthcheck`, which probes the same endpoint.

Every run also writes `runs/<id>/` under the mounted folder, so the host volume
holds the export of a command, not only the GAM configuration. Size it for
`GAM_RUN_OUTPUT_MAX_BYTES × the runs you want to keep` (256 MiB per stream by
default, pruned with `GAM_RETENTION_DAYS`); `du -sh gam/runs` on the host tells
you where you are.

## 5. Add the first project

A project is one Google Workspace domain with its own `gam.cfg` section and its
own credential files.

**Through the UI** (Projects → New project): enter a slug (`acme`), the
super-admin email and the customer id (`C01abcd2e`, from the Admin console).
webgam creates `gam/projects/acme/` and the `[acme]` section.

**By hand** — the folder is the source of truth:

```bash
mkdir -p gam/projects/acme
cp ~/Downloads/client_secrets.json gam/projects/acme/
```

```ini
[acme]
config_dir = projects/acme
admin_email = admin@acme.example
customer_id = C01abcd2e

[DEFAULT]
no_browser = true
no_update_check = true
```

The listing scans `gam.cfg` on every request, so the project appears as soon as
the section exists. A folder without a section shows up as **unmanaged** and can
be adopted with one click.

## 6. Authorise GAM

1. Drop `client_secrets.json` (OAuth client) into the project folder, or
   `oauth2service.json` (service account with domain-wide delegation).
2. Open the project and press **Verify**. webgam runs `gam info domain` with
   the project section pinned and shows the raw output.
3. For OAuth, the first verify prints the URL GAM needs; authorise it with the
   super-admin account and GAM writes `oauth2.txt` into the project folder.
   Uploading `oauth2.txt` through the UI is also supported.
4. Press **Verify** again: a green result means the credential files, the
   section and the network all work.

## 7. Run something

Console → pick the project → type a command (`print users`) → Start. The output
streams over SSE, prompts accept typed input, and Cancel sends SIGTERM to the
GAM process group (SIGKILL after five seconds).

Every run is stored with its argv, exit code, truncated stdout/stderr, operator,
source (`ui` or `api`) and client IP, and is listed under Runs.

## 8. Automation

Token → Create token. The secret is shown exactly once. Then:

```bash
curl -s -H "Authorization: Bearer $WEBGAM_TOKEN" \
  http://localhost:3000/api/v1/projects | jq .
```

Restrict each token with its own CIDR list (Tokens → edit), IPv4 or IPv6. See
[authentication.md](authentication.md) and [api.md](api.md).

## Updating

```bash
cd docker
docker compose pull && docker compose up -d
```

The database schema migrates itself. To build locally instead of pulling,
uncomment the `build:` block in `docker/docker-compose.yml` and:

```bash
cd docker
WEBGAM_TAG=local docker compose build
WEBGAM_TAG=local docker compose up -d
```

GAM itself is fixed at image build time (`scripts/gamfetch.py` resolves the
release, verifies the published sha256 and smoke-tests `gam version`). To pin a
specific GAM release, build the image with
`--build-arg GAM_VERSION=v7.56.04`.

## Troubleshooting

| Symptom | Cause and fix |
| --- | --- |
| `invalid configuration: ENCRYPTION_KEY: ...` | The key is missing, not base64, or shorter than 32 bytes. Regenerate with `openssl rand -base64 32`. |
| `invalid configuration: DB_*` | A required `DB_*` value is empty or the port is out of range. |
| 502 from the healthcheck | The database is unreachable from the container; check `DB_HOST` (`host.docker.internal` needs the `extra_hosts` entry the compose file sets). |
| Login says the password is too short | `ACCOUNT_PASSWORD` must be at least 12 characters and must not contain `CHANGE_ME`. |
| Verify fails with `gam: no binary` | `GAM_BIN` points at a file that is missing or not executable; leave it empty to use `/opt/gam/current/gam`. |
| Verify fails with an authorisation error | The credential file is wrong or expired: re-upload `oauth2.txt`, or re-run the OAuth flow. |
| `the project folder is not ready; refresh the list first` | The folder disappeared or has no section; reload Projects. |
| Runs stay queued | All `GAM_MAX_CONCURRENT_RUNS` slots are busy (one per project). Raise the limit or wait. |
| `this address is not allowed to use the API` | The client IP is outside the token's CIDR list; an empty list accepts every address. |
