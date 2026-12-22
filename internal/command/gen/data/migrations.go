package data

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// column is one table column as parsed from a migration: its name, raw SQL
// type, nullability and primary-key marker.
type column struct {
	Name    string
	Type    string
	NotNull bool
	Primary bool
}

// table is one parsed CREATE TABLE: its name, columns in declaration order
// and the name of its (single) primary-key column.
type table struct {
	Name    string
	Columns []column
	Primary string
}

// parseMigrationsTables reads migrations/*.sql and extracts every CREATE
// TABLE with its columns and primary-key markers. Migrations are single-file
// goose files (Up and Down sections in one file): only the Up section
// contributes, and legacy *.up.sql files without goose markers are read whole.
// *.down.sql rollback files are skipped. The parser is hand-rolled
// (statement boundaries by semicolon, balanced-paren capture for the column
// block, top-level-comma split for entries): kit never connects to PG and
// never pulls pg_query_go. Inline PRIMARY KEY constraints and table-level
// PRIMARY KEY (a, b) constraints both mark the column.
func parseMigrationsTables(dir string) ([]table, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations %s: %w; migrations and sqlc.yaml are created by `kratos-kit app component add <app> sqlc`", dir, err)
	}
	var sql strings.Builder
	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".sql") || strings.HasSuffix(file.Name(), ".down.sql") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, file.Name()))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file.Name(), err)
		}
		sql.WriteString(stripLineComments(gooseUpSection(string(data))))
		sql.WriteString("\n")
	}

	var tables []table
	for _, stmt := range createTableStatements(sql.String()) {
		t, ok, err := parseCreateTable(stmt)
		if err != nil {
			return nil, err
		}
		if ok {
			tables = append(tables, t)
		}
	}
	sort.SliceStable(tables, func(i, j int) bool { return tables[i].Name < tables[j].Name })
	return tables, nil
}

// gooseUpSection returns the statements a migration runs on up: the lines
// between `-- +goose Up` and `-- +goose Down`. A file without a goose Up
// marker (a legacy *.up.sql file) is returned whole; everything before the
// marker (goose directives and prose) contributes nothing.
func gooseUpSection(src string) string {
	upStart := -1
	for pos := 0; pos < len(src); {
		lineEnd := strings.IndexByte(src[pos:], '\n')
		if lineEnd < 0 {
			lineEnd = len(src)
		} else {
			lineEnd += pos
		}
		switch strings.TrimSpace(src[pos:lineEnd]) {
		case "-- +goose Up":
			if lineEnd < len(src) {
				upStart = lineEnd + 1
			} else {
				upStart = len(src)
			}
		case "-- +goose Down":
			if upStart >= 0 {
				if pos <= upStart {
					return ""
				}
				return src[upStart : pos-1]
			}
		}
		if lineEnd >= len(src) {
			break
		}
		pos = lineEnd + 1
	}
	if upStart >= 0 {
		return src[upStart:]
	}
	return src
}

// stripLineComments removes `--` line comments so constraint scanning sees
// only SQL.
func stripLineComments(sql string) string {
	var out strings.Builder
	out.Grow(len(sql) + 1)
	for line := range strings.SplitSeq(sql, "\n") {
		if i := strings.Index(line, "--"); i >= 0 {
			line = line[:i]
		}
		out.WriteString(line)
		out.WriteByte('\n')
	}
	return out.String()
}

// createTableStatements yields every CREATE TABLE statement of a migration
// file: the statement runs from its keyword to the semicolon at paren depth
// zero, so column lists with nested parens never end it early.
func createTableStatements(sql string) []string {
	var out []string
	for {
		idx := indexCreateTable(sql)
		if idx < 0 {
			return out
		}
		rest := sql[idx:]
		depth := 0
		end := len(rest)
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case '(':
				depth++
			case ')':
				depth--
			case ';':
				if depth == 0 {
					end = i
				}
			}
			if end < len(rest) {
				break
			}
		}
		out = append(out, strings.TrimSpace(rest[:end]))
		sql = rest[end:]
	}
}

// createTableKeyword is searched case-insensitively without upper-casing the
// remaining SQL buffer on every statement.
const createTableKeyword = "CREATE TABLE"

func indexCreateTable(sql string) int {
	for i := range len(sql) - len(createTableKeyword) + 1 {
		matched := true
		for j := range len(createTableKeyword) {
			c := sql[i+j]
			if c >= 'a' && c <= 'z' {
				c -= 'a' - 'A'
			}
			if c != createTableKeyword[j] {
				matched = false
				break
			}
		}
		if matched {
			return i
		}
	}
	return -1
}

// parseCreateTable parses one CREATE TABLE statement; ok is false for other
// statement kinds. The column block is the balanced-paren group after the
// table name; each entry is one column unless it is a table-level
// constraint.
func parseCreateTable(body string) (table, bool, error) {
	head := body[:strings.Index(body, "(")]
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(head)))
	if len(fields) < 2 {
		return table{}, false, nil
	}
	name := ""
	for i, f := range fields {
		if f == "table" || f == "unlogged" {
			if i+1 < len(fields) {
				name = fields[i+1]
			}
		}
	}
	if name == "" {
		return table{}, false, fmt.Errorf("CREATE TABLE has no table name: %s", head)
	}

	depth := 0
	block := -1
	for i := 0; i < len(body); i++ {
		switch body[i] {
		case '(':
			if depth == 0 && block < 0 {
				block = i
			}
			depth++
		case ')':
			depth--
			if depth == 0 {
				t := table{Name: name}
				for _, entry := range splitTopLevel(body[block+1 : i]) {
					col, isConstraint, err := parseColumnEntry(entry)
					if err != nil {
						return table{}, false, err
					}
					if isConstraint {
						applyTableConstraint(&t, entry)
						continue
					}
					t.Columns = append(t.Columns, col)
				}
				for _, c := range t.Columns {
					if c.Primary {
						t.Primary = c.Name
					}
				}
				return t, true, nil
			}
		}
	}
	return table{}, false, nil
}

// splitTopLevel splits a column block into its entries at top-level commas:
// parenthesized constraint lists such as PRIMARY KEY (a, b) stay one entry.
func splitTopLevel(block string) []string {
	var entries []string
	depth := 0
	start := 0
	for i := 0; i < len(block); i++ {
		switch block[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				entries = append(entries, block[start:i])
				start = i + 1
			}
		}
	}
	return append(entries, block[start:])
}

// constraintKeywords are the table-level constraint entry keywords.
var constraintKeywords = []string{"primary", "foreign", "unique", "check", "constraint", "exclude"}

// parseColumnEntry parses one column or table-level constraint entry of the
// column block. A constraint entry starts with a keyword; a column entry's
// second field is its SQL type.
func parseColumnEntry(entry string) (column, bool, error) {
	trimmed := strings.TrimSpace(entry)
	if trimmed == "" {
		return column{}, false, nil
	}
	fields := strings.Fields(trimmed)
	for _, kw := range constraintKeywords {
		if strings.EqualFold(fields[0], kw) {
			return column{}, true, nil
		}
	}
	if len(fields) < 2 {
		return column{}, true, nil
	}
	c := column{Name: fields[0], Type: fields[1]}
	rest := strings.ToUpper(strings.Join(fields[2:], " "))
	c.NotNull = strings.Contains(rest, "NOT NULL")
	c.Primary = strings.Contains(rest, "PRIMARY KEY")
	return c, false, nil
}

// applyTableConstraint marks the columns of a table-level PRIMARY KEY (a, b)
// constraint entry.
func applyTableConstraint(t *table, entry string) {
	trimmed := strings.TrimSpace(entry)
	if !strings.HasPrefix(strings.ToUpper(trimmed), "PRIMARY KEY") {
		return
	}
	open := strings.Index(trimmed, "(")
	close := strings.LastIndex(trimmed, ")")
	if open < 0 || close < open {
		return
	}
	for part := range strings.SplitSeq(trimmed[open+1:close], ",") {
		col := strings.Trim(strings.TrimSpace(part), `"`)
		if col == "" {
			continue
		}
		for i := range t.Columns {
			if strings.EqualFold(t.Columns[i].Name, col) {
				t.Columns[i].Primary = true
			}
		}
	}
}

// checkPrimaryKeyConvention enforces the primary-key convention on a parsed
// schema: exactly one primary key per table, named `id` or
// `<singular_table_name>_id`. A table outside the convention is reported
// with its name so a user writes the Repo by hand.
func checkPrimaryKeyConvention(tables []table) error {
	for _, t := range tables {
		var pks []string
		for _, c := range t.Columns {
			if c.Primary {
				pks = append(pks, c.Name)
			}
		}
		switch len(pks) {
		case 0:
			return fmt.Errorf("table %q has no primary key; Repo must be hand-written (convention: id or %s_id)", t.Name, singular(t.Name))
		case 1:
			if !pkNameConventional(pks[0], t.Name) {
				return fmt.Errorf("table %q has primary key %q, want id or %s_id; Repo must be hand-written", t.Name, pks[0], singular(t.Name))
			}
		default:
			return fmt.Errorf("table %q has a composite primary key (%s); Repo must be hand-written (convention: a single id or %s_id)", t.Name, strings.Join(pks, ", "), singular(t.Name))
		}
	}
	return nil
}

// pkNameConventional reports whether pk matches the convention for table.
func pkNameConventional(pk, table string) bool {
	return pk == "id" || pk == singular(table)+"_id"
}

// selectTables filters the parsed schema to the requested tables, reporting
// an unknown table with its name before any file is written.
func selectTables(tables []table, wanted []string) error {
	known := make(map[string]bool, len(tables))
	for _, t := range tables {
		known[t.Name] = true
	}
	for _, name := range wanted {
		if !known[name] {
			return fmt.Errorf("table %q is not defined in migrations; available tables: %s", name, strings.Join(tableNames(tables), ", "))
		}
	}
	return nil
}

// tableNames returns the sorted table names of a schema.
func tableNames(tables []table) []string {
	names := make([]string, 0, len(tables))
	for _, t := range tables {
		names = append(names, t.Name)
	}
	sort.Strings(names)
	return names
}

// singular returns the naive singular form of a table name: stores ->
// store. The convention uses it only for messages and the <singular>_id
// form; real singularization is the migration author's job.
func singular(table string) string {
	if strings.HasSuffix(table, "s") {
		return table[:len(table)-1]
	}
	return table
}
