# Authentication

Two independent mechanisms:

- the **console** (`/api/...`) is guarded by a signed session cookie, one
  operator, chosen by `AUTH_METHOD`;
- the **automation API** (`/api/v1/...`) is guarded by a bearer token that is
  minted from the console and restricted by IP allow-lists.

## AUTH_METHOD=none

Every visitor is the built-in identity `anonymous` and the console has no login.
Use it only behind another authentication layer (an authenticating reverse
proxy, a VPN, a private network). The API token still works.

## AUTH_METHOD=account (default)

`ACCOUNT_LOGIN` + `ACCOUNT_PASSWORD` (12 characters minimum, no placeholder).
Details worth knowing:

- The comparison is constant-time over both fields (`crypto/subtle`), so a wrong
  login and a wrong password are indistinguishable.
- Five failures inside fifteen minutes lock that login/IP pair out for the rest
  of the window (`attempts` in `internal/services/auth.go`). The lockout is
  in memory: restarting the container clears it.
- Set `RECAPTCHA_SITE_KEY` and `RECAPTCHA_SECRET_KEY` to require a reCAPTCHA
  token on the form. Setting only one of the two is a configuration error.
- `GET /api/session` reports the mode, the identity and whether a login is
  active; it also seeds the SPA's default locale/theme and the version.

## AUTH_METHOD=keycloak

OIDC authorisation-code flow with PKCE (`internal/services/auth_keycloak.go`):

1. `GET /api/auth/keycloak/start` builds the redirect — a random `state` plus a
   PKCE verifier, kept in a signed `webgam_oidc` cookie (HttpOnly, ten minutes)
   — and sends the browser to `KEYCLOAK_ISSUER/protocol/openid-connect/auth`.
2. `GET /api/auth/keycloak/callback?code=...&state=...` compares the state in
   constant time, exchanges the code against the issuer's token endpoint
   server-side (no client secret in the browser) and turns the verified identity
   into the session cookie.
3. `KEYCLOAK_ACCOUNTS` allow-lists subjects, emails or usernames; empty lets in
   everyone the provider authenticates.

The redirect URI to register in the Keycloak client is
`${APP_URL}/api/auth/keycloak/callback`. `APP_URL` must match the public URL
exactly (scheme, host and port), or the callback is rejected.

## Sessions and CSRF

| Item | Value |
| --- | --- |
| Cookie | `webgam_session`, `HttpOnly`, `SameSite=Lax`, `Secure` when `APP_URL` starts with `https://` |
| Lifetime | `SESSION_TTL_HOURS` (default 12), signed with `ENCRYPTION_KEY` |
| CSRF | double submit: the SPA reads the `webgam_csrf` cookie (seeded by `GET /api/session`) and echoes it in `X-CSRF-Token` on every non-GET request — including the login `POST` |
| Logout | `DELETE /api/session` clears both cookies and writes an audit entry |

`/api/v1` is exempt from CSRF on purpose: it never reads cookies, so a
cross-site request cannot borrow a browser session.

## API tokens

One active token per instance, minted in the UI (Token) or with
`POST /api/token`.

- Format: `wg_` followed by 32 random bytes in URL-safe base64. Only the
  SHA-256 hash is stored, so a lost secret cannot be recovered — rotate it.
- The first eight characters of the random part are kept in clear as a display
  identifier (`wg_AbCdEfGh…`), which is what the token table shows.
- `POST /api/token/rotate` replaces the secret, keeping the name, the CIDR list
  and the creation metadata; the old secret stops working immediately.
- `DELETE /api/token` revokes it for good and answers `204`. Until a new token
  is created, rotate and network calls answer `404 token_missing`,
  `GET /api/token` reports `has_token: false` with a zero-valued token view, and
  `/api/v1` calls made with the revoked secret are refused with
  `401 unauthorized`.
- `PUT /api/token/network` sets the per-token CIDR list. Together with
  `API_IP_ALLOWLIST` it is enforced on every `/api/v1` call, before the secret
  is even compared: `ip_not_allowed` (403) never reveals whether a token exists.
- Every successful call updates `last_used_at` and `last_used_ip`.

Send the secret as `Authorization: Bearer wg_...`; `X-API-Token: wg_...` is
accepted for clients that can only set a custom header. The caller appears in
run history and in the audit log as `api:<token name>`.

## Auditing

`audit_logs` records `login`, `login_failed`, `logout`, `project.sync`,
`project.update`, `project.credentials`, `project.verify`, `run.start`,
`run.cancel`, `token.create`, `token.rotate`, `token.revoke`, `token.network`
and `settings.update`, each with the operator, the client IP and the target.
Entries older than `GAM_RETENTION_DAYS` are pruned hourly.
