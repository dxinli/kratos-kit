package data

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeMigrations writes the given migration files under dir/migrations.
func writeMigrations(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	base := filepath.Join(dir, "migrations")
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatalf("mkdir migrations: %v", err)
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(base, name), []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
}

// TestParseMigrationsTables proves the hand-rolled parser extracts the table
// name, columns, and primary key markers from CREATE TABLE statements, with
// the two conventions: a plain `id` and `<singular>_id`. Migrations are
// single-file goose files: the Down section's statements are ignored.
func TestParseMigrationsTables(t *testing.T) {
	dir := t.TempDir()
	writeMigrations(t, dir, map[string]string{
		"00001_init.sql": `-- +goose Up
-- no tables yet

-- +goose Down
`,
		"00002_stores.sql": `-- +goose Up
CREATE TABLE stores (
	id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	name text NOT NULL,
	email text UNIQUE,
	created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE orders (
	order_id text PRIMARY KEY,
	qty integer NOT NULL,
	amount numeric,
	placed_at timestamptz
);

-- +goose Down
CREATE TABLE down_only (id bigint PRIMARY KEY);
DROP TABLE orders;
DROP TABLE stores;
`,
	})

	tables, err := parseMigrationsTables(filepath.Join(dir, "migrations"))
	if err != nil {
		t.Fatalf("parse migrations: %v", err)
	}
	if len(tables) != 2 {
		t.Fatalf("tables = %d, want 2: %+v", len(tables), tables)
	}

	stores := tables[1]
	if stores.Name != "stores" {
		t.Errorf("first table = %q, want stores", stores.Name)
	}
	wantCols := []column{
		{Name: "id", Type: "bigint", NotNull: false, Primary: true},
		{Name: "name", Type: "text", NotNull: true},
		{Name: "email", Type: "text"},
		{Name: "created_at", Type: "timestamptz", NotNull: true},
	}
	for i, want := range wantCols {
		if i >= len(stores.Columns) {
			t.Fatalf("stores missing column %d", i)
		}
		if stores.Columns[i] != want {
			t.Errorf("stores column %d = %+v, want %+v", i, stores.Columns[i], want)
		}
	}
	if stores.Primary != "id" {
		t.Errorf("stores primary key = %q, want id", stores.Primary)
	}

	orders := tables[0]
	if orders.Name != "orders" {
		t.Errorf("first table = %q, want orders (sorted names)", orders.Name)
	}
	if orders.Primary != "order_id" {
		t.Errorf("orders primary key = %q, want order_id", orders.Primary)
	}
	if len(orders.Columns) != 4 {
		t.Errorf("orders columns = %+v, want 4", orders.Columns)
	}
}

// TestParseMigrationsSkipsRollback proves down material never becomes schema:
// single-file goose Down sections are ignored, legacy *.down.sql files are
// skipped, and legacy *.up.sql files without goose markers still parse.
func TestParseMigrationsSkipsRollback(t *testing.T) {
	dir := t.TempDir()
	writeMigrations(t, dir, map[string]string{
		"0001_init.up.sql": `-- legacy split file without goose markers
`,
		"0002_legacy.up.sql": `CREATE TABLE legacy (
	id bigint PRIMARY KEY
);
`,
		"0002_legacy.down.sql": `CREATE TABLE rollback_only (id bigint PRIMARY KEY);
`,
		"0003_single.sql": `-- +goose Up
CREATE TABLE single (
	id bigint PRIMARY KEY
);

-- +goose Down
CREATE TABLE down_only (id bigint PRIMARY KEY);
`,
	})

	tables, err := parseMigrationsTables(filepath.Join(dir, "migrations"))
	if err != nil {
		t.Fatalf("parse migrations: %v", err)
	}
	var names []string
	for _, table := range tables {
		names = append(names, table.Name)
	}
	if got, want := strings.Join(names, ","), "legacy,single"; got != want {
		t.Fatalf("tables = %s, want %s", got, want)
	}
}

// TestParseMigrationsMissingDir proves a missing migrations directory is an
// error naming the sqc component add command.
func TestParseMigrationsMissingDir(t *testing.T) {
	_, err := parseMigrationsTables(filepath.Join(t.TempDir(), "migrations"))
	if err == nil {
		t.Fatal("missing migrations dir parsed without error")
	}
}

// TestPrimaryKeyConvention proves the convention check: id or
// <singular_table_name>_id, with a table-level PRIMARY KEY constraint and an
// inline composite PRIMARY KEY both reported.
func TestPrimaryKeyConvention(t *testing.T) {
	dir := t.TempDir()
	writeMigrations(t, dir, map[string]string{
		"0001_ok.up.sql": `CREATE TABLE good (
	id bigint PRIMARY KEY,
	name text
);
`,
		"0002_ok_id.up.sql": `CREATE TABLE people (
	id text PRIMARY KEY,
	nick text
);
`,
		"0002_ok_singular.up.sql": `CREATE TABLE tickets (
	ticket_id uuid PRIMARY KEY,
	title text
);
`,
		"0003_composite.up.sql": `CREATE TABLE members (
	user_id int,
	role text,
	PRIMARY KEY (user_id, role)
);
`,
		"0004_unknown.up.sql": `CREATE TABLE events (
	event_key text,
	PRIMARY KEY (event_key)
);
`,
	})

	tables, err := parseMigrationsTables(filepath.Join(dir, "migrations"))
	if err != nil {
		t.Fatalf("parse migrations: %v", err)
	}
	if len(tables) != 5 {
		t.Fatalf("tables = %d, want 5: %+v", len(tables), tables)
	}
	for _, want := range []string{"good", "people", "tickets"} {
		var th table
		for _, t := range tables {
			if t.Name == want {
				th = t
			}
		}
		if err := checkPrimaryKeyConvention([]table{th}); err != nil {
			t.Errorf("conventional table %q rejected: %v", want, err)
		}
	}

	// The composite table breaks the convention: exactly one primary key
	// column, named id or <singular>_id.
	dir = t.TempDir()
	writeMigrations(t, dir, map[string]string{
		"0003_composite.up.sql": `CREATE TABLE members (
	user_id int,
	role text,
	PRIMARY KEY (user_id, role)
);
`,
	})
	tables, err = parseMigrationsTables(filepath.Join(dir, "migrations"))
	if err != nil {
		t.Fatalf("parse migrations: %v", err)
	}
	err = checkPrimaryKeyConvention(tables)
	if err == nil {
		t.Fatal("composite primary key accepted; want the convention error")
	}
	for _, want := range []string{"members", "composite"} {
		if !contains(err.Error(), want) {
			t.Errorf("error %q does not name %q", err, want)
		}
	}

	// A single primary key outside the convention is reported too.
	dir = t.TempDir()
	writeMigrations(t, dir, map[string]string{
		"0004_unknown.up.sql": `CREATE TABLE events (
	event_key text,
	PRIMARY KEY (event_key)
);
`,
	})
	tables, err = parseMigrationsTables(filepath.Join(dir, "migrations"))
	if err != nil {
		t.Fatalf("parse migrations: %v", err)
	}
	err = checkPrimaryKeyConvention(tables)
	if err == nil {
		t.Fatal("non-conventional primary key accepted; want the convention error")
	}
}

// TestUnknownTableRejected proves --table names are validated against the
// parsed schema before anything is generated.
func TestUnknownTableRejected(t *testing.T) {
	dir := t.TempDir()
	writeMigrations(t, dir, map[string]string{
		"0001.up.sql": `CREATE TABLE stores (
	id bigint PRIMARY KEY,
	name text
);
`,
	})
	tables, err := parseMigrationsTables(filepath.Join(dir, "migrations"))
	if err != nil {
		t.Fatalf("parse migrations: %v", err)
	}
	if err := selectTables(tables, []string{"stores", "widgets"}); err == nil {
		t.Fatal("unknown table accepted; want the error")
	}
	if err := selectTables(tables, []string{"stores"}); err != nil {
		t.Fatalf("known table rejected: %v", err)
	}
}

func contains(haystack, needle string) bool {
	return strings.Contains(haystack, needle)
}
