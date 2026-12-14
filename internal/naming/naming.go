// Package naming holds the name and identifier rules shared by the project and
// application generators: name validation, environment prefixes, and the
// PascalCase and proto package forms derived from a name.
package naming

import (
	"regexp"
	"strings"
)

const (
	// NamePattern matches the project and application name form: a lowercase
	// letter followed by lowercase letters, digits, or hyphens.
	NamePattern = `^[a-z][a-z0-9-]*$`
	// EnvPrefixPattern matches an environment variable prefix: an uppercase
	// letter followed by uppercase letters, digits, or underscores.
	EnvPrefixPattern = `^[A-Z][A-Z0-9_]*$`
)

var (
	nameRE      = regexp.MustCompile(NamePattern)
	envPrefixRE = regexp.MustCompile(EnvPrefixPattern)
)

// ValidName reports whether name is a well-formed project or application name.
func ValidName(name string) bool {
	return nameRE.MatchString(name)
}

// ValidEnvPrefix reports whether prefix is a well-formed environment variable
// prefix: it must match EnvPrefixPattern and must not end with '_'.
func ValidEnvPrefix(prefix string) bool {
	return envPrefixRE.MatchString(prefix) && !strings.HasSuffix(prefix, "_")
}

// EnvPrefixFromName uppercases a name and replaces every non-alphanumeric
// character with an underscore, e.g. "my-layout" -> "MY_LAYOUT". Trailing
// underscores are trimmed so a name such as "trailing-" still derives a prefix
// accepted by ValidEnvPrefix.
func EnvPrefixFromName(name string) string {
	var b strings.Builder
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
	for _, part := range strings.Split(name, "-") {
		if part == "" {
			continue
		}
		b.WriteString(strings.ToUpper(part[:1]))
		b.WriteString(part[1:])
	}
	return b.String()
}

// ProtoPkg converts a hyphen-separated name to a proto package identifier,
// e.g. "order-api" -> "order_api".
func ProtoPkg(name string) string {
	return strings.ReplaceAll(name, "-", "_")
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
	runes := []rune(goName)
	for i, r := range runes {
		if r >= 'A' && r <= 'Z' {
			if i > 0 && (runes[i-1] >= 'a' && runes[i-1] <= 'z' || i+1 < len(runes) && runes[i+1] >= 'a' && runes[i+1] <= 'z') {
				b.WriteByte('_')
			}
		}
		b.WriteRune(r)
	}
	return strings.ToLower(b.String())
}

// GoFieldName converts one proto field name in snake_case to its Go field
// name, e.g. "store_id" -> "storeID", "store_name" -> "storeName".
// Common initialisms keep their acronym: id -> ID, api -> API, url -> URL.
func GoFieldName(name string) string {
	upper := map[string]string{
		"id":   "ID",
		"api":  "API",
		"url":  "URL",
		"uri":  "URI",
		"http": "HTTP",
		"grpc": "GRPC",
	}
	var b strings.Builder
	for _, part := range strings.Split(name, "_") {
		if part == "" {
			continue
		}
		if acronym, ok := upper[strings.ToLower(part)]; ok {
			b.WriteString(acronym)
			continue
		}
		b.WriteString(strings.ToUpper(part[:1]))
		b.WriteString(part[1:])
	}
	return b.String()
}

// GoGetterName derives the protobuf Go getter name of one snake_case field,
// e.g. "store_id" -> "GetStoreId".
func GoGetterName(name string) string {
	var b strings.Builder
	for _, part := range strings.Split(strings.ReplaceAll(name, "-", "_"), "_") {
		if part == "" {
			continue
		}
		b.WriteString(strings.ToUpper(part[:1]))
		b.WriteString(part[1:])
	}
	return "Get" + b.String()
}

// LowerFirst lower-cases the first rune of a name.
func LowerFirst(name string) string {
	if name == "" {
		return name
	}
	r := []rune(name)
	r[0] = []rune(strings.ToLower(string(r[0])))[0]
	return string(r)
}
