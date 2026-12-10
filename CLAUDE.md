# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

# Hearth: notes for AI agents

Hearth is a family dashboard for a 27" 2560×1440 touchscreen on a Raspberry Pi 5.
Read README.md for the layout and for how to add a feature.

## Commands

- `make dev`: Go API on :8080 + Vite on :5173 (Vite proxies `/api`). `make dev-fake`: same against `cmd/fakegoogle`, with `data/fake.db`.
- `make check`: gofmt, `go vet`, `go test ./...`, `tsc --noEmit`. There are no frontend tests.
- One test: `go test ./internal/grocery -run TestName`.
- `make build` / `make build-pi` / `make deploy PI=user@host`.
- `make release V=0.2.0`: tags, builds for the Pi here, and publishes a GitHub Release with `gh`. The Pi updates itself from this (public) repo's releases (`internal/update`).
- Env: `HEARTH_ADDR` (`:8080`), `HEARTH_DB` (`data/hearth.db`; photos live beside it), `HEARTH_GOOGLE_FAKE`.
- `hearth reset-pins` clears parents' PINs for a locked-out family.

## How it fits together

- `cmd/hearth/main.go` builds every dependency and the ordered `[]module.Module` list. Shared services (`settings`, `people`, `auth`, `google`) are constructed there and passed into the features that need them (e.g. `calendar` and `chores` take the `people` module).
- `module.Migrate` applies all modules' migrations in list order; modules implementing `module.Runner` get `Run(ctx)` started after migrations and stopped before the DB closes.
- `server.New` mounts each module's `Routes`, wraps them in the parents' lock, and serves the embedded React app.
- Tests: `apitest.Open` (temp SQLite) → `apitest.Serve(t, conn, modules...)` → `apitest.Call`/`Expect`/`Decode`.

## Stack decisions (settled, don't re-litigate)

- **Go server:** standard library `net/http` only (Go 1.22+ routing patterns like `GET /api/x/{id}`). No web framework.
- **SQLite:** `modernc.org/sqlite`, which is pure Go. Never switch to `mattn/go-sqlite3`: it needs cgo, which breaks `CGO_ENABLED=0` cross-compiling for the Pi.
- **React + TypeScript + Vite** in `web/`, with React Router for the wall (`/`) and Settings (`/settings/:section`). No Next.js, no Redux.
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
- **The wall** is a 2560×1440 stage scaled to fit (`web/src/wall/Wall.tsx`); in a window taller than 16:9 the stage grows taller, so pages must stretch, not assume 1440px.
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
- **Wall widgets** live in `web/src/features/<name>/<Name>Widget.tsx` and take their data as props; a `use<Name>()` hook fetches it. Each feature's setup is a section of Settings (`<Name>Settings.tsx`). Every widget has an empty state that says where in Settings to set it up.
- **Icons** are SVGs in `web/src/components/Icon.tsx`, never emoji: the Pi has no colour emoji font.
- **Migrations** are numbered SQL files, never edited after they ship. Tables are `STRICT` and prefixed with the feature id.
- **One database connection.** `db.Open` allows a single connection, so never run a query while a `rows` loop is open, and never hold a transaction (or open rows) across a call to Google or any other network service: fetch first, then write.
- **Google** (`internal/google`): features call `Get`/`Send`, which refresh and save the token. Tests and `make dev-fake` use `internal/google/fakegoogle`, which copies the real APIs' quirks; when you rely on a new Google behaviour, add it to the fake and say so. Never log tokens or the client secret.
- **The parents' lock.** Once a parent has a PIN, every non-GET request needs an unlocked session (`internal/server` `guard`, `internal/auth`). Kids' wall actions are an explicit allowlist, `openToEveryone` in `internal/server/server.go`; a new route is locked until it's listed there, so think about whether kids need it. GETs are open to anyone on the network, so never return a secret from one.
- **Syncs keep the last good copy.** When Google can't be reached, or a calendar fails to load, the wall keeps showing what it had and says it's not updating; nothing is wiped on doubt.

## Working with the owner

- The owner knows Go and Vue well and is learning React. They rarely read code.
- When you introduce a React idea for the first time, explain it briefly in your reply, mapped to its Vue equivalent where one exists. Keep it to a sentence or two.
- Before saying work is done, run `make check`, and `make build-pi` if anything touched the build.
