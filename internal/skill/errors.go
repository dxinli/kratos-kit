// Package skill owns the embedded init-project skill assets and the
// deterministic installer used by `kratos-kit skills install`.
package skill

import "fmt"

// Detail is one field/file-level install failure or conflict detail.
type Detail struct {
	Path    string `json:"path,omitempty"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message"`
}

// Error is a stable skills-install error with a machine-readable code.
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

// Fail builds a skill error with a formatted message.
func Fail(code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}
