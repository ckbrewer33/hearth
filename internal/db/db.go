// Package db opens Hearth's SQLite database and applies schema migrations.
package db

import (
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver: pure Go, so no cgo and easy cross-compiling
)

// Open opens the SQLite database at path, creating the file and its folder if needed.
func Open(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create database folder: %w", err)
	}

	// Pragmas go in the connection string so they apply to every connection, not just the first.
	//   foreign_keys: enforce REFERENCES constraints (SQLite leaves them off by default)
	//   journal_mode=WAL: readers don't block the writer; safer on power loss
	//   busy_timeout: wait up to 5s for a lock instead of failing immediately
	dsn := "file:" + path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}

	// One connection is plenty for a family dashboard, and it means writes never
	// contend with each other for SQLite's single write lock.
	conn.SetMaxOpenConns(1)

	if err := conn.Ping(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return conn, nil
}

// Migration is one SQL script that is applied exactly once.
// Name identifies it permanently, e.g. "grocery/001_items.sql": never rename one that has shipped.
type Migration struct {
	Name string
	SQL  string
}

// FromFS reads every *.sql file at the top of fsys, in filename order,
// and names each one "<prefix>/<filename>".
func FromFS(prefix string, fsys fs.FS) ([]Migration, error) {
	names, err := fs.Glob(fsys, "*.sql")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)

	migrations := make([]Migration, 0, len(names))
	for _, name := range names {
		body, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		migrations = append(migrations, Migration{Name: prefix + "/" + name, SQL: string(body)})
	}
	return migrations, nil
}

// Migrate applies, in order, every migration not yet recorded in the schema_migrations table.
// Each migration runs in its own transaction together with its record, so a failed
// migration leaves no trace and is tried again on the next start.
func Migrate(conn *sql.DB, migrations []Migration) error {
	if _, err := conn.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		name       TEXT PRIMARY KEY,
		applied_at TEXT NOT NULL
	) STRICT`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	applied := map[string]bool{}
	rows, err := conn.Query(`SELECT name FROM schema_migrations`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return err
		}
		applied[name] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, m := range migrations {
		if applied[m.Name] {
			continue
		}
		if strings.TrimSpace(m.SQL) == "" {
			return fmt.Errorf("migration %s is empty", m.Name)
		}
		if err := apply(conn, m); err != nil {
			return fmt.Errorf("migration %s: %w", m.Name, err)
		}
	}
	return nil
}

func apply(conn *sql.DB, m Migration) error {
	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() // no-op after a successful Commit

	if _, err := tx.Exec(m.SQL); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO schema_migrations (name, applied_at) VALUES (?, ?)`,
		m.Name, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	return tx.Commit()
}
