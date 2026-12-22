package preset

import (
	"fmt"
	"strings"
)

// Error is the stable preset error shape. Code is a top-level error code such
// as preset_not_found or invalid_preset; Details carry field-level findings.
type Error struct {
	Code    string   `json:"code"`
	Message string   `json:"message"`
	Details []Detail `json:"details"`
}

// Detail is one field-level preset error.
type Detail struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Error renders the message and field details for human output.
func (e *Error) Error() string {
	if len(e.Details) == 0 {
		return e.Message
	}
	parts := make([]string, 0, len(e.Details))
	for _, detail := range e.Details {
		parts = append(parts, detail.Message)
	}
	return e.Message + ": " + strings.Join(parts, "; ")
}

func newError(code, format string, args ...any) *Error {
	return &Error{
		Code:    code,
		Message: fmt.Sprintf(format, args...),
		Details: []Detail{},
	}
}

func (e *Error) add(file, path, code, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	switch {
	case file != "" && path != "":
		msg = fmt.Sprintf("%s: %s: %s", file, path, msg)
	case file != "":
		msg = fmt.Sprintf("%s: %s", file, msg)
	case path != "":
		msg = fmt.Sprintf("%s: %s", path, msg)
	}
	e.Details = append(e.Details, Detail{Path: path, Code: code, Message: msg})
}
