// Package docscmd holds the JSON output and stable error mapping shared by
// the docs command subtree.
package docscmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/dxinli/kratos-kit/internal/blueprint"
	"github.com/dxinli/kratos-kit/internal/docs"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/preset"
)

// Detail is one field-level failure detail.
type Detail struct {
	Path    string `json:"path,omitempty"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message"`
}

// Error is the stable docs command error with a machine-readable code.
type Error struct {
	Code    string
	Message string
	Details []Detail
	Err     error
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return e.Code
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// Fail builds a command error with a formatted message.
func Fail(code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

type errorBody struct {
	Code    string   `json:"code"`
	Message string   `json:"message"`
	Details []Detail `json:"details,omitempty"`
}

type failureEnvelope struct {
	OK    bool      `json:"ok"`
	Error errorBody `json:"error"`
}

// WriteFailure writes the unified {"ok":false,"error":{...}} object for a
// failed --json command.
func WriteFailure(w io.Writer, err error) error {
	body := mapError(err)
	return Encode(w, failureEnvelope{OK: false, Error: body})
}

func mapError(err error) errorBody {
	if target, ok := errors.AsType[*Error](err); ok {
		details := target.Details
		if details == nil {
			details = []Detail{}
		}
		return errorBody{Code: target.Code, Message: target.Message, Details: details}
	}
	if target, ok := errors.AsType[*docs.RenderError](err); ok {
		code := target.Code
		if code == "" {
			code = "render_failed"
		}
		return errorBody{Code: code, Message: target.Message}
	}
	if target, ok := errors.AsType[*preset.Error](err); ok {
		code := target.Code
		if code == "" {
			code = "invalid_preset"
		}
		details := make([]Detail, 0, len(target.Details))
		for _, detail := range target.Details {
			details = append(details, Detail{Path: detail.Path, Code: detail.Code, Message: detail.Message})
		}
		return errorBody{Code: code, Message: target.Error(), Details: details}
	}
	if failure, ok := errors.AsType[*blueprint.Failure](err); ok {
		code := "invalid_blueprint"
		if len(failure.Errors) > 0 && allSameCode(failure.Errors, failure.Errors[0].Code) &&
			(failure.Errors[0].Code == "preset_not_found" || failure.Errors[0].Code == "invalid_preset" || failure.Errors[0].Code == "blueprint_not_found") {
			code = failure.Errors[0].Code
		}
		details := make([]Detail, 0, len(failure.Errors))
		for _, entry := range failure.Errors {
			details = append(details, Detail{Path: entry.Path, Code: entry.Code, Message: entry.Message})
		}
		return errorBody{Code: code, Message: failure.Error(), Details: details}
	}
	if errors.Is(err, meta.ErrMetadataMissing) {
		return errorBody{Code: "metadata_missing", Message: err.Error()}
	}
	return errorBody{Code: "invalid_input", Message: err.Error()}
}

func allSameCode(errs []blueprint.ValidationError, code string) bool {
	for _, entry := range errs {
		if entry.Code != code {
			return false
		}
	}
	return true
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

// SameSource reports whether two preset sources resolve to the same source.
func SameSource(a, b preset.Source) bool {
	return a.Kind == b.Kind && a.Value == b.Value && a.Ref == b.Ref && a.Commit == b.Commit && strings.TrimSpace(a.Kind) != ""
}
