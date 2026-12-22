// Package policy holds the value normalization and type vocabulary shared by
// preset manifests and blueprint policy overrides.
package policy

import "fmt"

// NormalizeValue converts a decoded TOML value into a supported policy value
// (string, int64 or bool). Integers of any Go width used by TOML decoders are
// normalized to int64.
func NormalizeValue(value any) (any, bool) {
	switch typed := value.(type) {
	case string:
		return typed, true
	case bool:
		return typed, true
	case int64:
		return typed, true
	case int:
		return int64(typed), true
	default:
		return nil, false
	}
}

// Kind returns the stable policy type name used in mismatch diagnostics.
func Kind(value any) string {
	switch value.(type) {
	case string:
		return "string"
	case bool:
		return "bool"
	case int64, int:
		return "int"
	default:
		return fmt.Sprintf("%T", value)
	}
}
