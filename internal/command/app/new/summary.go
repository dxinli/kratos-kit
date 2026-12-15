package new

import (
	"fmt"
	"io"
	"path/filepath"
)

// summary is the successful outcome of an `app new` run.
type summary struct {
	data        templateData
	projectRoot string
	artifacts   []string
}

// printSummary reports what was generated, without asking the reader to
// maintain client types by hand.
func printSummary(w io.Writer, s summary) {
	appDir := filepath.Join(s.projectRoot, filepath.FromSlash(s.data.paths.AppDir()))
	_, _ = fmt.Fprintf(w, "App: %s\n", s.data.Name)
	_, _ = fmt.Fprintf(w, "Layer: %s\n", s.data.Layer)
	_, _ = fmt.Fprintf(w, "Path: %s\n", appDir)
	_, _ = fmt.Fprintf(w, "Image: %s/%s:dev\n", s.data.ImagePrefix, s.data.Name)
	_, _ = fmt.Fprintf(w, "Port: %d\n", s.data.port())
	_, _ = fmt.Fprintf(w, "Artifacts:\n")
	for _, artifact := range s.artifacts {
		_, _ = fmt.Fprintf(w, "  %s\n", artifact)
	}
	_, _ = fmt.Fprintf(w, "Next steps:\n")
	_, _ = fmt.Fprintf(w, "  make build\n")
	_, _ = fmt.Fprintf(w, "  make run\n")
}
