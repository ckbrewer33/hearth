# Hearth: notes for AI agents

Hearth is a family dashboard for a 27" 2560×1440 touchscreen on a Raspberry Pi 5.
Read README.md for the layout and for how to add a feature.

## Stack decisions (settled, don't re-litigate)

- **Go server:** standard library `net/http` only (Go 1.22+ routing patterns like `GET /api/x/{id}`). No web framework.
- **SQLite:** `modernc.org/sqlite`, which is pure Go. Never switch to `mattn/go-sqlite3`: it needs cgo, which breaks `CGO_ENABLED=0` cross-compiling for the Pi.
- **React + TypeScript + Vite** in `web/`. No Next.js, no Redux, and no router until there is a second page.
- **TypeScript 7** (the Go-native compiler). No ESLint for now: typescript-eslint support for TS 7 is unverified.
- **Builds happen on the dev machine.** `make build-pi` cross-compiles; nothing is built on the Pi. The React app is embedded in the binary (`web/embed.go`).

## Conventions

- **Plain names.** A feature's id is what it is (`grocery`, `calendar`, `chores`) and is used everywhere: Go package, table prefix, API path, React folder. No themed or cute names.
- **One job per feature.** A feature owns only its own job: it gets its own module, and never rides along inside another one.
- **Comments say why**, never ticket or planning ids.
- **Test behaviour, not source text.** Go tests drive the HTTP API with `httptest` against a real SQLite file in `t.TempDir()`. Never grep source files in tests.
- **React:**
  - function components and hooks only,
  - data and API calls go in a custom hook (`useGroceryItems`), separate from the card component,
  - layout with flexbox and grid.
  These keep the code close to React Native, which the owner also wants to learn.
- **The wall** is a fixed 2560×1440 stage scaled to fit (`web/src/wall/Wall.tsx`).
  - CSS sizes are px on that stage.
  - Touch targets are at least `var(--tap)` (88px).
  - The page itself never scrolls; a long list scrolls inside its card.
- **Themes are data** (`web/src/theme/themes.ts`), applied by `applyTheme()` as CSS variables, so kid-made themes stored in the database will work the same way.
  - A theme picks five colours, a font and corners. Everything else is derived with `color-mix()` in `styles.css`. Sizes are never themeable.
  - Colours come in pairs; pick text by what it's painted on:
    - `--on-bg` for text straight on the wall,
    - `--on-surface` for text inside cards,
    - `--accent-text` for accent-coloured text.
  - Feature CSS uses only these variables, never raw colours. The exceptions are person colours, which are identity data, and photo overlays.
  - Never `transition` a colour: when a theme swaps the variables underneath, an animated colour can get stuck on the old value.
  - Fonts are bundled (`@fontsource-variable/*`), never system or CDN fonts, so the Pi looks like the dev machine.
- **Wall widgets** live in `web/src/features/<name>/<Name>Widget.tsx` and take their data as props. A `use<Name>()` hook fetches the real data; `sample*.ts` files hold labelled made-up data until a feature is built.
- **Icons** are SVGs in `web/src/components/Icon.tsx`, never emoji: the Pi has no colour emoji font.
- **Migrations** are numbered SQL files, never edited after they ship. Tables are `STRICT` and prefixed with the feature id.

## Working with the owner

- The owner knows Go and Vue well and is learning React. They rarely read code.
- When you introduce a React idea for the first time, explain it briefly in your reply, mapped to its Vue equivalent where one exists. Keep it to a sentence or two.
- Before saying work is done, run `make check`, and `make build-pi` if anything touched the build.
