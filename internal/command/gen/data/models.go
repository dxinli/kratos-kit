package data

import (
	"fmt"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"
)

// parseSqlcModels reads sqlc's generated models.go: every `type <Name> struct`
// block yields one modelTable whose columns are the struct fields converted
// back to snake_case (sqlc's default naming: store_id -> StoreID), so the
// generated queries and data implementation reference the DB column names
// the migrations declare.
func parseSqlcModels(path string) ([]modelTable, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read sqlc models %s: %w", path, err)
	}
	src := string(data)
	enums := enumTypes(src)
	var tables []modelTable
	for _, block := range structBlocks(src) {
		t := modelTable{Name: pluralize(strings.ToLower(block.name))}
		for _, field := range block.fields {
			if field.embedded {
				continue
			}
			t.Columns = append(t.Columns, modelColumn{
				Name: snakeName(field.name),
				Type: field.typ,
				Enum: isEnumType(field.typ, enums),
			})
		}
		tables = append(tables, t)
	}
	return tables, nil
}

// enumTypes collects the named string types sqlc emits for PostgreSQL enums:
// `type StoreBusinessStatus string`. Null wrappers (`type NullX struct`) and
// table structs are not enums.
func enumTypes(src string) map[string]bool {
	enums := map[string]bool{}
	for line := range strings.SplitSeq(src, "\n") {
		parts := strings.Fields(strings.TrimSpace(line))
		if len(parts) == 3 && parts[0] == "type" && parts[2] == "string" {
			enums[parts[1]] = true
		}
	}
	return enums
}

// isEnumType reports whether one sqlc column type names a declared enum, with
// or without the null pointer marker (`*StoreBusinessStatus`).
func isEnumType(sqlcType string, enums map[string]bool) bool {
	return enums[strings.TrimPrefix(strings.TrimSpace(sqlcType), "*")]
}

// structBlock is one `type <Name> struct { ... }` region of a Go file.
type structBlock struct {
	name   string
	fields []structField
}

// structField is one field line of a struct body.
type structField struct {
	name     string
	typ      string
	embedded bool
}

// structBlocks extracts every struct declaration with balanced brace
// matching; nested braces inside the body never end it early.
func structBlocks(src string) []structBlock {
	var out []structBlock
	for {
		idx := strings.Index(src, "type ")
		if idx < 0 {
			return out
		}
		lineEnd := strings.Index(src[idx:], "\n")
		if lineEnd < 0 {
			return out
		}
		lineEnd += idx
		line := strings.TrimSpace(src[idx:lineEnd])
		if !strings.HasPrefix(line, "type ") {
			src = src[lineEnd+1:]
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(line, "type "))
		name, _, ok := strings.Cut(rest, " struct {")
		if !ok {
			src = src[lineEnd+1:]
			continue
		}
		// The body starts after the opening brace of this line and ends at
		// its matching close.
		open := strings.Index(src[idx:lineEnd], "{")
		bodyStart := idx + open + 1
		bodyEnd := matchingBrace(src, bodyStart-1)
		if bodyEnd < 0 {
			src = src[lineEnd+1:]
			continue
		}
		out = append(out, structBlock{
			name:   name,
			fields: parseFields(src[bodyStart:bodyEnd]),
		})
		src = src[bodyEnd+1:]
	}
}

// matchingBrace returns the index of the brace matching the opener at
// openIdx, or -1 when it never closes.
func matchingBrace(src string, openIdx int) int {
	depth := 0
	for i := openIdx; i < len(src); i++ {
		switch src[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// parseFields parses struct body lines into fields: `Name Type` lines; a
// single identifier line (time.Time, pgtype.Text) is an embedded type.
func parseFields(body string) []structField {
	var fields []structField
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) == 1 {
			fields = append(fields, structField{name: parts[0], embedded: true})
			continue
		}
		if len(parts) < 2 {
			continue
		}
		fields = append(fields, structField{name: parts[0], typ: parts[len(parts)-1]})
	}
	return fields
}

// snakeName converts a PascalCase Go field name to the snake_case DB column
// name sqlc derives it from: StoreID -> store_id, ID -> id.
func snakeName(field string) string {
	var b strings.Builder
	b.Grow(len(field) + 4)
	for i := 0; i < len(field); {
		r, size := utf8.DecodeRuneInString(field[i:])
		if i > 0 && r >= 'A' && r <= 'Z' {
			prev := field[i-1]
			if prev >= 'a' && prev <= 'z' || prev >= '0' && prev <= '9' {
				b.WriteByte('_')
			}
		}
		switch {
		case r >= 'A' && r <= 'Z':
			b.WriteByte(byte(r - 'A' + 'a'))
		case r < utf8.RuneSelf:
			b.WriteByte(byte(r))
		default:
			b.WriteRune(unicode.ToLower(r))
		}
		i += size
	}
	return b.String()
}

// pluralize returns the naive plural form mapping a sqlc struct name back to
// the migration table name: Store -> stores.
func pluralize(name string) string {
	return name + "s"
}
