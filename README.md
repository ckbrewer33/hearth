# Hearth

A family dashboard for a kitchen wall touchscreen. It runs on a Raspberry Pi 5
and can be opened from any browser on the home network.

The wall's home page shows the clock, the next countdown (a vacation, a
birthday), weather, a quote for the day (a scripture, a saying), the family's
Google Calendars, today's chores, a rotating family photo and the grocery list. A menu down the left opens each one full
screen: the calendar by day, week or month; a column of chores per kid; photos
big or as a collage (anyone can add more there); the grocery list; the menu plan,
a week of dinners beside the shopping list, which parents fill in; house points,
an hourglass per kid; every countdown, soonest first; a drawing board, with a
gallery of what's been drawn; and a Theme page where
anyone, kids included, can change the wall's colours and wallpaper. Parents
choose which pages the menu shows.
Everything is set up in Settings (the gear), from the wall or a phone.

- **Server:** Go (standard library `net/http`), one binary
- **Database:** SQLite through `modernc.org/sqlite` (pure Go, no cgo)
- **Frontend:** React + TypeScript + Vite, built into the Go binary
- **Wall:** Chromium in kiosk mode on the Pi, designed for 2560×1440 touch

## Getting started

You need Go, Node.js and `make`.

```bash
make dev      # Go API on :8080 + Vite on :5173. Open http://localhost:5173
make dev-fake # the same, against a pretend Google (no account needed)
make check    # gofmt, go vet, Go tests, TypeScript check
make build    # bin/hearth for this machine, React app included
```

Run `make` with no target to see the full list.

The development database lives in `data/hearth.db`. Delete the file to start fresh.

## Layout

```
cmd/hearth/main.go         starts everything; the list of features lives here
cmd/fakegoogle/            a pretend Google for trying the Google features
internal/db/               opens SQLite, runs migrations
internal/module/           what a feature must provide (the Module interface)
internal/server/           health check, /api/version, the parents' lock on changes, serving the React app
internal/auth/             parents' PINs and unlock sessions
internal/httpx/            JSON helpers shared by every handler
internal/disk/             refuses uploads when the disk is nearly full
internal/apitest/          helpers for tests that drive the API
internal/settings/         small JSON settings, keyed "<feature>.<name>"
internal/google/           the Google account connection (OAuth), used by the calendar
internal/<feature>/        one folder per feature: people, calendar, chores,
                           grocery, meals (the week's menu plan), weather,
                           photos, points (house points),
                           countdown (days to a vacation or birthday),
                           quote (a scripture or saying, one a day),
                           drawing (pictures made on the wall);
                           wall keeps which pages the wall's menu hides;
                           update installs new releases from GitHub
web/src/wall/              the wall's frame (2560×1440 stage, left menu, clock and weather) and its home page (card grid)
web/src/settings/          the Settings page and its shared form styles
web/src/features/<name>/   a feature's widget, settings section and data hooks
web/src/theme/             themes and wallpapers as data, applied as CSS variables
web/src/lib/               shared React helpers (API calls, timers, auto-reload)
deploy/                    systemd services, Raspberry Pi setup, Google setup
```

## Adding a feature

Use `grocery` as the template:

1. **Go:** create `internal/<name>/` with a type implementing `module.Module`:
   - `Name()` returns the feature's id,
   - `Migrations()` returns its embedded `migrations/*.sql` files,
   - `Routes()` registers its `/api/<name>/...` handlers.
2. **Register it:** add one line to the module list in `cmd/hearth/main.go`.
3. **React:** create `web/src/features/<name>/` with:
   - a `use<Name>.ts` hook for the data and API calls,
   - a `<Name>Widget.tsx` component for the wall, taking its data as props,
   - a `<Name>Settings.tsx` section, added to `SECTIONS` in `web/src/settings/SettingsPage.tsx`.
4. **Show it:** place the widget on the home page, `web/src/wall/Home.tsx`. For a
   full-screen page too, add `<Name>Page.tsx` to the feature folder, a route in
   `web/src/App.tsx`, and a menu entry in `PAGES` in `web/src/wall/Wall.tsx`.
5. **Who may change it:** every change (POST, PUT, PATCH, DELETE) needs a
   parent's PIN once one is set. If kids should be able to do something from
   the wall, add its route to `openToEveryone` in `internal/server/server.go`.
6. **Background work** (syncing with something, say): give the module a
   `Run(ctx)` method (`module.Runner`); `main.go` starts it and stops it before the
   database closes.
7. **Test it:** add a Go test that drives the API with `httptest`, as in `internal/grocery/grocery_test.go`.

Tables are prefixed with the feature id (`grocery_items`). Migration files are
numbered (`001_items.sql`, `002_...`) and are never edited once shipped. To
change the schema, add a new file.

## Google

The calendar reads Google Calendar (read-only). Each family registers their own free Google client; see
[deploy/GOOGLE-SETUP.md](deploy/GOOGLE-SETUP.md).

## Deploying to the Pi

See [deploy/PI-SETUP.md](deploy/PI-SETUP.md). In short: `make install-pi` and
`make deploy` once, then `make release V=x.y.z` for every update: it publishes a
GitHub Release, which the Pi installs by itself overnight, or straight away from
Settings → Updates. The wall notices the new version and reloads by itself.
`make deploy` still copies a build straight over SSH, for trying something out.
