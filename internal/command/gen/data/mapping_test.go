package data

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestColumnDomainTypeMapping pins the REQUIREMENTS ﾧ3.7 type table: PG
// types map to domain types, timestamps become *time.Time, UUID and Numeric
// become string, and nullable scalars stay pointers.
func TestColumnDomainTypeMapping(t *testing.T) {
	cases := []struct {
		sqlcType string
		domain   string
	}{
		{"string", "string"},
		{"int32", "int32"},
		{"int64", "int64"},
		{"bool", "bool"},
		{"pgtype.Timestamptz", "*time.Time"},
		{"time.Time", "*time.Time"},
		{"pgtype.UUID", "string"},
		{"pgtype.Numeric", "string"},
		{"*string", "*string"},
		{"*int64", "*int64"},
		{"*bool", "*bool"},
		{"*time.Time", "*time.Time"},
	}
	for _, tc := range cases {
		if got := domainType(tc.sqlcType); got != tc.domain {
			t.Errorf("domainType(%q) = %q, want %q", tc.sqlcType, got, tc.domain)
		}
	}
}

// TestTableNameIdentifiers pins the identifier derivation: stores -> Store,
// storeRepo, internal/data/stores.go, internal/data/queries/stores.sql.
func TestTableNameIdentifiers(t *testing.T) {
	td := newTableNameData("stores")
	if td.RepoName != "StoreRepo" {
		t.Errorf("RepoName = %q, want StoreRepo", td.RepoName)
	}
	if td.Snake != "stores" {
		t.Errorf("SnakeName = %q, want stores", td.Snake)
	}
	if got := dataFileName(td); got != filepath.ToSlash(filepath.Join("internal", "data", "stores.go")) {
		t.Errorf("dataFileName = %q", got)
	}
	if got := queriesFileName(td); got != filepath.ToSlash(filepath.Join("internal", "data", "queries", "stores.sql")) {
		t.Errorf("queriesFileName = %q", got)
	}
}

// TestPkIsDBDefault pins the primary-key default rule: integer identity and
// uuid keys are DB defaults (omitted from Create), text keys are caller
// supplied.
func TestPkIsDBDefault(t *testing.T) {
	cases := []struct {
		sqlcType string
		want     bool
	}{
		{"int64", true},
		{"int32", true},
		{"uuid", true},
		{"pgtype.UUID", true},
		{"string", false},
		{"text", false},
	}
	for _, tc := range cases {
		if got := isDBDefaultPk(tc.sqlcType); got != tc.want {
			t.Errorf("isDBDefaultPk(%q) = %v, want %v", tc.sqlcType, got, tc.want)
		}
	}
}

// TestRenderQueries pins the generated sqlc queries of one table: Get,
// keyset List, Create with DB-default pk omitted, Update, Delete.
func TestRenderQueries(t *testing.T) {
	td := newTableNameData("stores")
	cols := []modelColumn{
		{Name: "id", Type: "int64"},
		{Name: "name", Type: "string"},
		{Name: "email", Type: "string"},
		{Name: "created_at", Type: "pgtype.Timestamptz"},
	}
	got, err := renderQueries(td, cols, "id", true)
	if err != nil {
		t.Fatalf("renderQueries: %v", err)
	}
	want := `-- name: GetStore :one
SELECT * FROM stores WHERE id = $1;

-- name: ListStores :many
SELECT * FROM stores WHERE id > $1 ORDER BY id LIMIT $2;

-- name: CreateStore :one
INSERT INTO stores (name, email, created_at) VALUES ($1, $2, $3) RETURNING *;

-- name: UpdateStore :one
UPDATE stores SET name = $1, email = $2, created_at = $3 WHERE id = $4 RETURNING *;

-- name: DeleteStore :exec
DELETE FROM stores WHERE id = $1;
`
	if got != want {
		t.Errorf("queries =\n%s\nwant\n%s", got, want)
	}
}

// TestRenderQueriesTextPk pins Create including a caller-supplied text pk.
func TestRenderQueriesTextPk(t *testing.T) {
	td := newTableNameData("tickets")
	cols := []modelColumn{
		{Name: "ticket_id", Type: "string"},
		{Name: "title", Type: "string"},
	}
	got, err := renderQueries(td, cols, "ticket_id", false)
	if err != nil {
		t.Fatalf("renderQueries: %v", err)
	}
	for _, want := range []string{
		"INSERT INTO tickets (ticket_id, title) VALUES ($1, $2) RETURNING *;",
		"WHERE ticket_id = $1;",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("queries lack %q:\n%s", want, got)
		}
	}
}
