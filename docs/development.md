# Development

## Prerequisites

| Tool | Version | Why |
| --- | --- | --- |
| Go | 1.27.5+ (`go.mod`) | Backend. |
| Node | 26+ | SPA build (`vite` 8, `vue-tsc` 3). |
| Python | 3.9+ | Only to run `scripts/gamfetch.py` by hand. |
| MariaDB / MySQL | 10.6 / 8.0 | The server creates tables, never the database. |
| Docker | any recent | Building the image and the compose stack. |

`gam` itself is not needed for development unless you want to run real
commands — the server only checks that a binary is executable.

## Layout

```
cmd/webgam/            main, subcommands, retention loop, wiring
internal/config/       environment → Config, validation, DSN
internal/crypto/       random tokens, SHA-256 hashes, HMAC signing
internal/database/     GORM connection, AutoMigrate, settings key/value store
internal/gam/          binary discovery, gam.cfg editor, argv guard, runner, PTY
internal/httpapi/      gin routes, middleware (session, CSRF, IP, logging), handlers
internal/models/       GORM entities and the shared enums
internal/netutil/      the CIDR/IP set used by every allow-list
internal/services/     business logic: auth, projects, runs, tokens, settings, audit
internal/version/      version/commit stamped by -ldflags
web/                   Vue 3 + Pinia + vue-router SPA; embed.go embeds dist/
scripts/gamfetch.py    downloads and verifies the GAM release for the image
docker/                docker-compose.yml and .env.example
docs/, plans/          documentation and implementation plans
```

The HTTP layer never reaches into GAM or GORM directly: handlers validate input,
call a service, and translate `services.Error` into the JSON error envelope. A
new rule belongs in `internal/services`, not in a handler.

## Running the backend

```bash
cp docker/.env.example docker/.env    # fill in ENCRYPTION_KEY, DB_*, ACCOUNT_*
go run ./cmd/webgam
```

`config.Load` reads `./.env` and then `./docker/.env`, so either location works.
The server listens on `APP_PORT` (3000), runs the migrations and then serves the
embedded SPA — which is empty until you build it.

Useful subcommands:

```bash
go run ./cmd/webgam version        # version + commit + binary path
go run ./cmd/webgam healthcheck    # probes http://127.0.0.1:$APP_PORT/healthz
```

## Running the SPA

```bash
cd web
npm ci
npm run dev        # http://localhost:5173, proxies /api and /healthz to :3000
```

Run both: Vite serves the SPA with hot reload and forwards API calls to the Go
server. `npm run build` writes `web/dist`, and the next `go build` embeds it.
`//go:embed all:dist` needs the folder to hold at least one file, so
`web/dist/.gitkeep` is tracked; because Vite empties `outDir`, an identical
`web/public/.gitkeep` is copied back into `dist` on every build. A fresh
checkout therefore compiles before the SPA was ever built.

## Conventions

- **Go**: standard layout, `gofmt`/`go vet` clean, `log/slog` for logging
  (`slog.Info("run started", "id", run.ID, ...)` — structured key/value pairs,
  never `fmt.Sprintf` in a message). Errors are wrapped with `%w`; the services
  expose typed helpers (`BadRequest`, `Conflict`, `Unavailable`, …) that carry a
  stable code from `services.Code*`.
- **JSON**: `snake_case` keys, timestamps in UTC ISO-8601, collections in the
  `{items,total,limit,offset}` envelope.
- **Vue**: `<script setup lang="ts">`, Pinia stores in `web/src/stores`, one view
  per route in `web/src/views`, shared components in `web/src/components`. No
  text in a template — every string goes through `t('...')` and the seven
  catalogues (see [i18n.md](i18n.md)).
- **CSS**: plain CSS with variables in `web/src/assets`; light/dark come from
  `data-theme` on `<html>`, RTL from `dir`. Use logical properties.
- **Comments**: explain *why*, not *what*; the runner, the guard and the cfg
  editor are the places where a short paragraph pays for itself.
- **Security**: never log a secret, never put a credential in the database,
  never build a shell string from user input.

## Common changes

**A new console endpoint** — add the handler in `internal/httpapi/handlers_*.go`
(validate → call service → `s.ok`/`s.fail`), register it in `server.go` under the
`console` group, and use it from the SPA. If it mutates state, also write an
audit entry.

**A new runtime setting** — add the key constant and struct field in
`internal/services/settings.go`, validate it in `Values.Validate`, seed it from
`internal/config/load.go`, then add the field to `SettingsView.vue` and the keys
to all seven catalogues.

**A new column** — add the field to the model in `internal/models/entities.go`.
`AutoMigrate` adds it on the next start; there is no migration file to write and
no down-migration to worry about.

**A new locale** — add `models.Locales`, `web/src/i18n/locales/<code>.json`,
the import and the label in `web/src/i18n/index.ts`, then `npm run check:i18n`.

## Release flow

`main` is versioned by the shared semantic-release pipeline
(`.github/workflows/semantic-release.yml`), which reads
[COMMIT_CONVENTION.md](../.github/COMMIT_CONVENTION.md). A release tag triggers
`.github/workflows/build.yml`, which builds the image, stamps `VERSION`/`COMMIT`
through `-ldflags` and pushes it to GHCR. `version.Version` is what `/healthz`
and the About page report.

Before pushing:

```bash
go vet ./... && go test -race ./...
cd web && npm run check:i18n && npm run build && cd ..
docker build -t webgam:dev .
```
