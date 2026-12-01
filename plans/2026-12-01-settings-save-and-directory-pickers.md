# Settings save keeps its form options, and actions get user/group pickers

## Context

Two problems were reported together.

1. **Saving the Settings page blanks the theme and language selects.** `GET
   /api/settings` answers `{values, defaults, locales, themes}`, but `PUT
   /api/settings` answered only `{values, defaults}`. `SettingsView` calls the
   same `apply()` for both responses and replaces the whole `settings` object,
   so after a save `settings.themes` and `settings.locales` are `undefined` and
   both `<select>` elements render no option. The stored values are correct; the
   page just loses the option lists it needs to draw them.
2. **Typing addresses into the preprogrammed actions is error prone.** Every
   user/group parameter is a free-text `email` input, so an operator has to
   remember exact primary addresses and group addresses. The domain listing that
   would power a picker (`gam print users`, `gam print groups`) already exists as
   a recipe (`inspect-domain`), but its output is a wall of text.

The console already exposes GAM through a guarded runner and caches expensive
probes (`gam version`, credential verify). A directory listing fits that model:
one read-only `print` per kind, cached briefly, exposed to the SPA for
autocomplete.

## Goal

- `PUT /api/settings` answers the same shape as `GET /api/settings`, and the SPA
  merges the response instead of replacing its state, so a save never empties a
  select.
- A new read-only recipe `list-users-groups` prints every user and every group.
- The SPA loads that directory for the selected project and offers it as
  `<datalist>` suggestions on the user/group parameters of every recipe. Typing a
  value the list does not contain keeps working, so a large or partial directory
  never blocks an action.

## Steps

1. **Settings response** — add `Server.settingsPayload(values)` in
   `internal/httpapi/handlers_admin.go` and use it from `getSettings` and
   `putSettings`. Harden `SettingsView.apply()` to merge `locales`/`themes` from
   the previous payload when the response omits them.
2. **Parameter kinds** — add `ParamUser` and `ParamGroup` to
   `internal/services/actions.go`; validate them with the existing
   `emailPattern` in `actionValue` (`actions_render.go`); allow the new kinds in
   the catalogue consistency test.
3. **Catalogue** — reclassify `user`, `target` and `delegate` as `ParamUser` and
   `group` as `ParamGroup`, and add `list-users-groups`
   (`gam print users fields primaryEmail,fullname` +
   `gam print groups fields email,name`, minimum timeout 120 s).
4. **Directory service** — new `internal/services/directory.go` with
   `DirectoryEntry`, `Directory`, `GAMService.ListDirectory(ctx, slug, refresh)`
   and the pure `parseDirectoryCSV`. Reuse `projects.Credentials`, the curated
   environment and `gam.Run`, with capped buffers, a timeout of
   `min(settings.Timeout(), 2m)` and a five-minute per-project cache.
5. **HTTP** — `GET /api/projects/:slug/directory` (session-authenticated,
   `?refresh=1` bypasses the cache) in `internal/httpapi/handlers_directory.go`,
   registered in `server.go`.
6. **SPA** — extend `web/src/lib/api.ts` (`ParamUser`/`ParamGroup` kinds,
   `DirectoryEntry`, `DirectoryPayload`, `api.directory`); in `ActionsView.vue`
   load the directory per project, render two shared `<datalist>` elements (one
   for users, one for groups) and wire the matching parameters to them, with a
   count, a refresh button, an error warning and a truncated warning. Add the new
   keys to all seven locale catalogues, argument-less so `check-i18n.mjs` passes.
7. **Docs** — `docs/api.md` (settings response, directory route), `docs/gam.md`
   (new recipe, directory semantics, cache) and `docs/testing.md` (new tests).
8. **Tests** — catalogue kinds and the new recipe in
   `internal/services/actions_test.go`; `parseDirectoryCSV` table tests in
   `internal/services/directory_test.go`; the settings payload shape in
   `internal/httpapi/server_test.go`.
9. **Verification** — `go test ./...`, `go vet ./...`, then
   `cd web && npm run typecheck && npm run check:i18n && npm run build`, plus the
   Dependabot/CodeQL checks before and after the push.

## Risks

- **Directory cost.** `gam print users` on a 100 000 account is slow and large.
  Mitigations: it runs from the cache, only on demand, under a two-minute cap,
  with an eight-megabyte buffer, a 20 000-entry parse cap and a `truncated` flag
  the UI surfaces. The picker stays optional: a value not in the list is still
  accepted.
- **A failing GAM call must not break the page.** The endpoint answers partial
  results plus an `error` string; the SPA falls back to the plain text input.
- **Caching a failure.** A failed listing is cached for five minutes like a
  successful one, so a transient error is not hammered; the refresh button sends
  `?refresh=1`.
- **Concurrent first loads.** Two requests can start the same two GAM processes
  before either fills the cache; this is bounded by the browser making one call
  per project selection and is preferred over a global lock that would block
  other projects.
- **GAM field names.** `print users fields primaryEmail,fullname` and
  `print groups fields email,name` follow the documented CSV field names, but the
  parser is column-agnostic: it finds the address by value, so a different header
  or a single-column listing still parses.
