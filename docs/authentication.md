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

OIDC authorisation-code flow with PKCE (`internal/services/auth_keycloak.go`).

There is **no realm, client or provider field in the console** — Keycloak is
configured entirely through the environment, and the realm is part of
`KEYCLOAK_ISSUER`. In this mode the login page shows one button
("Sign in with Keycloak") that calls `GET /api/auth/keycloak/start`.

1. `GET /api/auth/keycloak/start` builds the redirect — a random `state` plus a
   PKCE verifier, kept in a signed `webgam_oidc` cookie (HttpOnly, ten minutes)
   — and sends the browser to the `authorization_endpoint` published in
   `<KEYCLOAK_ISSUER>/.well-known/openid-configuration`.
2. `GET /api/auth/keycloak/callback?code=...&state=...` compares the state in
   constant time, exchanges the code against the issuer's token endpoint
   server-side (the client secret never reaches the browser) and turns the
   identity into the session cookie.
3. `KEYCLOAK_ACCOUNTS` allow-lists subjects, emails or usernames; empty lets in
   everyone the provider authenticates.

### Configuring Keycloak

**1. Build the issuer URL.** `KEYCLOAK_ISSUER` is a URL, not a realm name:

| Keycloak | Issuer |
| --- | --- |
| 17 and newer | `https://sso.example.com/realms/RestrictSSO` |
| 16 and older | `https://sso.example.com/auth/realms/RestrictSSO` |

The admin console shows it under Realm settings → General → *Endpoints* →
**OpenID Endpoint Configuration** (the `issuer` field of that JSON). webgam
fetches `<issuer>/.well-known/openid-configuration` with the container's CA
store, so check it answers `200` there — the image has no `curl`/`wget`/`python3`,
use `openssl` or the host:

```bash
curl -s https://sso.example.com/realms/RestrictSSO/.well-known/openid-configuration | head -c 200
docker run --rm --entrypoint /usr/bin/openssl webgam:dev \
  s_client -connect sso.example.com:443 -servername sso.example.com </dev/null | head -5
```

A certificate the container does not trust (internal CA, self-signed) makes the
login fail with `x509: certificate signed by unknown authority`. Add the CA
before starting, and repeat after every recreation because `/etc/ssl` is not
persisted:

```bash
docker cp internal-ca.crt webgam:/usr/local/share/ca-certificates/internal-ca.crt
docker exec -u 0 webgam update-ca-certificates
docker restart webgam
```

**2. Create the client** (Clients → Create client):

| Field | Value |
| --- | --- |
| Client type | OpenID Connect |
| Client ID | `webgam` — whatever you set as `KEYCLOAK_CLIENT_ID` |
| Client authentication | **On**: webgam needs a client secret |
| Standard flow | **On** (authorization code) |
| Direct access grants | Off |
| Valid redirect URIs | `${APP_URL}/api/auth/keycloak/callback` |
| Valid post logout redirect URIs | `${APP_URL}/` — only when `KEYCLOAK_POST_LOGOUT_REDIRECT_URI` is set |
| PKCE Code Challenge Method | `S256` (Advanced tab; webgam always sends S256) |

**3. Copy the secret** from the client's Credentials tab into
`KEYCLOAK_CLIENT_SECRET`.

**4. Restrict who gets in** (optional, recommended) with `KEYCLOAK_ACCOUNTS`, a
comma separated list of usernames, emails or subject ids.

`APP_URL` must be the public URL of webgam, byte for byte — scheme, host and
port — because the callback is registered as
`${APP_URL}/api/auth/keycloak/callback`.

```ini
AUTH_METHOD=keycloak
APP_URL=https://gam.example.com
KEYCLOAK_ISSUER=https://sso.example.com/realms/RestrictSSO
KEYCLOAK_CLIENT_ID=webgam
KEYCLOAK_CLIENT_SECRET=the-secret-from-the-credentials-tab
KEYCLOAK_ACCOUNTS=admin@example.com,ops@example.com
# optional: come back to webgam after the logout (register it in the client too)
KEYCLOAK_POST_LOGOUT_REDIRECT_URI=https://gam.example.com/
```

The issuer must be reachable from **both** sides: the browser is redirected to
it, and the container fetches the discovery document and the token endpoint.

| Symptom | Cause |
| --- | --- |
| `invalid configuration: KEYCLOAK_ISSUER: must start with http:// or https://` | a bare realm name was set; use the full issuer URL from step 1 |
| Keycloak answers "Invalid parameter: redirect_uri" | the registered URI differs from `${APP_URL}/api/auth/keycloak/callback` |
| Log says `keycloak exchange failed` with `invalid_client` | wrong secret, or "Client authentication" is off |
| The browser lands on `/?auth_error=not_allowed` | the account is outside `KEYCLOAK_ACCOUNTS` |
| `unavailable: cannot reach the OIDC provider` | DNS/TLS from the container to the issuer — see the checks in step 1 |
| `x509: certificate signed by unknown authority` | the issuer's CA is not in the container store — see the `update-ca-certificates` recipe |
| `AUTH_METHOD=keycloak` but the button is missing | the server never started: check `docker compose logs webgam` |
| Sign out leaves the Keycloak session alive | the browser hit `DELETE /api/session` instead of `/api/auth/keycloak/logout`; check the SPA build, and the log for `the Keycloak session was not ended` |
| Keycloak asks "Do you want to log out?" on Sign out | the `webgam_idt` cookie is missing: the session predates this version, or the id_token was too large |
| Keycloak answers "Invalid redirect uri" on Sign out | `KEYCLOAK_POST_LOGOUT_REDIRECT_URI` is not in the client's Valid post logout redirect URIs |

### Signing out

The **Sign out** link does not stop at dropping the `webgam_session` cookie: a
keycloak session that keeps living at the provider signs the user straight back
in. The SPA therefore navigates to `GET /api/auth/keycloak/logout`, which

1. writes the `logout` audit entry,
2. clears `webgam_session`, `webgam_oidc` and `webgam_idt`,
3. answers `302` to the `end_session_endpoint` of the discovery document, with
   `client_id` and the `id_token_hint` of the login.

The `id_token` is kept in the `webgam_idt` cookie (HttpOnly,
`Path=/api/auth/keycloak`, same lifetime as the session). Keycloak needs it to
skip its confirmation screen, and it accepts an expired hint, so the cookie can
outlive the token. A token over 3800 bytes is not stored: the logout then falls
back to `client_id` only — the SSO session still ends, after a confirmation
screen.

`KEYCLOAK_POST_LOGOUT_REDIRECT_URI` (optional) is where Keycloak sends the
browser afterwards. Point it at `${APP_URL}/` to land on the login page, and add
the same value to the client's **Valid post logout redirect URIs** — Keycloak
answers `400` for an unregistered one. Left empty, the parameter is omitted and
the user stays on Keycloak's "You are logged out" page.

If the issuer cannot be reached the local cookies are cleared anyway; the
provider session then survives, exactly like a login that cannot reach it.

## Sessions and CSRF

| Item | Value |
| --- | --- |
| Cookie | `webgam_session`, `HttpOnly`, `SameSite=Lax`, `Secure` when `APP_URL` starts with `https://` |
| Logout cookie | `webgam_idt` holds the `id_token`, `HttpOnly`, `Path=/api/auth/keycloak`, so it is only sent to the Keycloak routes |
| Lifetime | `SESSION_TTL_HOURS` (default 12), signed with `ENCRYPTION_KEY` |
| CSRF | double submit: the SPA reads the `webgam_csrf` cookie (seeded by `GET /api/session`) and echoes it in `X-CSRF-Token` on every non-GET request — including the login `POST` |
| Logout | `DELETE /api/session` clears both cookies and writes an audit entry. With `AUTH_METHOD=keycloak`, `GET /api/auth/keycloak/logout` does that and then redirects to the provider's end-session endpoint |

`/api/v1` is exempt from CSRF on purpose: it never reads cookies, so a
cross-site request cannot borrow a browser session.

## API tokens

Any number of tokens, minted in the UI (Tokens) or with `POST /api/tokens`. A
token is a name plus optional labels, so a deployment can hand one token to CI,
one to monitoring and one to a script, and retire them independently.

- Format: `wg_` followed by 32 random bytes in URL-safe base64. Only the
  SHA-256 hash is stored, so a lost secret cannot be recovered — rotate it.
- The first eight characters of the random part are kept in clear as a display
  identifier (`wg_AbCdEfGh…`), which is what the token table shows.
- `labels` are free-form tags (`["ci","monitoring"]`); they are stored lowercased
  and deduplicated, at most 10 of them, 32 characters each. They are the axis
  the audit trail and the console group by — they grant nothing.
- A name is unique and is what the audit log shows as the operator
  (`api:<name>`). Leaving it empty on creation derives it from the prefix.
- `POST /api/tokens/:id/rotate` replaces the secret, keeping the name, the
  labels, the CIDR list and the creation metadata; the old secret stops working
  immediately. A revoked token cannot be rotated: create a new one.
- `DELETE /api/tokens/:id` revokes it for good and answers `204`. The row stays
  with `revoked_at` set for the audit trail, `GET /api/tokens` still lists it
  with `active: false`, and `/api/v1` calls made with the revoked secret are
  refused with `401 unauthorized`. Deleting again answers `404 token_missing`.
- `PATCH /api/tokens/:id` edits the name, the labels and the CIDR list without
  touching the secret. An empty `allowed_cidrs` clears the list.
- The per-token CIDR list is enforced on every `/api/v1` call, before the secret
  is even compared: `ip_not_allowed` (403) never reveals whether a token exists.
  IPv4 and IPv6 are accepted (`203.0.113.0/24`, `2001:db8::/32`, `::1`); an empty
  list accepts every address.
- Every successful call updates `last_used_at` and `last_used_ip`.

Send the secret as `Authorization: Bearer wg_...`; `X-API-Token: wg_...` is
accepted for clients that can only set a custom header. The caller appears in
run history and in the audit log as `api:<token name>`.

## Auditing

`audit_logs` records `login`, `login_failed`, `logout`, `project.sync`,
`project.update`, `project.credentials`, `project.verify`, `run.start`,
`run.cancel`, `token.create`, `token.update`, `token.rotate`, `token.revoke`
and `settings.update`, each with the operator, the client IP and the target.
Entries older than `GAM_RETENTION_DAYS` are pruned hourly.
