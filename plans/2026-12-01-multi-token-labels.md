# Multiple labelled API tokens

## Context

The console mints **one** API token per instance: `services.Tokens.Create`
answers `409 token_exists` when a row is not revoked, and rotate, revoke and the
network update all resolve `Active()` instead of a token id. Operators running
several automations (CI, a scripts host, a monitoring probe) therefore share a
single secret and cannot tell them apart in the run history or the audit trail,
which both report `api:<token name>`.

The only token-looking knob in the environment is `API_IP_ALLOWLIST`, a
deployment-wide CIDR filter evaluated before the secret is compared. It cannot
be scoped per caller, so it is removed here in favour of the per-token CIDR list
that already exists on every token.

The IP parser (`internal/netutil`) already accepts IPv4 **and** IPv6, but every
example in the UI and the docs shows only IPv4 (`203.0.113.0/24`), so operators
never discover that `2001:db8::/32` or `::1` are valid.

## Goal

- Any number of API tokens; each carries a `name`, `labels` and its own CIDR
  allow-list.
- Create, rotate, edit (name/labels/CIDRs) and delete each token independently
  from the `/token` page and from `/api/tokens`.
- `API_IP_ALLOWLIST` removed from the config, the middleware, the API payload,
  `docker/.env.example` and the docs: the token's own list is the only network
  filter.
- IPv6 examples next to the IPv4 ones wherever an address is documented.
- The singleton error `token_exists` survives only as "that name is taken".

## Steps

1. **Model** — `internal/models/entities.go`: `APIToken.Labels` (comma separated,
   `size:255`) with `LabelList`/`SetLabels`; the type comment describes many
   tokens and keeps revocation as the audit-friendly delete. No migration code
   for the new column: `AutoMigrate` adds it. `AllowedCIDRs` pins
   `gorm:"column:allowed_cidrs"` — GORM named it `allowed_c_id_rs` in 1.x, and a
   stray column would read as "any address", so `Migrate` copies the old values
   over and drops the legacy column.
2. **Service** — `internal/services/tokens.go`: `List`, `Get`, `Create`,
   `Update`, `Rotate`, `Revoke`, `Count`; `ParseLabels` and `NormalizeName` as
   pure helpers (unit tested); `Authenticate`/`Touch` unchanged. Audit actions
   become `token.create`, `token.update`, `token.rotate`, `token.revoke`
   (`token.network` disappears with the merged update).
3. **Config** — drop `config.API`/`API_IP_ALLOWLIST` (`config.go`, `load.go`),
   the pre-authentication check in `auth_middleware.go` and the
   `global_allowlist` field of the token payload.
4. **HTTP** — `/api/tokens` (GET, POST), `/api/tokens/:id` (PATCH, DELETE) and
   `/api/tokens/:id/rotate` (POST) replace `/api/token*`. Console only.
5. **Dashboard** — `active_tokens` counter next to the documented `token_active`
   boolean.
6. **SPA** — `TokenView.vue` becomes a table with create/edit forms, label chips,
   per-row rotate and delete, and a secret modal; `api.ts` gains the new
   types/methods; `DashboardView.vue` shows the count. A revoked token stays in
   the table, dimmed, with its revocation date and no action buttons.
7. **i18n** — new `token.*` keys in all seven catalogues, unused ones removed,
   `npm run check:i18n` green.
8. **Docs and env** — `docker/.env.example` loses the API section;
   `configuration.md`, `api.md`, `authentication.md`, `security.md`, `setup.md`,
   `database.md`, `testing.md` and `README.md` describe the new model and show
   IPv6 examples.
9. **Tests** — `internal/services/tokens_test.go` (labels, names, CIDRs, view),
   `internal/netutil` bare-IPv6 case; `go vet`, `go test -race`, `npm run
   check:i18n`, `npm run typecheck`, `npm run build`.
10. **Ship** — conventional commit with `!` and a `BREAKING CHANGE:` footer,
    then the organisation's GitHub security checks after the push.

## Risks

- **Breaking API**: `/api/token*` is removed and `API_IP_ALLOWLIST` no longer
  exists. Existing tokens keep working (the hash lookup is unchanged); a
  deployment that relied on the global filter must set a per-token CIDR list,
  where an empty list still means "any address".
- **Soft delete**: `DELETE` sets `revoked_at` and the row stays for the audit
  trail, so a name cannot be reused by a unique index; uniqueness is enforced
  among non-revoked tokens in the service instead. `GET /api/tokens` returns
  those rows with `active: false` and the console renders them read-only.
- **Column rename**: a 1.x database stores the allow-list in `allowed_c_id_rs`.
  `Migrate` copies it into `allowed_cidrs` and drops the old column, so an
  upgrade cannot silently widen a restricted token to "any address".
- **Labels as text**: no join table and no global rename; a token list is small,
  so filtering by label happens in the SPA.
- **`global_allowlist` disappears** from `GET /api/token`; the SPA is shipped in
  the same binary, so no third party is affected in practice.
- **Revoked secrets** keep returning `401 unauthorized`, never `404`, so a probe
  cannot enumerate tokens.
