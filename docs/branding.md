# Branding

## Name

`webgam` — lowercase, one word, in UI text, the image name and the docs. The
binary is `webgam`; the Go module is `github.com/ivancarlosti/webgam`.

## Tagline

> The web GUI for GAM

Used under the logo in the sidebar and as the page subtitle.

## Logo

`web/public/logo.svg`: a rounded blue square with a terminal prompt (`>_`) and a
status dot. It is embedded in the SPA and served at `/logo.svg`.

## Colours

The palette is the same as the sibling `sync` project, defined as HSL triples in
`web/src/style.css` so Tailwind can compose opacity:

| Token | Light | Dark |
|---|---|---|
| `primary` | `221 83% 53%` | `217 91% 60%` |
| `background` | `0 0% 100%` | `222 47% 11%` |
| `foreground` | `222 47% 11%` | `210 40% 98%` |
| `destructive` | `0 72% 51%` | `0 63% 50%` |
| `success` | `142 71% 45%` | `142 69% 45%` |
| `warning` | `38 92% 50%` | `38 92% 55%` |

The terminal pane is always dark (`#0b1120`) with slate text, in both themes:
logs read the same regardless of the surrounding mode.

## Typography

System fonts only — no webfont is fetched (offline and strict CSP). The stack
lists one face per script of the shipped locales. The terminal uses the system
monospace stack.

## Screenshots

Documentation screenshots belong in `docs/screenshots/`. They must show the real
UI (no mockups) and must not contain real domain names, e-mail addresses or
tokens; use the `example.com` fixtures of the test environment.
