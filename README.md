# webgam

A web console and JSON API in front of **GAM**, the Google Workspace admin CLI.
One container, one mounted folder, one configuration section per Google
Workspace domain — credentials never leave the host.

- **Console:** projects, an Actions page of reviewed GAM recipes, live run output
  (SSE + terminal input), bulk runs, downloadable output artifacts, run history,
  API token with CIDR allow-lists, runtime settings and the audit trail, in seven
  languages (en-US, es-ES, pt-BR, fr-FR, hi-IN, ar-SA, zh-CN, RTL-aware).
- **API:** the same operations as a bearer-token API under `/api/v1`, with the
  streaming endpoint, per-run timeouts and output budgets, batches and artifact
  downloads for automation.
- **GAM:** the binary ships inside the image (`/opt/gam/current/gam`); every
  project is a `[section]` in the mounted `gam.cfg`.

## Quick start

```bash
git clone https://github.com/ivancarlosti/webgam && cd webgam
mkdir -p gam/projects/acme
cp /path/to/client_secrets.json gam/projects/acme/    # OAuth client, or
cp /path/to/oauth2service.json gam/projects/acme/     # service account key

cd docker
cp .env.example .env        # fill in every CHANGE_ME
docker compose up -d        # then open http://localhost:3000
```

A database (MariaDB or MySQL) must exist before the first start; the schema is
created and migrated automatically. See [docs/setup.md](docs/setup.md) for the
full walkthrough, including the local development loop.

## Documentation

| Document | Contents |
| --- | --- |
| [docs/setup.md](docs/setup.md) | Prerequisites, compose, first project, troubleshooting |
| [docs/configuration.md](docs/configuration.md) | Every environment variable and its default |
| [docs/authentication.md](docs/authentication.md) | `none` / `account` / `keycloak`, sessions, CSRF, API tokens |
| [docs/api.md](docs/api.md) | Console API, token API, SSE streaming, error codes |
| [docs/gam.md](docs/gam.md) | Mounted folder layout, `gam.cfg` rules, command guard |
| [docs/database.md](docs/database.md) | Tables, migrations, retention |
| [docs/i18n.md](docs/i18n.md) | Locales, the check script, adding a language |
| [docs/security.md](docs/security.md) | Threat model and hardening checklist |
| [docs/testing.md](docs/testing.md) | Go and Vue test suites, linters, CI |
| [docs/development.md](docs/development.md) | Repository layout, Vite proxy, conventions |

## Repository layout

```
cmd/webgam/          entrypoint: server, `healthcheck`, `version`
internal/config/     environment loading and validation
internal/gam/        gam.cfg parsing, binary discovery, argv guard, PTY runner
internal/services/   auth, projects, runs, tokens, settings, audit
internal/httpapi/    routes, middleware, SSE, embedded SPA
internal/database/   GORM models, migrations, stores
web/                 Vue 3 + Vite SPA, embedded with //go:embed all:dist
docker/              compose file and .env template
gam/                 bind mount for gam.cfg and projects/<slug>/credentials
scripts/             gamfetch.py, the build-time GAM downloader
docs/, plans/        documentation and implementation plans
```

## Development

```bash
cd web && npm install && npm run build   # SPA into web/dist (embedded)
go build ./... && go test ./...          # server
cd web && npm run dev                    # Vite on :5173, proxies /api to :3000
```

`go run ./cmd/webgam` reads `.env` or `docker/.env`; `getent`/MySQL must be
reachable with the configured `DB_*` values.

## Security

webgam runs GAM as a Workspace super-admin. Treat the `gam/` folder, the
database and the API token as bearer secrets: `client_secrets.json`,
`oauth2service.json` and `oauth2.txt` grant full control of the domain. Always
terminate TLS in front of the container, keep each token's CIDR list tight
(IPv4 and IPv6), and read [docs/security.md](docs/security.md) before the first
production start.

## License

MIT — see [LICENSE](LICENSE).
