// Package module defines what a Hearth feature is.
//
// A feature (grocery list, calendar, chores...) is one Go package that implements
// Module, plus a folder in web/src/features/ for its React card. Registering it
// is one line in cmd/hearth/main.go.
package module

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"net/http"

	"github.com/ckbrewer33/hearth/internal/db"
)

type Module interface {
	// Name is the feature's short id, e.g. "grocery". It prefixes the feature's
	// migration names and, by convention, its tables and API paths (/api/grocery/...).
	Name() string

	// Migrations holds the feature's *.sql files, applied once each in filename order.
	Migrations() fs.FS

	// Routes registers the feature's HTTP handlers, e.g. "GET /api/grocery/items".
	Routes(mux *http.ServeMux)
}

// Runner is a feature with work to do in the background, like syncing with
// Google every few minutes. Run is started once, after migrations, and must
// return soon after ctx is cancelled (when Hearth shuts down).
type Runner interface {
	Run(ctx context.Context)
}

// NoTables is the Migrations() of a feature that keeps no tables of its own.
var NoTables fs.FS = noTables{}

type noTables struct{}

func (noTables) Open(string) (fs.File, error) { return nil, fs.ErrNotExist }

// Migrate applies every module's pending migrations, module by module, in list order.
func Migrate(conn *sql.DB, modules []Module) error {
	var all []db.Migration
	for _, m := range modules {
		migrations, err := db.FromFS(m.Name(), m.Migrations())
		if err != nil {
			return fmt.Errorf("read %s migrations: %w", m.Name(), err)
		}
		all = append(all, migrations...)
	}
	return db.Migrate(conn, all)
}
