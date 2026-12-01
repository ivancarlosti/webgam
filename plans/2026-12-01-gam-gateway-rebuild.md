# Rebuild webgam as a GAM gateway with a mounted `gam/` folder

## Context

An earlier implementation of `webgam` (Go + Gin + GORM backend, embedded Vue 3
SPA, root `Dockerfile`, compose under `docker/`) shipped and was then removed in
`6d92214`. What survives in the repository is the delivery pipeline: the root
`Dockerfile` contract consumed by `.github/workflows/build.yml`
(`context: .`, `dockerfile: Dockerfile`, `ARG VERSION`/`ARG COMMIT`,
`linux/amd64,linux/arm64`) and the release caller that delegates to
`ivancarlosti/.github`. Those workflows must not be modified.

The new requirement changes the ownership of Google credentials and GAM
projects. They are no longer uploaded into a database-backed registry: the
operator keeps them on the host in a `gam/` folder that is bind-mounted into the
container, and the platform reads what is there. The platform must also expose a
token-authenticated HTTP API for running GAM, with a single API token that can be
generated, rotated and revoked, optionally restricted to IPv4/IPv6 ranges.

## Goal

1. One container image that embeds a pinned, checksum-verified GAM binary.
2. `./gam` (host) mounted at `/data/gam` is the source of truth for `gam.cfg`
   and `projects/<slug>/` credentials; no credential is ever stored in the
   database or baked into an image layer.
3. Token API: generate one token, rotate it (the previous secret stops working
   immediately), revoke it, and optionally allow only certain IPv4/IPv6 ranges.
4. UI modelled on `ivancarlosti/domainsolutions`: seven locales including Arabic
   (RTL), light/dark/system theme, external MariaDB/MySQL, login with `none`, a
   local account (optional reCAPTCHA) or Keycloak (OIDC + PKCE).
5. `Dockerfile` stays at the repository root and `.github/**` is untouched.
6. A deliberately small `docker/docker-compose.yml`: no `user:` pinning, no
   `data-init`/chown service, no `read_only`, no `tmpfs`, no capability blocks.

## Steps

1. Restore the repository skeleton: `README.md`, `LICENSE`, `.gitignore`,
   `.dockerignore` (must contain `docs`, `plans`, `docker`, `.github`, plus
   `gam` and `web/node_modules`), `gam/` with a documented contract.
2. Package: root multi-stage `Dockerfile` (node → go → gamfetch → Debian slim),
   `docker-entrypoint.sh` (hands `/data/gam` to UID 10001 once, then drops
   privileges with `gosu`), simplified `docker/docker-compose.yml`,
   `docker/.env.example`, `scripts/gamfetch.py`.
3. Backend core: config loading/validation, crypto helpers, GORM database and
   migrations, models, audit log, settings, version, health probes.
4. GAM layer: path resolution, `gam.cfg` parser/editor, project discovery with a
   containment check, argv guard, PTY runner with process-group cancellation.
5. Services: projects (from the mount), runs (queue, execution, streaming),
   tokens (singleton with CIDR allow-list), auth (none/account/Keycloak),
   statistics.
6. HTTP: session middleware, bearer-token middleware with IP filtering, and the
   REST + SSE surface for projects, runs, tokens, settings and audit.
7. SPA: shell, theme store, seven locale catalogs with a parity checker, login,
   dashboard, projects, console, runs, token page, settings, about.
8. Documentation under `docs/` (setup, configuration, authentication, api, gam,
   database, i18n-theme, security, testing, development).
9. Verification: `go vet` + `go test` in `golang:1.27-bookworm`, `npm ci`,
   `npm run typecheck`, `npm run build`, `docker build` with build args, then a
   compose smoke test covering generate → run → rotate → CIDR deny → revoke.
10. Commit, push, wait for Actions/CodeQL, re-run Dependabot and code-scanning
    checks and report.

## Risks

| Risk | Mitigation |
|---|---|
| The UI or the API is a Workspace super-admin | Three auth modes, Keycloak allow-list, non-root UID after start, argv guard, pinned GAM section, full audit trail |
| Credentials leak into an image layer | `.dockerignore` excludes `gam/` and every `.env`; credentials are never `COPY`ed |
| Bind-mounted folder not writable by UID 10001 | Entrypoint hands the folder to 10001 once (`WEBGAM_CHOWN_DATA=false` opts out) and boot fails with an actionable hint |
| Single API token stolen or replayed | Only the SHA-256 hash is stored, the secret is shown once, rotate/revoke are immediate, optional CIDR allow-list, `last_used_ip` recorded |
| IPv4-mapped IPv6 bypasses an IPv4 rule | Addresses are normalised with `netip.Addr.Unmap()` before matching |
| `X-Forwarded-For` spoofing | Honoured only when `APP_TRUST_PROXY=true` and the peer is in `TRUSTED_PROXIES` |
| `config_dir` path traversal in `gam.cfg` | Resolved path must stay inside `/data/gam`, otherwise the project is rejected |
| Concurrent runs corrupt `oauth2.txt` | One run per project plus a global concurrency limit |
| GAM rewrites `gam.cfg`, losing comments | Byte-preserving editor, `config … save` is rejected by the guard |
| Multi-arch glibc mismatch | Asset chosen by comparing GAM's glibc requirement with the runtime, sha256 digest required, `gam version` smoke test at build time |
| Release pipeline has no Go version marker | `VERSION`/`COMMIT` arrive as build args and are injected with `-ldflags`, exactly as `build.yml` already passes them |
| SSE buffering behind a reverse proxy | `X-Accel-Buffering: no` plus documented `proxy_buffering off` |
