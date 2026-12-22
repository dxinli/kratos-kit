// Package naming holds the name and identifier rules shared by the project and
// application generators: name validation, environment prefixes, and the
// PascalCase and proto package forms derived from a name.
package naming

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// NamePattern matches the project and application name form: a lowercase
	// letter followed by lowercase letters, digits, or hyphens.
	NamePattern = `^[a-z][a-z0-9-]*$`
	// EnvPrefixPattern matches an environment variable prefix: an uppercase
	// letter followed by uppercase letters, digits, or underscores.
	EnvPrefixPattern = `^[A-Z][A-Z0-9_]*$`
)

// ValidName reports whether name is a well-formed project or application name.
func ValidName(name string) bool {
	if len(name) == 0 || name[0] < 'a' || name[0] > 'z' {
		return false
	}
	for i := 1; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' {
			continue
		}
		return false
	}
	return true
}

// ValidEnvPrefix reports whether prefix is a well-formed environment variable
// prefix: it must match EnvPrefixPattern and must not end with '_'.
func ValidEnvPrefix(prefix string) bool {
	if len(prefix) == 0 || prefix[0] < 'A' || prefix[0] > 'Z' {
		return false
	}
	for i := 1; i < len(prefix); i++ {
		c := prefix[i]
		if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
			continue
		}
		return false
	}
	return prefix[len(prefix)-1] != '_'
}

// EnvPrefixFromName uppercases a name and replaces every non-alphanumeric
// character with an underscore, e.g. "my-layout" -> "MY_LAYOUT". Trailing
// underscores are trimmed so a name such as "trailing-" still derives a prefix
// accepted by ValidEnvPrefix.
func EnvPrefixFromName(name string) string {
	for i := 0; i < len(name); i++ {
		if name[i] >= utf8.RuneSelf {
			return envPrefixFromUnicode(name)
		}
	}
	var b strings.Builder
	b.Grow(len(name))
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c >= 'a' && c <= 'z':
			b.WriteByte(c - 'a' + 'A')
		case c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
			b.WriteByte(c)
		default:
			b.WriteByte('_')
		}
	}
	return strings.TrimRight(b.String(), "_")
}

// envPrefixFromUnicode is the non-ASCII fallback of EnvPrefixFromName; it
// keeps strings.ToUpper's full Unicode casing.
func envPrefixFromUnicode(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range strings.ToUpper(name) {
		switch {
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return strings.TrimRight(b.String(), "_")
}

// PascalName converts a hyphen-separated name to PascalCase, e.g.
// "order-api" -> "OrderApi".
func PascalName(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	start := 0
	for i := 0; i <= len(name); i++ {
		if i == len(name) || name[i] == '-' {
			if i > start {
				writeUpperFirst(&b, name[start:i])
			}
			start = i + 1
		}
	}
	return b.String()
}

// writeUpperFirst writes s with its first byte upper-cased; non-ASCII leading
// bytes go through strings.ToUpper so the conversion stays Unicode-aware.
func writeUpperFirst(b *strings.Builder, s string) {
	c := s[0]
	switch {
	case c >= 'a' && c <= 'z':
		b.WriteByte(c - 'a' + 'A')
	case c >= utf8.RuneSelf:
		b.WriteString(strings.ToUpper(s[:1]))
	default:
		b.WriteByte(c)
	}
	b.WriteString(s[1:])
}

// ProtoPkg converts a hyphen-separated name to a proto package identifier,
// e.g. "order-api" -> "order_api".
func ProtoPkg(name string) string {
	return SnakeName(name)
}

// SnakeName converts a hyphen-separated name to snake_case,
// e.g. "order-api" -> "order_api".
func SnakeName(name string) string {
	return strings.ReplaceAll(name, "-", "_")
}

// ProtoFieldName converts one Go field name to its proto snake_case name:
// StoreID -> store_id, CreatedAt -> created_at.
func ProtoFieldName(goName string) string {
	var b strings.Builder
	b.Grow(len(goName) + 4)
	prevLower := false
	for i := 0; i < len(goName); {
		r, size := utf8.DecodeRuneInString(goName[i:])
		if r >= 'A' && r <= 'Z' {
			nextLower := false
			if j := i + size; j < len(goName) {
				next, _ := utf8.DecodeRuneInString(goName[j:])
				nextLower = next >= 'a' && next <= 'z'
			}
			if i > 0 && (prevLower || nextLower) {
				b.WriteByte('_')
			}
		}
		writeLower(&b, r)
		prevLower = r >= 'a' && r <= 'z'
		i += size
	}
	return b.String()
}

// writeLower writes r lower-cased: ASCII in place, Unicode through
// unicode.ToLower.
func writeLower(b *strings.Builder, r rune) {
	switch {
	case r >= 'A' && r <= 'Z':
		b.WriteByte(byte(r - 'A' + 'a'))
	case r < utf8.RuneSelf:
		b.WriteByte(byte(r))
	default:
		b.WriteRune(unicode.ToLower(r))
	}
}

// goInitialisms maps a lower-cased snake_case part to its Go acronym form.
var goInitialisms = map[string]string{
	"id":   "ID",
	"api":  "API",
	"url":  "URL",
	"uri":  "URI",
	"http": "HTTP",
	"grpc": "GRPC",
}

// GoFieldName converts one proto field name in snake_case to its Go field
// name, e.g. "store_id" -> "storeID", "store_name" -> "storeName".
// Common initialisms keep their acronym: id -> ID, api -> API, url -> URL.
func GoFieldName(name string) string {
	var b strings.Builder
	b.Grow(len(name) + 4)
	start := 0
	for i := 0; i <= len(name); i++ {
		if i == len(name) || name[i] == '_' {
			if i > start {
				part := name[start:i]
				if acronym, ok := goInitialisms[strings.ToLower(part)]; ok {
					b.WriteString(acronym)
				} else {
					writeUpperFirst(&b, part)
				}
			}
			start = i + 1
		}
	}
	return b.String()
}

// GoGetterName derives the protobuf Go getter name of one snake_case field,
// e.g. "store_id" -> "GetStoreId".
func GoGetterName(name string) string {
	var b strings.Builder
	b.Grow(len(name) + 3)
	b.WriteString("Get")
	start := 0
	for i := 0; i <= len(name); i++ {
		if i == len(name) || name[i] == '_' || name[i] == '-' {
			if i > start {
				writeUpperFirst(&b, name[start:i])
			}
			start = i + 1
		}
	}
	return b.String()
}

// LowerFirst lower-cases the first rune of a name.
func LowerFirst(name string) string {
	if name == "" {
		return name
	}
	r, size := utf8.DecodeRuneInString(name)
	lower := unicode.ToLower(r)
	if lower == r {
		return name
	}
	var b strings.Builder
	b.Grow(len(name))
	b.WriteRune(lower)
	b.WriteString(name[size:])
	return b.String()
}
