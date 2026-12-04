package db

import (
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestMigrateAppliesEachMigrationOnce(t *testing.T) {
	conn, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	files := fstest.MapFS{
		"001_first.sql":  {Data: []byte(`CREATE TABLE things (id INTEGER PRIMARY KEY, name TEXT NOT NULL);`)},
		"002_second.sql": {Data: []byte(`INSERT INTO things (name) VALUES ('a'); INSERT INTO things (name) VALUES ('b');`)},
		"notes.txt":      {Data: []byte(`not a migration`)},
	}
	migrations, err := FromFS("things", files)
	if err != nil {
		t.Fatal(err)
	}
	if len(migrations) != 2 || migrations[0].Name != "things/001_first.sql" || migrations[1].Name != "things/002_second.sql" {
		t.Fatalf("unexpected migrations: %+v", migrations)
	}

	// Running twice must not apply anything twice (the second run would fail on CREATE TABLE,
	// and would insert duplicate rows).
	for range 2 {
		if err := Migrate(conn, migrations); err != nil {
			t.Fatal(err)
		}
	}

	var count int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM things`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("got %d rows, want 2", count)
	}
}

func TestFailedMigrationLeavesNoTrace(t *testing.T) {
	conn, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	bad := []Migration{{Name: "x/001_bad.sql", SQL: `CREATE TABLE half (id INTEGER); THIS IS NOT SQL;`}}
	if err := Migrate(conn, bad); err == nil {
		t.Fatal("expected an error")
	}

	var tables int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = 'half'`).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	var recorded int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&recorded); err != nil {
		t.Fatal(err)
	}
	if tables != 0 || recorded != 0 {
		t.Fatalf("failed migration left table=%d recorded=%d", tables, recorded)
	}
}

func TestForeignKeysAreEnforced(t *testing.T) {
	conn, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	var on int
	if err := conn.QueryRow(`PRAGMA foreign_keys`).Scan(&on); err != nil {
		t.Fatal(err)
	}
	if on != 1 {
		t.Fatal("foreign_keys pragma is off")
	}
}
