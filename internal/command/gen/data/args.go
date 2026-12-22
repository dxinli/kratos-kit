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
	type fieldArg struct{ field, expr string }
	fields := make([]fieldArg, 0, len(p.cols))
	for _, c := range p.cols {
		if c.Name == p.pk && p.pkDBDefault {
			continue
		}
		field := naming.GoFieldName(c.Name)
		fields = append(fields, fieldArg{field: field, expr: argExpr(c, "m."+field)})
	}
	if len(fields) <= 1 {
		if len(fields) == 0 {
			return "", ""
		}
		return "", fields[0].expr
	}
	var b strings.Builder
	for _, f := range fields {
		fmt.Fprintf(&b, "\t\t%s: %s,\n", f.field, f.expr)
	}
	params := b.String()
	return params, "sqlcgen.Create" + p.td.Pascal + "Params{\n" + params + "\t}"
}

// renderUpdate renders the Update call argument the same way Create does.
func renderUpdate(p tablePlan) (args string, call string) {
	type fieldArg struct{ field, expr string }
	fields := make([]fieldArg, 0, len(p.cols))
	for _, c := range p.cols {
		if c.Name == p.pk {
			continue
		}
		field := naming.GoFieldName(c.Name)
		fields = append(fields, fieldArg{field: field, expr: argExpr(c, "m."+field)})
	}
	if len(fields) <= 1 {
		if len(fields) == 0 {
			return "", ""
		}
		return "", fields[0].expr
	}
	var b strings.Builder
	for _, f := range fields {
		fmt.Fprintf(&b, "\t\t%s: %s,\n", f.field, f.expr)
	}
	params := b.String()
	return params, "sqlcgen.Update" + p.td.Pascal + "Params{\n" + params + "\t}"
}

// renderBizFields renders the toBiz struct literal: domain types per the
// REQUIREMENTS type table.
func renderBizFields(p tablePlan) string {
	var b strings.Builder
	for _, c := range p.cols {
		fmt.Fprintf(&b, "\t\t%s: %s,\n", naming.GoFieldName(c.Name), conversionExpr(c, "row."+naming.GoFieldName(c.Name)))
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
	var text, timestamptz, uuid, numeric bool
	for _, c := range p.cols {
		switch c.Type {
		case "pgtype.Text":
			if text {
				continue
			}
			text = true
			b.WriteString(`// toText maps a nullable biz string onto sqlc's nullable text.
func toText(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}
`)
		case "pgtype.Timestamptz":
			if timestamptz {
				continue
			}
			timestamptz = true
			b.WriteString(`// toTimestamptz maps the biz nullable time onto sqlc's timestamptz.
func toTimestamptz(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}
`)
		case "pgtype.UUID":
			if uuid {
				continue
			}
			uuid = true
			b.WriteString(`// toUUID parses a biz string endpoint onto sqlc's uuid.
func toUUID(s string) pgtype.UUID {
	var u pgtype.UUID
	_ = u.Scan(s)
	return u
}
`)
		case "pgtype.Numeric":
			if numeric {
				continue
			}
			numeric = true
			b.WriteString(`// toNumeric parses a biz string onto sqlc's numeric.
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
