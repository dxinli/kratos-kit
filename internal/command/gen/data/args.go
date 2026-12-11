package data

import (
	"fmt"
	"github.com/dxinli/kratos-kit/internal/naming"
	"strings"
)

// migrationColumns renders a parsed migration table as model columns: the
// snake columns with sqlc Go types (bigint -> int64, text -> string), so a
// first run plans without sqlc output and matches the models sqlc emits.
func migrationColumns(t table) ([]modelColumn, string) {
	var cols []modelColumn
	var pkType string
	for _, c := range t.Columns {
		sqlc := sqlcGoType(c.Type)
		cols = append(cols, modelColumn{Name: c.Name, Type: sqlc})
		if c.Name == t.Primary {
			pkType = sqlc
		}
	}
	if pkType == "" && len(t.Columns) > 0 {
		pkType = sqlcGoType(t.Columns[0].Type)
	}
	return cols, pkType
}

// sqlcGoType maps raw migration SQL types to the sqlc Go types sqlc emits for
// them: bigint -> int64, text -> string, timestamptz -> pgtype.Timestamptz.
func sqlcGoType(sqlType string) string {
	switch strings.ToLower(strings.TrimSpace(sqlType)) {
	case "int", "int2", "int4", "integer", "smallint", "mediumint":
		return "int32"
	case "int8", "bigint", "bigserial", "serial8":
		return "int64"
	case "float4", "real":
		return "float32"
	case "float8", "double precision":
		return "float64"
	case "numeric", "decimal":
		return "pgtype.Numeric"
	case "text", "varchar", "character varying", "char", "character", "bpchar":
		return "string"
	case "bool", "boolean":
		return "bool"
	case "uuid":
		return "pgtype.UUID"
	case "timestamptz", "timestamp with time zone":
		return "pgtype.Timestamptz"
	case "timestamp", "timestamp without time zone":
		return "pgtype.Timestamp"
	case "date":
		return "pgtype.Date"
	default:
		return "string"
	}
}

// modelTypeFor finds the sqlc type of one column in a model table.
func modelTypeFor(m modelTable, column string) string {
	for _, c := range m.Columns {
		if c.Name == column {
			return c.Type
		}
	}
	return ""
}

// renderCreate renders the Create call argument: a Params struct literal for
// multi-column inserts, a bare expression when sqlc inlines a single-param
// query as scalars (sqlc emits one struct only for two or more params).
func renderCreate(p tablePlan) (args string, call string) {
	var b strings.Builder
	exprs := make([]string, 0, len(p.cols))
	for _, c := range p.cols {
		if c.Name == p.pk && p.pkDBDefault {
			continue
		}
		expr := argExpr(domainType(c.Type), c.Type, "m."+naming.GoFieldName(c.Name))
		exprs = append(exprs, expr)
		b.WriteString("\t\t" + naming.GoFieldName(c.Name) + ": " + expr + ",\n")
	}
	if len(exprs) <= 1 {
		return "", strings.Join(exprs, ", ")
	}
	return b.String(), "sqlcgen.Create" + p.td.Pascal + "Params{\n" + b.String() + "\t}"
}

// renderUpdate renders the Update call argument the same way Create does.
func renderUpdate(p tablePlan) (args string, call string) {
	var b strings.Builder
	exprs := make([]string, 0, len(p.cols))
	for _, c := range p.cols {
		if c.Name == p.pk {
			continue
		}
		expr := argExpr(domainType(c.Type), c.Type, "m."+naming.GoFieldName(c.Name))
		exprs = append(exprs, expr)
		b.WriteString("\t\t" + naming.GoFieldName(c.Name) + ": " + expr + ",\n")
	}
	if len(exprs) <= 1 {
		return "", strings.Join(exprs, ", ")
	}
	return b.String(), "sqlcgen.Update" + p.td.Pascal + "Params{\n" + b.String() + "\t}"
}

// renderBizFields renders the toBiz struct literal: domain types per the
// REQUIREMENTS type table.
func renderBizFields(p tablePlan) string {
	var b strings.Builder
	for _, c := range p.cols {
		b.WriteString("\t\t" + naming.GoFieldName(c.Name) + ": " + conversionExpr(c.Type, "row."+naming.GoFieldName(c.Name)) + ",\n")
	}
	return b.String()
}

// renderTokenHelpers renders the keyset cursor helpers for the primary key
// type: int64 keys round-trip through strconv, string keys pass through.
func renderTokenHelpers(p tablePlan) string {
	switch strings.TrimSpace(strings.TrimPrefix(p.pkType, "*")) {
	case "int64":
		return fmt.Sprintf(`// decode%sToken parses the keyset cursor of %s.
func decode%sToken(token string) (int64, error) {
	if token == "" {
		return 0, nil
	}
	return strconv.ParseInt(token, 10, 64)
}

// encode%sToken renders the last row's primary key as the next cursor.
func encode%sToken(row sqlcgen.%s) string {
	return strconv.FormatInt(row.%s, 10)
}
`, p.td.Pascal, p.td.Pascal, p.td.Pascal, p.td.Pascal, p.td.Pascal, p.td.Pascal, naming.GoFieldName(p.pk))
	default:
		return fmt.Sprintf(`// decode%sToken passes the keyset cursor of %s through.
func decode%sToken(token string) (string, error) {
	return token, nil
}

// encode%sToken renders the last row's primary key as the next cursor.
func encode%sToken(row sqlcgen.%s) string {
	return row.%s
}
`, p.td.Pascal, p.td.Pascal, p.td.Pascal, p.td.Pascal, p.td.Pascal, p.td.Pascal, naming.GoFieldName(p.pk))
	}
}

// renderSqlcHelpers renders the biz -> sqlc conversion helpers the params
// literals need: nullable text, time, uuid, numeric.
func renderSqlcHelpers(p tablePlan) string {
	var b strings.Builder
	seen := map[string]bool{}
	add := func(name, body string) {
		if seen[name] {
			return
		}
		seen[name] = true
		b.WriteString(body)
	}
	for _, c := range p.cols {
		switch {
		case c.Type == "pgtype.Text":
			add("toText", `// toText maps a nullable biz string onto sqlc's nullable text.
func toText(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}
`)
		case c.Type == "pgtype.Timestamptz":
			add("toTimestamptz", `// toTimestamptz maps the biz nullable time onto sqlc's timestamptz.
func toTimestamptz(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}
`)
		case c.Type == "pgtype.UUID":
			add("toUUID", `// toUUID parses a biz string endpoint onto sqlc's uuid.
func toUUID(s string) pgtype.UUID {
	var u pgtype.UUID
	_ = u.Scan(s)
	return u
}
`)
		case c.Type == "pgtype.Numeric":
			add("toNumeric", `// toNumeric parses a biz string onto sqlc's numeric.
func toNumeric(s string) pgtype.Numeric {
	var n pgtype.Numeric
	_ = n.Scan(s)
	return n
}
`)
		}
	}
	return b.String()
}
