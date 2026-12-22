// Package blueprintcmd holds the JSON output helpers shared by the blueprint
// validate and plan command leaves.
package blueprintcmd

import (
	"errors"
	"io"

	"github.com/dxinli/kratos-kit/internal/blueprint"
	"github.com/dxinli/kratos-kit/internal/jsonout"
)

type failureEnvelope struct {
	OK     bool                        `json:"ok"`
	Path   string                      `json:"path"`
	Errors []blueprint.ValidationError `json:"errors"`
}

// WriteFailure writes the stable blueprint JSON failure object to w. Errors
// from the blueprint package carry the resolved path and sorted error list;
// unexpected errors are wrapped under schema_invalid.
func WriteFailure(w io.Writer, fallbackPath string, err error) error {
	failure := &blueprint.Failure{Path: fallbackPath, Errors: []blueprint.ValidationError{}}
	if target, ok := errors.AsType[*blueprint.Failure](err); ok {
		failure = target
	}
	path := failure.Path
	if path == "" {
		path = fallbackPath
	}
	errs := failure.Errors
	if errs == nil {
		errs = []blueprint.ValidationError{}
	}
	if len(errs) == 0 {
		errs = []blueprint.ValidationError{{
			Code:    "schema_invalid",
			Message: err.Error(),
		}}
	}
	return jsonout.Encode(w, failureEnvelope{OK: false, Path: path, Errors: errs})
}
