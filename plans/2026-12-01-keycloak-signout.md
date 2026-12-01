# Keycloak sign-out must end the SSO session

## Context

With `AUTH_METHOD=keycloak` the **Sign out** link only called `DELETE
/api/session`, which clears the `webgam_session` cookie
(`internal/httpapi/handlers_auth.go`) and writes the audit row. Keycloak's own
SSO cookies stay alive, so the next "Sign in with Keycloak" logs the user
straight back in and every other Keycloak-protected application still sees them.

The OIDC discovery document already carries `end_session_endpoint`
(`Discovery.EndSessionEndpoint` in `internal/services/auth_keycloak.go`) but
nothing uses it, and the `id_token` returned by the code exchange is only
decoded for claims and then discarded.

## Goal

- Signing out with `AUTH_METHOD=keycloak` performs **RP-initiated logout**: a
  redirect to the provider's `end_session_endpoint` with the login's
  `id_token_hint`, so the Keycloak session dies with the console one.
- The local session is cleared even when the provider cannot be reached.
- The optional `KEYCLOAK_POST_LOGOUT_REDIRECT_URI` brings the browser back to
  webgam after the logout (it must also be registered in Keycloak).
- `AUTH_METHOD=account` keeps the current `DELETE /api/session` behaviour.

## Steps

1. **Service** — `internal/services/auth_keycloak.go`: `Exchange` returns the
   raw `id_token` as a second value; add `EndSessionURL(ctx, idTokenHint,
   postLogoutRedirect)` and a pure `endSessionQuery` helper that always sends
   `client_id`, adds `id_token_hint` when known and adds
   `post_logout_redirect_uri` only when configured.
2. **Cookie** — `internal/services/auth.go`: `IDTokenCookie = "webgam_idt"`.
   `internal/httpapi/server.go`: extract `writeCookie(..., path, ...)` so the
   token cookie can be scoped to `/api/auth/keycloak` (it is not sent with every
   console request), with `setIDTokenCookie` / `clearIDTokenCookie`.
3. **Callback** — `internal/httpapi/handlers_keycloak.go`: keep the `id_token`
   in `webgam_idt` (skipped above 3800 bytes, with a warning, so a role-heavy
   realm can never produce a broken cookie).
4. **Endpoint** — `GET /api/auth/keycloak/logout`: 404 outside keycloak mode,
   audit the `logout`, clear `webgam_session`, `webgam_oidc` and `webgam_idt`,
   `302` to `EndSessionURL`; on discovery failure log and `302` to `/`.
5. **Config** — `Keycloak.PostLogoutRedirect` from
   `KEYCLOAK_POST_LOGOUT_REDIRECT_URI` (default empty = omit the parameter, so an
   unregistered URI can never make Keycloak answer `400`); validated as an
   absolute http(s) URL when set.
6. **SPA** — `web/src/App.vue`: in keycloak mode navigate the whole page to
   `/api/auth/keycloak/logout`; account mode keeps `session.logout()` + router.
7. **Docs and env** — `docs/authentication.md` (signing-out section, client
   field, symptom rows), `docs/configuration.md`, `docs/api.md`,
   `docker/.env.example`.
8. **Tests** — `internal/services/auth_keycloak_test.go` (query builder,
   endpoint with `?`, encoding) and `internal/httpapi/handlers_keycloak_test.go`
   (404 outside the mode; provider round-trip through a fake discovery server;
   local-only fallback with cookies cleared).
9. **Ship** — `go build`, `go vet`, `go test -race`, `npm run typecheck`,
   `npm run check:i18n`, `npm run build`, then the post-push GitHub checks.

## Risks

- **Cookie size**: a keycloak realm with many role/group claims can produce an
  `id_token` near the 4 KB cookie limit. The path-scoped cookie, the 3800-byte
  guard and the `client_id`-only fallback keep the login working; logout then
  shows Keycloak's confirmation screen instead of being silent.
- **Older sessions** (no `webgam_idt`) log out through `client_id` only: the SSO
  session still ends, after a confirmation screen.
- **Client configuration**: `post_logout_redirect_uri` must be registered, and
  Keycloak answers `400` otherwise. That is why the parameter stays optional and
  empty by default.
- **Forced logout**: a cross-site GET to the endpoint logs the user out. The
  operation is idempotent and non-destructive, and RP-initiated logout is a GET
  by specification.
- **Issuer unreachable**: the local session is cleared and the SSO session
  survives — the same failure mode as an unreachable login.
