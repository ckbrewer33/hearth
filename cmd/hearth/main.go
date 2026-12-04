// Command hearth runs the family dashboard: the API, the SQLite database and
// the web app, all in one binary.
//
// Settings come from the environment:
//
//	HEARTH_ADDR  address to listen on (default ":8080")
//	HEARTH_DB    database file (default "data/hearth.db")
//	HEARTH_GOOGLE_FAKE  for testing only: the URL of `go run ./cmd/fakegoogle`
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/ckbrewer33/hearth/internal/calendar"
	"github.com/ckbrewer33/hearth/internal/chores"
	"github.com/ckbrewer33/hearth/internal/db"
	"github.com/ckbrewer33/hearth/internal/google"
	"github.com/ckbrewer33/hearth/internal/grocery"
	"github.com/ckbrewer33/hearth/internal/module"
	"github.com/ckbrewer33/hearth/internal/people"
	"github.com/ckbrewer33/hearth/internal/photos"
	"github.com/ckbrewer33/hearth/internal/server"
	"github.com/ckbrewer33/hearth/internal/settings"
	"github.com/ckbrewer33/hearth/internal/weather"
	"github.com/ckbrewer33/hearth/web"
)

// version is stamped at build time by the Makefile (-ldflags "-X main.version=...").
var version = "dev"

func main() {
	if err := run(); err != nil {
		slog.Error("hearth stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	addr := env("HEARTH_ADDR", ":8080")
	dbPath := env("HEARTH_DB", "data/hearth.db")

	conn, err := db.Open(dbPath)
	if err != nil {
		return err
	}
	defer conn.Close()

	// Every feature is one line here. Remove a line and the feature is gone
	// (its tables stay in the database until you drop them).
	settingsStore := settings.New(conn)
	peopleModule := people.New(conn)
	googleAccount := google.New(settingsStore, google.EndpointsFromEnv())
	modules := []module.Module{
		settingsStore,
		peopleModule, // before features that refer to people
		googleAccount,
		calendar.New(conn, settingsStore, googleAccount, peopleModule),
		chores.New(conn, peopleModule),
		grocery.New(conn, settingsStore, googleAccount),
		weather.New(settingsStore),
		// Photos live next to the database: on the Pi that's /var/lib/hearth, the one folder the service may write to.
		photos.New(conn, filepath.Join(filepath.Dir(dbPath), "photos")),
	}

	if err := module.Migrate(conn, modules); err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           server.New(server.Config{Version: buildVersion(), Modules: modules, Web: web.Dist()}),
		ReadHeaderTimeout: 10 * time.Second,
	}

	// Stop cleanly on Ctrl-C or `systemctl stop`: finish in-flight requests
	// and background jobs, then close the database (the deferred conn.Close).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var background sync.WaitGroup
	defer func() { stop(); background.Wait() }() // stop them even if the server failed to start
	for _, m := range modules {
		if r, ok := m.(module.Runner); ok {
			background.Go(func() { r.Run(ctx) })
		}
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdownCtx)
	}()

	slog.Info("hearth listening", "addr", addr, "db", dbPath, "version", version)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// buildVersion is what the wall compares to decide whether to reload.
// Dev builds add the start time, so restarting `go run` refreshes the page too.
func buildVersion() string {
	if version == "dev" {
		return fmt.Sprintf("dev-%d", time.Now().Unix())
	}
	return version
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
