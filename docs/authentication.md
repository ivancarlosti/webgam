# Authentication

`webgam` supports three modes, selected with `AUTH_METHOD`. The mode is public
(`GET /api/auth/session`) so the login screen can adapt before anybody signs in.

## `none`

Every request is the synthetic `administrator` identity. Use it only on a
trusted network (a lab, a laptop, a VPN-only host). The login screen explains
the exposure and lets the operator continue.

## `account`

A single local operator, configured with `ACCOUNT_LOGIN` and
`ACCOUNT_PASSWORD`.

- The password must be at least 12 characters and must not be a published
  placeholder; boot fails otherwise.
- The comparison is constant-time (`crypto.Equal`).
- Ten failures from one address within fifteen minutes block that address for
  fifteen minutes.
- Optional reCAPTCHA (`RECAPTCHA_CLIENTID` + `RECAPTCHA_CLIENTSECRET`): the SPA
  renders the checkbox from `https://www.google.com/recaptcha/api.js` (allowed
  by the CSP) and the server verifies the token with Google before comparing the
  credentials.

The session is a signed, HttpOnly, SameSite=Lax cookie (`webgam_session`) whose
HMAC key is derived from `ENCRYPTION_KEY`. `Secure` is set automatically when
`APP_URL` is HTTPS.

## `keycloak`

Authorization-code flow with PKCE against `<KEYCLOAK_BASE_URL>/realms/<realm>`.

1. `GET /api/auth/keycloak` discovers the realm, builds the authorization URL
   with an S256 challenge and stores `state` + verifier in a signed, ten-minute
   cookie.
2. The callback compares `state` in constant time, exchanges the code and calls
   the **userinfo** endpoint. The ID token is never trusted for identity: only
   the TLS-protected token exchange and userinfo response are.
3. The e-mail must match `KEYCLOAK_ACCOUNTS` (full address, `@domain`, or bare
   domain). A refused account gets `/login?error=oidc`.

Logging out clears the local cookie. The realm's own session (SSO) is not
ended; use the provider's logout if the operator must be signed out everywhere.

## API tokens

Scripts use `Authorization: Bearer wg_…`.

- `POST /api/tokens` returns the plaintext **once**; only the SHA-256 hash is
  stored, so a database dump cannot be replayed.
- A token authenticates as its own name (`kind: token`) and is audited like a
  session.
- `DELETE /api/tokens/:id` revokes it immediately.
- Tokens are ignored in `none` mode, where every request is already open.

## Session lifecycle

- TTL: `SESSION_TTL_HOURS` (default 8).
- Any 401 in the SPA clears the local session and returns to `/login` with the
  attempt's target preserved in `redirect_to`.
- Logins, failed logins and logouts are written to the audit log with the client
  address.
