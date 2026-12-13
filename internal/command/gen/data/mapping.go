package data

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// tableNameData is the identifier set of one generated table: the SQL table
// name and the derived Go identifiers.
type tableNameData struct {
	Table    string // SQL table name, e.g. stores
	Pascal   string // domain struct name, e.g. Store
	Snake    string // file name stem, e.g. stores
	RepoName string // Repo type name, e.g. StoreRepo
}

// newTableNameData derives the identifier set of a table.
func newTableNameData(table string) tableNameData {
	singular := singular(table)
	return tableNameData{
		Table:    table,
		Pascal:   pascalName(singular),
		Snake:    table,
		RepoName: pascalName(singular) + "Repo",
	}
}

// dataFileName is the data-module file of one table: the app's data
// assembly package (internal/data), next to data.go so the Repo
// constructor is a same-package provider and wire wires it without an
// import cycle. sqlcgen itself stays at internal/data/sqlcgen.
func dataFileName(td tableNameData) string {
	return filepath.ToSlash(filepath.Join("internal", "data", td.Snake+".go"))
}

// queriesFileName is the sqlc queries file of one table:
// internal/data/queries/<table>.sql.
func queriesFileName(td tableNameData) string {
	return filepath.ToSlash(filepath.Join("internal", "data", "queries", td.Snake+".sql"))
}

// pascalName upper-camel-cases a hyphen/space separated name.
func pascalName(name string) string {
	var b strings.Builder
	for _, part := range strings.FieldsFunc(name, func(r rune) bool {
		return r == '-' || r == '_' || r == ' '
	}) {
		if part == "" {
			continue
		}
		b.WriteString(strings.ToUpper(part[:1]))
		b.WriteString(part[1:])
	}
	return b.String()
}

// domainType maps one sqlc/PG type to the biz domain type per the REQUIREMENTS
// type table: timestamps become *time.Time, UUID and Numeric become string,
// and nullable scalars stay pointers.
func domainType(sqlcType string) string {
	t := strings.TrimSpace(sqlcType)
	nullable := strings.HasPrefix(t, "*")
	base := strings.TrimPrefix(t, "*")
	switch base {
	case "string", "text", "varchar":
		return t
	case "int32", "integer":
		return t
	case "int64", "bigint":
		return t
	case "bool", "boolean":
		return t
	case "pgtype.Timestamptz", "time.Time":
		if nullable {
			return t
		}
		return "*time.Time"
	case "pgtype.UUID":
		return "string"
	case "pgtype.Numeric":
		return "string"
	default:
		return t
	}
}

// isDBDefaultPk reports whether a primary key type gets its default from the
// database: integer identity and uuid keys are DB defaults (omitted from the
// Create query), text keys are caller supplied.
func isDBDefaultPk(sqlcType string) bool {
	switch strings.TrimSpace(strings.TrimPrefix(sqlcType, "*")) {
	case "int32", "integer", "int64", "bigint", "uuid", "pgtype.UUID":
		return true
	default:
		return false
	}
}

// modelColumn is one column as read from sqlc's generated models.go: its
// sqlc Go type and nullability.
type modelColumn struct {
	Name string
	Type string // sqlc Go type, e.g. pgtype.Timestamptz
	// Enum marks a declared sqlc enum type: sqlc emits PostgreSQL enums as
	// named Go string types (type StoreBusinessStatus string), and the biz
	// domain maps them to string per the REQUIREMENTS type table.
	Enum bool
}

// domainColumnType maps one model column to the biz domain type: a declared
// enum maps to string (or *string when nullable); everything else follows the
// type table.
func domainColumnType(c modelColumn) string {
	if c.Enum {
		if strings.HasPrefix(strings.TrimSpace(c.Type), "*") {
			return "*string"
		}
		return "string"
	}
	return domainType(c.Type)
}

// modelTable is one table as read from sqlc's generated models.go.
type modelTable struct {
	Name    string
	Columns []modelColumn
	PkCol   string
}

// renderQueries renders one table's sqlc queries: Get / keyset List / Create
// (caller-supplied columns only) / Update / Delete. The primary key is
// caller supplied only when it has no DB default.
func renderQueries(td tableNameData, cols []modelColumn, pk string, pkDBDefault bool) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "-- name: Get%s :one\nSELECT * FROM %s WHERE %s = $1;\n\n", td.Pascal, td.Table, pk)

	fmt.Fprintf(&b, "-- name: List%s :many\nSELECT * FROM %s WHERE %s > $1 ORDER BY %s LIMIT $2;\n\n", td.Pascal+"s", td.Table, pk, pk)

	createCols := make([]modelColumn, 0, len(cols))
	for _, c := range cols {
		if c.Name == pk && pkDBDefault {
			continue
		}
		createCols = append(createCols, c)
	}
	fmt.Fprintf(&b, "-- name: Create%s :one\nINSERT INTO %s (%s) VALUES (%s) RETURNING *;\n\n",
		td.Pascal, td.Table, joinColNames(createCols), placeholders(len(createCols)))

	updateSets := make([]string, 0, len(cols))
	n := 1
	for _, c := range cols {
		if c.Name == pk {
			continue
		}
		updateSets = append(updateSets, fmt.Sprintf("%s = $%d", c.Name, n))
		n++
	}
	fmt.Fprintf(&b, "-- name: Update%s :one\nUPDATE %s SET %s WHERE %s = $%d RETURNING *;\n\n",
		td.Pascal, td.Table, strings.Join(updateSets, ", "), pk, n)

	fmt.Fprintf(&b, "-- name: Delete%s :exec\nDELETE FROM %s WHERE %s = $1;\n", td.Pascal, td.Table, pk)
	return b.String(), nil
}

// joinColNames renders "a, b, c" for a column list.
func joinColNames(cols []modelColumn) string {
	names := make([]string, 0, len(cols))
	for _, c := range cols {
		names = append(names, c.Name)
	}
	return strings.Join(names, ", ")
}

// placeholders renders "$1, $2, ... n".
func placeholders(n int) string {
	parts := make([]string, 0, n)
	for i := 1; i <= n; i++ {
		parts = append(parts, fmt.Sprintf("$%d", i))
	}
	return strings.Join(parts, ", ")
}

// sortedModelColumns returns the columns sorted by name so the rendered
// queries are stable regardless of declaration order collisions.
func sortedModelColumns(cols []modelColumn) []modelColumn {
	out := append([]modelColumn(nil), cols...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[i].Name })
	return out
}
