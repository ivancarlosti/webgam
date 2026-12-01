# Testing

Two toolchains, two sets of checks. Nothing here talks to Google and nothing
needs a database: the Go tests are pure unit tests over the packages that carry
logic.

## Quick reference

```bash
# Go
go build ./...
go vet ./...
go test ./...                 # add -race, -count=1, -run TestX

# Vue
cd web
npm run check:i18n
npm run typecheck             # vue-tsc --noEmit
npm run build                 # typecheck + vite build

# Shell / Python helpers
sh -n docker-entrypoint.sh
python3 -m py_compile scripts/gamfetch.py scripts/gamfetch_lib.py
```

## Go

| Package | What is covered |
| --- | --- |
| `internal/gam` | `Split`/`Join` quoting round-trips, the command guard (token limits, `select`, `config save`, strict mode), `gam.cfg` read/patch/write preserving comments, slug rules. |
| `internal/config` | Validation of the whole environment: missing `ENCRYPTION_KEY`, placeholder passwords, bad locale/theme, bad CIDR lists, `AUTH_METHOD` requirements. |
| `internal/httpapi` | `safeRedirect` (open-redirect attempts), `bearerSecret` (`Authorization` vs `X-API-Token`), query parsing. |
| `internal/netutil` | The IP/CIDR set used by `API_IP_ALLOWLIST`, `TRUSTED_PROXIES` and the token's `allowed_cidrs`. |

The suites are table-driven (`cases := []struct{...}` with `t.Errorf`), use no
testify and no fixtures on disk. Run a single case with:

```bash
go test ./internal/gam -run TestValidate -v
```

`-race` matters for `internal/services` (the failed-login budget and the
concurrency limiter are mutex-guarded), so run it before a release:

```bash
go test -race -count=1 ./...
```

## Vue

`npm run typecheck` and `npm run build` both run `vue-tsc --noEmit`; the build
then bundles with Vite into `web/dist`, which `web/embed.go` embeds into the Go
binary. A type error therefore fails `go build` too, as soon as the dist output
was regenerated.

`npm run check:i18n` is **not** part of `npm run build` — see
[i18n.md](i18n.md). It fails on a missing/extra/empty key in any of the seven
locales, or on a `t('…')` call with no entry in `en-US.json`.

```bash
cd web
npm run check:i18n   # ✗ → exit 1
```

## Docker and compose

```bash
# build the image (downloads and verifies a GAM release)
docker build -t webgam:dev .

# build and start with the compose file
cd docker && cp -n .env.example .env && $EDITOR .env
docker compose up -d --build
docker compose logs -f webgam

# the image's own healthcheck
docker compose exec webgam /app/webgam healthcheck
curl -s localhost:3000/healthz
```

`docker build --build-arg GAM_VERSION=v7.11.1 .` pins the GAM release; the
`gamfetch` stage fails the build if the published sha256 does not match or if
`gam version` does not run, so a broken GAM download never reaches the runtime
stage.

## Smoke test

No test suite starts a real GAM run — that needs Google credentials — so the
release checklist is manual:

```bash
BASE=http://localhost:3000

curl -s $BASE/healthz                       # {"status":"ok","database":true,...}
curl -s -c jar -b jar $BASE/api/session >/dev/null   # seeds webgam_csrf
CSRF=$(awk '$6=="webgam_csrf"{print $7}' jar)
curl -s -c jar -b jar -X POST -H 'Content-Type: application/json' \
     -H "X-CSRF-Token: $CSRF" \
     -d '{"login":"admin","password":"…"}' $BASE/api/session
CSRF=$(awk '$6=="webgam_csrf"{print $7}' jar)

curl -s -b jar $BASE/api/projects | jq '.items[].slug'
curl -s -b jar -X POST -H "X-CSRF-Token: $CSRF" $BASE/api/projects/demo/verify | jq

# run something and follow it
ID=$(curl -s -b jar -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
      -d '{"project":"demo","command":"print users"}' $BASE/api/runs | jq -r .id)
curl -sN -b jar "$BASE/api/runs/$ID/stream?since=0"

# token lifecycle
curl -s -b jar -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
     -d '{"name":"ci"}' $BASE/api/token | jq '{secret}'
curl -s -b jar -X POST -H "X-CSRF-Token: $CSRF" $BASE/api/token/rotate | jq
curl -s -b jar -X DELETE -H "X-CSRF-Token: $CSRF" $BASE/api/token
TOKEN=wg_…; curl -s -H "Authorization: Bearer $TOKEN" $BASE/api/v1/projects
```

Cancel, interactive input (`POST /api/runs/:id/input`), a disabled project and
a revoked token are the four paths most likely to regress.

## CI

`.github/workflows/build.yml` builds and publishes the image on a release (and
rebuilds the newest tag weekly for base-image fixes). It does not run the Go or
Vue suites, so run them yourself before tagging:

```bash
go vet ./... && go test -race ./... && (cd web && npm run check:i18n && npm run build)
```
