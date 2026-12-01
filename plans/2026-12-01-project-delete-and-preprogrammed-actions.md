# Project deletion and preprogrammed actions

## Context

`webgam` lets an operator enable and disable a project, but a disabled project
cannot be removed: the `[section]` stays in `gam.cfg`, the row stays in
`projects` and the folder keeps its Google credentials. Operators also have to
type every GAM command by hand, even for the routine offboarding work that the
`saasadmin` PowerShell console (`ivancarlosti/saasadmin`,
`lib/GoogleWorkspace.ps1`) scripts step by step.

Two gaps are closed here:

1. a disabled project can be deleted, optionally purging its config folder;
2. every project page exposes a catalog of preprogrammed GAM actions, from
   read-only inspections to the multi-step shared-drive and mailbox migrations.

Two open CodeQL alerts (`go/uncontrolled-allocation-size` and
`go/cookie-httponly-not-set`) are fixed first, as the organisation standard
requires.

## Goal

- `DELETE /api/projects/{slug}` deletes a project that is **disabled** and has
  no run in flight: the `gam.cfg` section and the `projects` row are removed,
  the folder is kept unless the caller asks for `delete_files`.
- `GET /api/projects/{slug}/actions` lists the preprogrammed actions with their
  parameters and the reason an action is blocked (disabled project, strict
  command mode, missing GAM binary).
- `POST /api/projects/{slug}/actions/{action}` renders the recipe and starts a
  **multi-step run** (delays, output capture, fail-fast) through the existing
  runner, so the console streams it exactly like a typed command.
- The project page grows a "Danger zone" card (delete) and a "Preprogrammed
  actions" card (catalog + forms + live output).
- `docs/api.md`, `docs/gam.md`, `docs/security.md`, `docs/testing.md` and
  `docs/i18n.md` describe the new behaviour.

## Steps

### 0. Security alerts (pre-existing, fixed first)

1. `internal/services/audit.go`: size the result slice with
   `clampLimit(filter.Limit)` instead of the raw query value.
2. `internal/httpapi/server.go`: split `setCookie` into `setSessionCookie`
   (literal `HttpOnly: true`) and `setCSRFCookie` (the double-submit token must
   stay readable by the SPA, documented in `docs/security.md`); update the four
   call sites in `handlers_auth.go`, `handlers_keycloak.go` and the CSRF
   middleware.


### 1. `gam.cfg` section removal

3. `internal/gam/cfg.go`: add `RemoveSection(section string) bool`, which drops
   the header and its body, keeps every other line (comments, order, unknown
   keys) byte for byte and flags the document dirty.
4. `internal/gam/cfg_test.go`: cover first/middle/last/only section, absent
   section, case differences and the saved file contents.

### 2. Delete a project

5. `internal/services/errors.go`: add `CodeProjectEnabled` (`project_enabled`,
   `409`).
6. `internal/services/runs.go`: add `Busy(slug string) bool`. `Projects` gets
   `SetBusyChecker`, wired from `cmd/webgam/main.go` once both services exist
   (keeps the dependency one-way: runs knows projects, not the reverse).
7. `internal/services/projects_delete.go`: `DeleteInput{DeleteFiles bool}` and
   `Projects.Delete`, which guards unmanaged (`project_unknown`), busy
   (`project_busy`) and enabled (`project_enabled`) projects, removes the
   section, optionally purges the folder (only when it is inside
   `GAM_CONFIG_DIR` and is neither the mount root nor the `projects` parent),
   deletes the row and records `project.delete`. Run history and audit rows are
   deliberately kept.
8. `internal/httpapi/handlers_projects.go` + `server.go`: `deleteProject`
   handler and `DELETE /api/projects/:slug` (console only).
9. `web/src/lib/api.ts`: `deleteProject`.

### 3. Multi-step runs

10. `internal/services/runs.go`: `StartInput` gains `Steps` and `Action`;
    `execute` walks the steps, emits a `$ gam <argv>` meta line and the step
    title into the stream, gives every step its own buffer for the capture
    regexp, honours `DelaySeconds` with context cancellation, aborts the rest on
    failure (unless `ContinueOnError`) and settles the run with the last exit
    code.
11. `internal/models/entities.go`: `Run.Action` and `Run.StepsJSON`
    (`AutoMigrate` adds the columns); `RunView` gains `Action` and `Steps`.
12. `internal/gam/command.go`: `RequiresRaw(argv)` helper so the catalog can
    report which recipes need `GAM_ALLOW_RAW_COMMANDS`.

### 4. Action catalog

13. `internal/services/actions_catalog.go`: the ten recipes translated from
    `saasadmin` (inspection, user-to-group redirection, archive to group, move
    Drive to a new/existing Shared Drive, calendar transfer, delegate
    list/add/remove), each with typed parameters, steps, delays, capture and
    `min_timeout_seconds`.
14. `internal/services/actions.go`: placeholder rendering (`{{param}}`,
    `{{user.local}}`, `{{user.domain}}`, `{{stamp}}`), validation, the
    `List`/`Run` service methods and the blocking reasons.
15. `internal/services/actions_test.go`: rendering, validation, capture,
    `RequiresRaw` and catalog consistency (unique IDs, non-empty argv).

### 5. Endpoints and UI

16. `internal/httpapi/handlers_actions.go` + `server.go`: list and execute on
    the console router and, through the same handlers, on `/api/v1`.
17. `web/src/lib/api.ts`: `listActions`, `runAction` and the action types.
18. `web/src/views/ProjectDetailView.vue`: danger zone (typed-slug confirm,
    optional folder purge) and the actions card (categories, generated forms,
    destructive confirmation, live output, timeout warning).
19. All seven locales (`ar-SA`, `en-US`, `es-ES`, `fr-FR`, `hi-IN`, `pt-BR`,
    `zh-CN`): action chrome, parameter labels, categories and step titles.

### 6. Docs

20. `docs/api.md` (two endpoints, `project_enabled`, examples),
    `docs/gam.md` (delete semantics, recipe table, strict-mode rule),
    `docs/security.md` (CSRF cookie, destructive recipes), `docs/i18n.md`
    (server-driven keys), `docs/testing.md` (smoke script).

## Risks

- **Timeout budget.** `mailbox-to-group` sleeps 70 s and the drive recipes wait
  for `mergewithparent`; the default `GAM_TIMEOUT_SECONDS=300` can be too tight.
  Every recipe publishes `min_timeout_seconds` and the UI warns below it.
- **GAM verb drift.** GAM 7 renamed `teamdrive` to `shareddrive`. Recipes are
  verified against the pinned `v7.11.1` build and documented with the legacy
  aliases.
- **Capture fragility.** The shared-drive ID is scraped from stdout; if the
  wording changes the action stops before touching ACLs and asks the operator
  to rerun `move-drive-existing-shared` with the pasted ID.
- **Destructive recipes.** Rename/archive/ACL deletion cannot be undone; they
  require an explicit confirmation and are audited. Recipes never prompt, so
  every step must carry its `doit`-style flag.
- **Irreversible folder purge.** Opt-in only, inside `GAM_CONFIG_DIR`, never the
  mount root or the `projects` parent.
- **Token API reaches the actions.** A leaked token can drive the destructive
  recipes; documented in `docs/security.md`. Deleting a project stays
  console-only.
- **No cross-resource transaction.** The section is removed before the row, so a
  failure leaves a recoverable `Missing` row rather than a broken `gam.cfg`.
