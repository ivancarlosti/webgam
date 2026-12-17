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
| `internal/gam` | `Split`/`Join` quoting round-trips, the command guard (token limits, `select`, `config save`, strict mode), `RequiresRaw`, `gam.cfg` read/patch/remove/write preserving comments, slug rules, the run artifact paths (`runs/<id>/…` staying inside the mount, `0750` folders) and the environment of a run (a per-run `TMPDIR` replacing the inherited one). |
| `internal/services` | The action catalogue (unique ids, known placeholders, a capture is read before it is used, every step passes the guard, read-only recipes work in strict mode, user/group parameters carry the picker kinds), parameter validation and placeholder rendering, the captured-value substitution, the directory CSV parser (header or headerless, quoted commas, duplicates, limits, strict-mode commands), the per-step transcript buffers, the folder-purge guard that refuses the mount layout, the run artifact spool (byte budget per stream, cuts on a rune boundary, incomplete flag, event log replay and torn tail), the artifact/transcript choice behind a download, the timeout and output budget clamping, the per-project run counter, the settings ceilings and the `limits` view, the batch worker count and the batch/item rendering, and the token helpers (label parsing and rendering, name derivation, CIDR parsing and error messages). |
| `internal/config` | Validation of the whole environment: missing `ENCRYPTION_KEY`, placeholder passwords, bad locale/theme, bad CIDR lists, `AUTH_METHOD` requirements, the byte budget reader (`GAM_RUN_OUTPUT_MAX_BYTES`), a timeout ceiling below the default and a project budget above the global one. |
| `internal/models` | The physical column names the migration and the SQL updates depend on (`api_tokens.allowed_cidrs`, the run progress columns, the `batches`/`batch_items` tables). |
| `internal/httpapi` | `safeRedirect` (open-redirect attempts), `bearerSecret` (`Authorization` vs `X-API-Token`), query parsing, the settings payload that keeps `locales`/`themes` in a save response. |
| `internal/netutil` | The IP/CIDR set behind `TRUSTED_PROXIES` and the token's `allowed_cidrs`. |

The database-backed paths (project delete, run persistence) are **not** unit
tested: they need MySQL, and the suite deliberately runs without one. They are
covered by the smoke script below and by the manual check in
[gam.md](gam.md#deleting-a-project).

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

`docker build --build-arg GAM_VERSION=v7.56.04 .` pins the GAM release; the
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

# token lifecycle: create two labelled tokens, rotate one, revoke the other
curl -s -b jar -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
     -d '{"name":"ci","labels":["ci","build"]}' $BASE/api/tokens | jq '{id, secret}'
curl -s -b jar $BASE/api/tokens | jq '.items[] | {id, name, labels, active}'
curl -s -b jar -X POST -H "X-CSRF-Token: $CSRF" $BASE/api/tokens/1/rotate | jq '{secret}'
curl -s -b jar -X DELETE -H "X-CSRF-Token: $CSRF" $BASE/api/tokens/2
TOKEN=wg_…; curl -s -H "Authorization: Bearer $TOKEN" $BASE/api/v1/projects

# preprogrammed actions: list, then run a read-only one and follow it
curl -s -b jar $BASE/api/projects/demo/actions | jq '.items[] | {id, available}'
ID=$(curl -s -b jar -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
      -d '{"params":{"user":"jane@example.com"}}' \
      $BASE/api/projects/demo/actions/inspect-user | jq -r .id)
curl -sN -b jar "$BASE/api/runs/$ID/stream?since=0" | tail -20

# the delete guards: enabled project, then a real delete
curl -s -b jar -X DELETE -H "X-CSRF-Token: $CSRF" $BASE/api/projects/demo       # 409 project_enabled
curl -s -b jar -X PATCH -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
     -d '{"enabled":false}' $BASE/api/projects/demo >/dev/null
curl -s -b jar -X DELETE -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
     -d '{"delete_files":false}' $BASE/api/projects/demo                          # 204
grep -c '^\[demo\]' /data/gam/gam.cfg                                             # 0
```

Cancel, interactive input (`POST /api/runs/:id/input`), a disabled project and
a revoked token are the four paths most likely to regress. For the actions, check
the two blocking reasons: a disabled project (`project_disabled`) and
`GAM_ALLOW_RAW_COMMANDS=false` (`action_blocked` on everything but the three
inspection recipes).

### Bulk runs and artifacts

The download and batch paths are worth a manual pass too, because they touch the
filesystem and the event log:

```bash
# the limits the server enforces, before asking for anything
curl -s -b jar $BASE/api/projects/demo/limits | jq

# a run with its own budgets, then the whole artifact back
ID=$(curl -s -b jar -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
      -d '{"project":"demo","command":"print users","timeout_seconds":3600,
           "max_output_bytes":134217728}' $BASE/api/runs | jq -r .id)
curl -s -b jar -D - -o users.csv $BASE/api/runs/$ID/output/stdout | grep -i x-output
wc -l users.csv                                  # the whole export, not the buffer
curl -s -b jar -H 'Range: bytes=100-199' -D - -o /dev/null \
     $BASE/api/runs/$ID/output/stdout | grep -i content-range   # 206, bytes 100-199/N
curl -sN -b jar "$BASE/api/runs/$ID/stream?since=0" | grep '^event:' | sort | uniq -c
ls -l /data/gam/runs/$ID                         # 0750 dir, 0640 files, no world access
```

- `X-Output-Complete: false` means the artifact hit `GAM_RUN_OUTPUT_MAX_BYTES`:
  the file is a prefix of the export, not the export.
- The stream of a finished run must replay every frame from `events.jsonl` —
  set `GAM_RUN_REPLAY_EVENTS=4` in the test container to force the disk path.
- A second run started while the first is in flight answers `409 project_busy`
  with `project_max_concurrent_runs` in the message.
- A batch of three commands derives `succeeded`; with `stop_on_error` a failing
  command leaves the rest `queued` and the batch `failed`; `retry` requeues them;
  `cancel` marks every item `canceled`; killing the container mid-batch turns it
  `interrupted` on the next start.

`inspect-drive` is the load test: run it against a mailbox with thousands of
files and watch the page. The three symptoms of a regression are a frozen tab,
a pane that keeps scrolling after the reader scrolled up, and the trim notice
never appearing. The server side has its own guard, `go test ./internal/services
-run TestChunksAreCoalesced`, which asserts that three chunks cost one event.

### The published container

The image is what gets deployed, so exercise it once per release against a
throwaway MySQL. The token has to allow the bridge gateway, because a published
port NATs the request through it:

```bash
docker network create wgs-net
docker run -d --name wgs-db --network wgs-net -e MYSQL_ROOT_PASSWORD=smoke \
  -e MYSQL_DATABASE=webgam mysql:8.0
docker run -d --name wgs-app --network wgs-net -p 3999:3999 \
  -e ENCRYPTION_KEY=$(openssl rand -base64 32) -e AUTH_METHOD=account \
  -e ACCOUNT_LOGIN=admin -e ACCOUNT_PASSWORD=smoke-pass-1234 \
  -e APP_URL=http://localhost:3999 -e APP_PORT=3999 \
  -e DB_HOST=wgs-db -e DB_NAME=webgam -e DB_USER=root -e DB_PASSWORD=smoke \
  -e GAM_CONFIG_DIR=/data/gam ghcr.io/ivancarlosti/webgam:latest
# then run the curl recipe above with BASE=http://localhost:3999 and
# allowed_cidrs=["$(docker network inspect wgs-net --format '{{(index .IPAM.Config 0).Gateway}}')/32"]
```

An upgrade from 1.x is worth one run too: a database whose `api_tokens` table
still has the `allowed_c_id_rs` column must come up with
`"msg":"token allow-list column renamed"` in the log and keep the CIDR list it
had — an empty list would mean "any address".

## CI

`.github/workflows/build.yml` builds and publishes the image on a release (and
rebuilds the newest tag weekly for base-image fixes). It does not run the Go or
Vue suites, so run them yourself before tagging:

```bash
go vet ./... && go test -race ./... && (cd web && npm run check:i18n && npm run build)
```
