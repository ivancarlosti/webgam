# webgam — initial build

## Context

`webgam` is an empty repository (README, LICENSE and three shared workflows only).
The goal is a Docker-packaged web GUI for [GAM](https://github.com/GAM-team/GAM),
the Google Workspace admin CLI. It must mirror the conventions of the sibling
`sync` project: Go + Gin + GORM backend, an embedded Vue 3 SPA, three
authentication modes, seven i18n catalogs, light/dark theming, and an external
MariaDB/MySQL database. Operators need to run arbitrary GAM commands, watch the
output live, answer interactive prompts (OAuth verification codes), schedule
recurring commands, and update the bundled GAM binary from the browser.

GAM is a PyInstaller binary, so the runtime image must be glibc-based (Alpine is
impossible). GAM's multi-project model is section-based: one `gam.cfg` with a
`[section]` per project selected through `GAMCFGSECTION`, with per-section
`config_dir` holding `client_secrets.json`, `oauth2.txt` and
`oauth2service.json`. Every GAM invocation is pinned to a section through the
environment, which also makes GAM itself reject a `select` that would switch
projects.

## Goal

A single container that:

1. serves the SPA and API, authenticated with `none`, `account` (+reCAPTCHA) or
   `keycloak` (OIDC) and API tokens;
2. manages any number of GAM projects (sections) isolated by `config_dir`;
3. executes GAM without a shell, streams output over SSE, accepts interactive
   input, cancels process groups and enforces timeouts/output caps;
4. schedules interval-based GAM commands with history;
5. ships the latest stable GAM selected for the image's glibc level with a
   SHA-256 digest check, and can install/roll back newer releases at runtime
   from the UI;
6. is non-root, runs with a read-only root filesystem and only needs `/data`
   plus an external MySQL/MariaDB.

## Steps

1. Repo hygiene: `.dockerignore` (docs/plans/docker/.github), `.gitignore`,
   `docs/`, `plans/`, `web/dist/.gitkeep`, README.
2. Backend core: config validation, crypto, database + migrations, models,
   auth (3 modes, captcha, OIDC, API tokens), settings, audit, version, health,
   SPA embed.
3. GAM engine: paths, gam.cfg editor, bootstrap, tokenizer, argv guard,
   PTY-based runner, release client, digest-verified updater.
4. Projects, console, runs (SSE + input + cancel), credentials upload, verify,
   section import.
5. Jobs/scheduler, retention, artifacts.
6. i18n (7 catalogs + parity gate), theming, branding, screenshots, docs,
   compose file and environment template.
7. Dockerfile (GAM arch/glibc selection at build time), image smoke tests,
   org compliance, post-push security review.

## Risks

| Risk | Mitigation |
|---|---|
| A compromised UI is a Workspace super-admin | auth modes, captcha, OIDC allow-list, audit, non-root, read-only rootfs, no shell, section pinned via env |
| Interactive OAuth in a container | service-account mode recommended; PTY + URL detection + code input |
| `oauth2.txt` refresh races | one running command per project |
| glibc mismatch after a base bump | glibc detected inside the build image; asset chosen by comparison |
| GAM rewriting gam.cfg | `config … save` blocked; credentials pinned by env |
| Unverified GAM download | release API digest required; smoke test before switching |
| Run output vs MySQL TEXT limit | `MEDIUMTEXT` + application cap |
