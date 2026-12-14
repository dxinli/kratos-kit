package data

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestSqlcAcceptsGeneratedQueries runs the real sqlc binary against the kit
// sqlc.yaml shape and the generated queries of the fixture tables, proving
// the rendered SQL is valid and the models it emits match the shapes the data
// implementation is rendered from. Skips when sqlc is unavailable.
func TestSqlcAcceptsGeneratedQueries(t *testing.T) {
	sqlc, err := exec.LookPath("sqlc")
	if err != nil {
		sqlc = "/home/sakura/.local/share/mise/installs/sqlc/v1.31.1/sqlc"
		if _, serr := os.Stat(sqlc); serr != nil {
			t.Skipf("sqlc is unavailable: %v", serr)
		}
	}

	root := t.TempDir()
	genWriteFile(t, root, "sqlc.yaml", `version: "2"
sql:
  - schema: app/service/fulfillment/migrations
    queries: app/service/fulfillment/internal/data/queries
    engine: postgresql
    gen:
      go:
        package: sqlcgen
        out: app/service/fulfillment/internal/data/sqlcgen
        sql_package: pgx/v5
        emit_pointers_for_null_types: true
`)
	genWriteFile(t, root, filepath.Join("app", "service", "fulfillment", "migrations", "00002_stores.sql"), `-- +goose Up
CREATE TABLE stores (
	id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	name text NOT NULL,
	email text,
	created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE stores;
`)
	genWriteFile(t, root, filepath.Join("app", "service", "fulfillment", "migrations", "00003_orders.sql"), `-- +goose Up
CREATE TABLE orders (
	order_id text PRIMARY KEY,
	qty integer NOT NULL,
	amount numeric
);

-- +goose Down
DROP TABLE orders;
`)
	for _, td := range []tableNameData{newTableNameData("stores"), newTableNameData("orders")} {
		cols := []modelColumn{}
		switch td.Table {
		case "stores":
			cols = []modelColumn{{Name: "id", Type: "int64"}, {Name: "name", Type: "string"}, {Name: "email", Type: "*string"}, {Name: "created_at", Type: "pgtype.Timestamptz"}}
		case "orders":
			cols = []modelColumn{{Name: "order_id", Type: "string"}, {Name: "qty", Type: "int32"}, {Name: "amount", Type: "*pgtype.Numeric"}}
		}
		pk := "id"
		if td.Table == "orders" {
			pk = "order_id"
		}
		content, err := renderQueries(td, cols, pk, pk == "id")
		if err != nil {
			t.Fatalf("render %s: %v", td.Table, err)
		}
		genWriteFile(t, root, filepath.Join("app", "service", "fulfillment", "internal", "data", "queries", td.Snake+".sql"), content)
	}

	cmd := exec.Command(sqlc, "generate")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("sqlc generate failed:\n%s", out)
	}

	for _, base := range []string{"stores", "orders"} {
		queriesSQL := genReadFile(t, filepath.Join(root, "app", "service", "fulfillment", "internal", "data", "sqlcgen", base+".sql.go"))
		for _, want := range []string{"func (q *Queries) Get" + newTableNameData(base).Pascal, "List" + newTableNameData(base).Pascal + "s"} {
			if !strings.Contains(queriesSQL, want) {
				t.Errorf("sqlc %s.sql.go lacks %q:\n%s", base, want, queriesSQL)
			}
		}
	}
	models := genReadFile(t, filepath.Join(root, "app", "service", "fulfillment", "internal", "data", "sqlcgen", "models.go"))
	t.Logf("MODELS:\n%s", models)
	for _, want := range []string{
		"type Store struct {",
		"ID        int64",
		"Name      string",
		"Email     *string",
		"CreatedAt pgtype.Timestamptz",
		"type Order struct {",
		"OrderID string",
		"Qty     int32",
	} {
		if !strings.Contains(models, want) {
			t.Errorf("sqlc models lack %q:\n%s", want, models)
		}
	}
}
