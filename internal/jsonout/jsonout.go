// Package jsonout holds the deterministic JSON encoding and unified failure
// envelope helpers shared by the new --json commands.
package jsonout

import (
	"encoding/json"
	"fmt"
	"io"
)

// FailureEnvelope is the unified {"ok":false,"error":{...}} object written by
// commands whose failure shape follows the skill-agent contract.
type FailureEnvelope struct {
	OK    bool `json:"ok"`
	Error any  `json:"error"`
}

// Encode writes v as indented JSON followed by a newline.
func Encode(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return fmt.Errorf("encode JSON: %w", err)
	}
	return nil
}

// WriteFailure writes the unified failure envelope with the given error body.
func WriteFailure(w io.Writer, body any) error {
	return Encode(w, FailureEnvelope{OK: false, Error: body})
}
