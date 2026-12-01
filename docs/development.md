# Development

## Prerequisites

- Go 1.27.3
- Node 20.19+ or 22.12+ (the repository was developed with Node 24)
- Docker (for the tests' SQLite CGO build and for the image)
- A MySQL/MariaDB database (or use the compose file's host database)

Go is not installed on every workstation; the sibling projects run it through
Docker, which is also what the commands below assume.

## Backend

```bash
# compile and test (SQLite tests need CGO)
docker run --rm -v "$PWD":/src -w /src -e CGO_ENABLED=1 golang:1.27.3 \
  go test -buildvcs=false ./...

# run against a local database
export DB_HOST=127.0.0.1 DB_DATABASE=webgam DB_USERNAME=webgam DB_PASSWORD=…
export ENCRYPTION_KEY=$(openssl rand -base64 32)
export AUTH_METHOD=none
export GAM_CONFIG_DIR="$PWD/.data/gam" GAM_BIN=/path/to/gam
go run ./cmd/server
```

`AUTH_METHOD=none` plus `LOG_LEVEL=debug` is the fastest loop: no login, and
every request and SQL warning is logged.

## Frontend

```bash
cd web
npm install          # once
npm run dev          # http://localhost:5173, /api proxied to :3000
npm run typecheck    # i18n gate + vue-tsc (both tsconfigs)
npm run build        # typecheck + vite build into web/dist
```

`web/dist` is embedded by `web/embed.go`; run `npm run build` before building the
Go binary or the image, otherwise the SPA falls back to "not embedded".

## Image

```bash
docker build -t webgam:local .
docker run --rm -p 3000:3000 --env-file docker/.env \
  -v webgam-dev-data:/data/gam webgam:local
```

The entrypoint hands a fresh named volume to UID 10001 and drops to it before
starting the server, so the container needs no `--user` or manual `chown`. Keep
the `-v`: without it every run mounts a throwaway anonymous volume, and the
sessions, projects and runtime GAM installs are gone when the container exits.

The build fetches GAM (network), verifies its digest and smoke-tests it. Use
`--build-arg GAM_VERSION=7.53.01` to pin a release.

## Layout

```
cmd/server            main, bootstrap, healthcheck, maintenance
internal/config       env parsing + validation (all problems at once)
internal/crypto       AES-GCM envelopes, HMAC derivation, token hashing
internal/database     connection, migrations, settings repository
internal/gam          paths, gam.cfg editor, argv guard, PTY runner,
                      release client, digest-verified updater
internal/services     auth, projects, runs (SSE hub), jobs, gam, audit, tokens
internal/handlers     Gin routes, middleware, SSE, SPA fallback
web/                  Vue 3 SPA (Vite, Tailwind 4, pinia, vue-i18n)
scripts/gamfetch.py   build-time GAM selection and verification
docker/               compose file and environment template
docs/, plans/         documentation and plans (tracked, never in the image)
```

## Conventions

- One package, one responsibility; exported identifiers have doc comments.
- No `os.Getenv` outside `internal/config` (the Docker entrypoint and tests are
  the exceptions).
- Tests never touch the network or the real GAM: they use a fake `gam` shell
  script and an in-memory SQLite database.
- Keep the i18n catalogs in parity; `npm run typecheck` enforces it.
