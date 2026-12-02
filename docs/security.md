# Security

webgam drives a Google Workspace **super-admin** account, so the container is
the trust boundary. Everything below assumes the operator already controls who
can reach the port.

## Secrets inventory

| Secret | Where | Notes |
| --- | --- | --- |
| `ENCRYPTION_KEY` | env | 32 random bytes, base64 (`openssl rand -base64 32`). Signs the session and OIDC cookies. Rotating it logs every operator out. |
| `ACCOUNT_PASSWORD` | env | The local operator's password. Validated at startup: at least 12 characters and no placeholder word. |
| `DB_PASSWORD` | env | Database only. |
| `KEYCLOAK_CLIENT_SECRET` | env | OIDC client secret. |
| `RECAPTCHA_SECRET_KEY` | env | Server half of the captcha. |
| `client_secrets.json`, `oauth2.txt`, `oauth2service.json` | `/data/gam/projects/<slug>/` | Google credentials; the real crown jewels. Mode `0600`, folder `0750`. |
| API token | shown once | Only its SHA-256 is stored. |

Nothing replayable is written to the database: no password, no token secret, no
Google credential. `docker/.env` is the one host file that must not be
world-readable — `chmod 600 docker/.env`.

The local password is compared with `crypto/subtle.ConstantTimeCompare` against
the plaintext in the environment. That is deliberate: there is no user table, so
there is nothing to hash against, and a hash in the env decrypts to the same
secret anyway. Use Keycloak if you need real identity management.

## Login

`AUTH_METHOD` picks one of three modes:

| Mode | Behaviour |
| --- | --- |
| `none` | No login at all; every request is `anonymous`. Only behind an authenticating proxy. |
| `account` | Single local account, optional reCAPTCHA v2/v3. |
| `keycloak` | OIDC authorization-code flow with PKCE; `KEYCLOAK_ACCOUNTS` is an allow-list of subjects, emails or usernames. |

The account form is protected by an in-memory budget: **5 failures per
`IP|login` in 15 minutes**, then `429 rate_limited` until the window expires.
Every failure is audited (`login_failed`), and so is every success (`login`).

Keycloak runs the full authorization-code + PKCE flow: the `state` and the
`code_verifier` live in a signed, HttpOnly `webgam_oidc` cookie that is cleared
on the callback, the state is compared in constant time, and the code is
redeemed server-side against the token endpoint discovered from
`KEYCLOAK_ISSUER` — the client secret never reaches the browser. Claims come
from the userinfo endpoint, falling back to the `id_token` payload; that payload
is not re-verified, because it was just received from the issuer's token
endpoint over TLS. A login outside `KEYCLOAK_ACCOUNTS` is refused once the
identity is established. Signing out is an RP-initiated logout:
`/api/auth/keycloak/logout` clears the cookies and redirects to the discovered
`end_session_endpoint` with the login's `id_token` as `id_token_hint`, so the
provider session ends with the console one.

## Sessions and CSRF

- `webgam_session` — HMAC-SHA256 signed blob (`payload.signature`), HttpOnly,
  `SameSite=Lax`, `Path=/`, `Secure` whenever `APP_URL` starts with `https://`,
  `Max-Age` = `SESSION_TTL_HOURS` (12 by default, max 30 days). The identity and
  its expiry live inside the payload, so there is no server-side session store
  and a restart keeps logins intact.
- `webgam_idt` — the raw `id_token` of a Keycloak login, HttpOnly,
  `SameSite=Lax`, `Path=/api/auth/keycloak`, so only the OIDC routes receive it.
  It is sent back as `id_token_hint` at logout and cleared with the session. It
  is not signed by webgam (it is the provider's JWT) and never grants anything:
  authorisation reads the session cookie.
- `webgam_csrf` — readable by the SPA on purpose. Every mutating `/api/...`
  request must echo it in `X-CSRF-Token`; the comparison is constant-time.
  `SameSite=Lax` already blocks cross-site POSTs from other origins, so this is
  the second lock, not the only one.
- `/api/v1/...` is exempt from CSRF: it never reads cookies, so a cross-site
  page cannot borrow a browser session through it.
- `POST /api/session` needs the CSRF cookie as well: load the console once
  (`GET /api/session` seeds `webgam_csrf`) and echo it in `X-CSRF-Token`. The
  login budget is keyed on `IP|login`.
- The two cookies have **different** `HttpOnly` settings on purpose. The session
  cookie is written with a literal `HttpOnly: true` (`setSessionCookie`), so no
  JavaScript can read it. `webgam_csrf` is written by `setCSRFCookie` with
  `HttpOnly: false`, because the SPA has to read it to copy it into the header;
  it carries no credential, only a random value the server compares against the
  cookie of the same request. Making it unreadable would break the mechanism
  without removing any capability from an attacker who can already run script
  in the page.

## API tokens

Several tokens, minted in the console:

- `wg_` + 32 random bytes, base64url. Shown once, then only `sha256(secret)` is
  stored; lookups compare digests with `hmac.Equal`.
- The console shows only the first characters as `prefix`.
- Accepted as `Authorization: Bearer wg_...` or `X-API-Token`.
- Each token carries a unique name and free-form `labels`. The name is the
  operator in the audit trail (`api:<name>`); labels are only display and
  grouping metadata, so a leaked token can be traced to the system that held it
  and revoked without disturbing the others.
- One token per consumer is the point: a CI runner, a monitoring probe and a
  script never share a secret, and revoking one leaves the rest working.
- Two allow-lists apply: the token's own `allowed_cidrs`, plus `TRUSTED_PROXIES`
  deciding which address that is. Both are CIDR lists, IPv4 and IPv6; empty means
  "any". A request is rejected with `403 ip_not_allowed` when the list refuses
  the caller.
- Rotation replaces the hash in place, so the previous secret dies immediately
  and the CIDR list survives. Revoking sets `revoked_at`; the row stays for the
  audit trail and is excluded from authentication.
- `last_used_at` / `last_used_ip` are updated on use, so an unexpected caller is
  visible in the console.

## What the API cannot do

The token API is read/execute only: no project creation, no credential upload,
no settings change, no token management, no audit read. A stolen token can run
what the GAM account can already run — which is why the token also has an IP
allow-list and why `GAM_ALLOW_RAW_COMMANDS=false` is worth considering.

## Preprogrammed actions

The recipes on the Actions page are not a reduced-permission path: they run the
same argv through the same guard as a typed command, with the same credentials.

- **Destructive recipes need an explicit confirmation.** The API refuses one
  without `confirmed: true` (`invalid_request`) and the UI asks for a checkbox
  before it enables the button, because the recipe renames, archives, moves or
  delegates — things that cannot be undone from the console.
- **The token API reaches them too.** A stolen token can run `transfer-drive` or
  `offboard-user` against any enabled project, so the IP allow-lists and
  `GAM_ALLOW_RAW_COMMANDS=false` matter more than before: with strict mode on,
  only the inspection recipes are offered (`action_blocked` for the rest).
- **Parameters cannot become a command.** Values are validated per kind (email,
  user, group, Drive ID, calendar ID, free text), rejected when they contain
  control characters or start with `-`, and inserted as a single argv element.
  Nothing is re-parsed and no shell is involved.
- **Output is scraped, and that is contained.** Only `move-drive-new-shared`
  reads a value back (the Shared Drive ID). A malformed scrape aborts the run
  before the step that would use it, so a wrong ID can never reach an ACL call.
- **Everything is audited.** Each action is a run: `run.start` on the way in and
  the final status on the way out, with the recipe name in the target. A project
  delete adds `project.delete`.

The parameter pickers read `GET /api/projects/:slug/directory`, a console-only
endpoint: it runs the two `print` listings through `gam.Validate(argv, false)`,
so it is read-only by construction, and the token API does not expose it. The
listing is cached for five minutes and capped in time, bytes and rows, so it
cannot be turned into a way to hold a GAM process open.

## Command injection

argv is built by `gam.Split` without a shell, so quoting, `;`, backticks and
`$(...)` are never interpreted. The guard rejects empty tokens, control
characters, invalid UTF-8, more than 128 tokens, tokens longer than 1024 bytes,
a leading option as the first token, `select`, and `config ... save`. With
`GAM_ALLOW_RAW_COMMANDS=false` only read-only families are accepted and the
destructive verbs are refused anywhere in the argv.

## Path traversal

Project slugs must match `[a-z0-9][a-z0-9_-]{0,31}` before they become a path
segment. A `config_dir` from `gam.cfg` is resolved and must stay inside
`GAM_CONFIG_DIR`; anything with `..` or an absolute path outside the mount is
rejected. Uploads are limited to 1 MiB and written with `0600`.

Run artifacts are addressed by the numeric run id and a two value allow-list
(`stdout`, `stderr`), so a download request cannot name a file: the path is
built by the server and the id comes from the URL as an integer.

## Run output on disk

- `runs/<id>/` is `0750` and the three files are `0640`; the mode is applied
  after creating the file so a permissive umask cannot expose it.
- A download is authenticated exactly like every other call — session cookie
  plus CSRF for the console, bearer token with its CIDR list for the API — and
  is written to the audit trail as `run.download` with the size.
- Only the chunks of the GAM process are spooled. The transcript lines the
  server writes stay in the row, so an artifact cannot be used to smuggle
  server-authored text into a parse of GAM output.
- The artifact budget bounds the volume: `GAM_RUN_OUTPUT_MAX_BYTES` per stream
  plus the event log (1 MiB floor, 32 MiB ceiling per run), and
  `retention_days` removes the folder with the row. Watch the folder with
  `du -sh "$GAM_HOST_DIR/runs"`.
- A run whose artifact hit its budget is stored with `output_complete: false`;
  a download of it says so in `X-Output-Complete`. Never treat a truncated file
  as the whole export.

## Container and filesystem

- Runs as UID/GID **10001**, not root. The entrypoint starts as root only to
  take ownership of a bind-mounted data folder (`WEBGAM_CHOWN_DATA=true`,
  `chmod 0700`) and then `exec gosu 10001:10001`, so PID 1 stays the app and
  signals/exit codes are preserved. Set `WEBGAM_CHOWN_DATA=false` when the host
  folder is already owned by 10001 or the container runs as 10001.
- The Go binary is static (`CGO_ENABLED=0`) and the runtime stage carries only
  `ca-certificates`, `libgcc-s1` (PyInstaller needs it) and `gosu`.
- `/data/gam` is the only writable state; the image also runs with
  `--read-only` plus a `--tmpfs /tmp`.
- GAM runs with `HOME`, `TMPDIR`, `GAMCFGDIR`, `GAMUSERCONFIGDIR`, `OAUTHFILE`
  and `OAUTHSERVICEFILE` pinned by the server, and those names are stripped from
  the inherited environment, so no run can be pointed at another project's
  credentials.

## Network

- Terminate TLS in front of the container and set `APP_URL=https://...`, which
  turns on the `Secure` cookie flag. The binary itself speaks plain HTTP.
- `APP_TRUST_PROXY=true` together with `TRUSTED_PROXIES` is what makes
  `c.ClientIP()` see the real address; without it, IP allow-lists and the login
  budget see the proxy.
- Run the database on a private network; `DB_TLS=verify-full` for anything that
  crosses a public link.

## Audit trail

Every mutation is recorded in `audit_logs` with operator, client IP, action,
project, target and detail: `login`, `logout`, `login_failed`, `project.sync`,
`project.update`, `project.credentials`, `project.verify`, `run.start`,
`run.cancel`, `run.download`, `batch.start`, `batch.cancel`, `batch.retry`,
`token.create`, `token.update`, `token.rotate`, `token.revoke`,
`settings.update`. The table is append-only; retention pruning is the only
delete.

## Reporting an incident

Rotate `ACCOUNT_PASSWORD`, `ENCRYPTION_KEY` and the API token, then rotate the
Google credential by re-running `gam oauth create` (or re-uploading the service
account key). Deleting `/data/gam/cache` is always safe.
