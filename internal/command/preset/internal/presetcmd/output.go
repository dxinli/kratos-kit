// Package presetcmd holds the JSON and error-output helpers shared by the
// preset list and show command leaves.
package presetcmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/dxinli/kratos-kit/internal/preset"
)

// Profiles is the fixed-layer JSON shape of a preset's profiles.
type Profiles struct {
	Service   preset.Profile `json:"service"`
	Admin     preset.Profile `json:"admin"`
	Interface preset.Profile `json:"interface"`
}

// NewProfiles converts a definition's profile map to its JSON shape.
func NewProfiles(def preset.Definition) Profiles {
	p := def.ProfilesJSON()
	return Profiles{Service: p.Service, Admin: p.Admin, Interface: p.Interface}
}

type errorEnvelope struct {
	OK    bool          `json:"ok"`
	Error *preset.Error `json:"error"`
}

// WriteFailure writes the unified JSON error object for a failed --json
// command. Unexpected errors are wrapped under invalid_preset.
func WriteFailure(w io.Writer, err error) error {
	pe := &preset.Error{Code: "invalid_preset", Message: err.Error(), Details: []preset.Detail{}}
	if target, ok := errors.AsType[*preset.Error](err); ok {
		pe = target
	}
	if pe.Details == nil {
		pe.Details = []preset.Detail{}
	}
	return Encode(w, errorEnvelope{OK: false, Error: pe})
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
