# Testing

## Go

```bash
docker run --rm -v "$PWD":/src -w /src -e CGO_ENABLED=1 golang:1.27.3 \
  go test -buildvcs=false -count=1 ./...
```

`CGO_ENABLED=1` is only needed because the tests use GORM's SQLite driver; the
production binary is built with `CGO_ENABLED=0` and never imports it.

| Package | What is covered |
|---|---|
| `internal/config` | Validation accepts a good configuration, reports every problem at once, account/keycloak modes, the OIDC allow-list. |
| `internal/crypto` | All key formats, AES-GCM round trip and tampering, HMAC sign/verify, token hashing, random tokens. |
| `internal/gam` | gam.cfg comment preservation and 0600 writes, argv tokenisation, the `select`/`config save` guard, output normalisation, asset selection by glibc, version comparison, tar.xz extraction (including traversal and symlink escapes), the PTY runner (both streams, exit codes, interactive input, cancel, timeout) and the pinned environment. |
| `internal/services` | Project CRUD against gam.cfg, conflicts, import, credential validation and 0600 files, verification, one-run-per-project, cancel, timeout, output cap, SSE snapshot/chunk/end, job validation, run-now, scheduler tick. |
| `internal/handlers` | Session in open mode, account login/logout, 401s, project CRUD, multipart credentials, verify, import, run API + SSE + forbidden commands + busy conflicts, API tokens (create/use/revoke), 404 for unknown API routes, 503 when the SPA is not embedded. |

The fake GAM is a shell script written by the tests:

```sh
case "$1" in
  version) echo "GAM 7.53.01"; echo "Section: ${GAMCFGSECTION:-default}" ;;
  fail) echo "boom" >&2; exit 3 ;;
  slow) sleep 30 ;;
esac
```

The in-memory SQLite database uses one connection (`SetMaxOpenConns(1)`) because
a shared-cache in-memory database locks otherwise.

## Frontend

```bash
cd web
npm run typecheck     # i18n parity + usage, then vue-tsc (app and vite config)
npm run build         # typecheck + production bundle
```

`scripts/check-i18n.mjs` fails when a catalog misses or invents a key, a value is
empty, a placeholder set differs, or a component uses a key no catalog defines.

## Container

There is no separate test image stage (it would duplicate the runtime). The
release pipeline builds the real image; locally:

```bash
docker network create webgam-test
docker build -t webgam:local .
docker run -d --name webgam-db --network webgam-test \
  -e MARIADB_ROOT_PASSWORD=rootpw -e MARIADB_DATABASE=webgam \
  -e MARIADB_USER=webgam -e MARIADB_PASSWORD=testpw mariadb:11.8
# `--cap-drop ALL` also drops the CAP_CHOWN the entrypoint needs, so hand the
# volume to 10001 once and start the app pinned to that UID.
docker run --rm -u 0 --entrypoint chown -v webgam-data:/data/gam webgam:local \
  -R 10001:10001 /data/gam
docker run --rm --network webgam-test -p 18080:3000 -v webgam-data:/data/gam \
  --user 10001:10001 --read-only --tmpfs /tmp \
  --security-opt no-new-privileges:true --cap-drop ALL \
  -e APP_URL=http://localhost:18080 -e AUTH_METHOD=none \
  -e ENCRYPTION_KEY="$(openssl rand -base64 32)" \
  -e DB_HOST=webgam-db -e DB_DATABASE=webgam -e DB_USERNAME=webgam -e DB_PASSWORD=testpw \
  webgam:local
curl -s http://localhost:18080/api/health
```

Without `--cap-drop ALL` the entrypoint performs the same handover itself, which
is what a plain `docker run` relies on.

The GAM fetch stage itself is a test: the image cannot be built unless the
release digest matches and `gam version` runs.

## Manual checklist

1. Login (account and keycloak), logout, one wrong password.
2. Create a project, upload credentials, verify (`Section:` matches).
3. Run `version` in the console; watch the SSE stream.
4. Run an interactive command and answer the prompt.
5. Cancel a `sleep`-long command.
6. Create a job, run it now, wait for the scheduler tick.
7. Check the audit log for every step above.
8. Switch theme and language; check ar-SA mirrors the layout.
9. On the GAM page, install an older version and roll back.
