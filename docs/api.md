# HTTP API

All JSON endpoints live under `/api`. The SPA is served from the same origin, so
the session cookie travels automatically. Scripts use
`Authorization: Bearer wg_…` instead.

Errors use one envelope:

```json
{ "code": "validation_error", "error": "human readable", "field": "slug" }
```

| Code | Status |
|---|---|
| `validation_error` | 400 |
| `unauthorized` | 401 |
| `forbidden` | 403 |
| `not_found` | 404 |
| `conflict` (also "busy") | 409 |
| `too_many_runs` | 429 |
| `internal_error` | 500 |

## Public

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/health` | `{status, database, gam, uptime_s}` for the container probe. |
| GET | `/api/version` | Build metadata. |
| GET | `/api/auth/session` | Mode, authentication state, captcha site key, defaults, locales, GAM version. |
| POST | `/api/auth/login` | `{login,password,captcha}`; sets the session cookie. |
| POST | `/api/auth/logout` | 204; expires the cookie. |
| GET | `/api/auth/keycloak` | 302 to the OIDC provider. |
| GET | `/api/auth/callback` | OIDC callback; 302 back to the SPA. |

## Projects

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/projects` | List with `section_exists` and the credential flags. |
| POST | `/api/projects` | `ProjectInput`; creates the section and the directories. |
| GET | `/api/projects/:slug` | One project view. |
| PUT | `/api/projects/:slug` | Update (the slug is immutable). |
| DELETE | `/api/projects/:slug` | Remove the section and the row (files stay). |
| POST | `/api/projects/:slug/verify` | `gam version`; 200 when ok, 422 when not. |
| POST | `/api/projects/:slug/credentials` | Multipart `kind=client_secrets|service_account` + `file`. |
| POST | `/api/projects/import` | Adopt every gam.cfg section without a project. |
| GET | `/api/projects/:slug/jobs` | Jobs of one project. |
| POST | `/api/projects/:slug/jobs` | Create a job. |

`ProjectInput`:

```json
{
  "slug": "acme", "name": "Acme", "domain": "acme.test",
  "customer_id": "my_customer", "admin_email": "admin@acme.test",
  "auth_mode": "oauth2", "enabled": true
}
```

## Runs

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/runs?project=&status=&limit=&offset=` | History without output. |
| POST | `/api/runs` | `{project, command}` or `{project, argv, interactive}`; 202 with the run. |
| GET | `/api/runs/:id` | One run with `output`. |
| GET | `/api/runs/:id/stream` | SSE: `snapshot`, `chunk`, `state`, `end`. |
| POST | `/api/runs/:id/input` | `{line}` for an interactive run. |
| POST | `/api/runs/:id/cancel` | Kill the process group. |

SSE event:

```json
{ "seq": 12, "type": "chunk", "stream": "stdout", "text": "…", "at": "…" }
```

`snapshot` carries the whole transcript so far, so a reconnect never loses
output; `end` carries the final `run` object. The server sends a comment ping
every 20 seconds.

## Jobs

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/jobs?project=` | List. |
| GET | `/api/jobs/:id` | One job. |
| PUT | `/api/jobs/:id` | `JobInput`. |
| DELETE | `/api/jobs/:id` | Delete (the history stays). |
| POST | `/api/jobs/:id/run` | Start now; 202 with the run. |

## GAM, settings, tokens, audit

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/gam` | Version, arch, glibc, installs, latest release, update state. |
| POST | `/api/gam/update` | `{version}`; downloads, verifies, smoke-tests, activates. |
| POST | `/api/gam/activate` | `{version}`; switch/rollback. |
| GET / PUT | `/api/settings` | The nine runtime settings (PUT validates against the ceilings). |
| GET / POST | `/api/tokens` | List / create (the plaintext is returned once). |
| DELETE | `/api/tokens/:id` | Revoke. |
| GET | `/api/audit?project=&action=&operator=&limit=&offset=` | Audit log. |
| GET | `/api/dashboard` | Counters, last run, GAM version. |

## cURL example

```bash
TOKEN=$(curl -s -c jar -H 'Content-Type: application/json' \
  -d '{"login":"admin@example.com","password":"…"}' \
  http://localhost:3000/api/auth/login >/dev/null && echo jar)

curl -s -b jar -H 'Content-Type: application/json' \
  -d '{"project":"acme","command":"print users"}' \
  http://localhost:3000/api/runs

curl -s -b jar http://localhost:3000/api/runs/42 | jq -r .output
```
