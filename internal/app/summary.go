package app

import (
	"fmt"
	"io"
	"path/filepath"
)

// summary is the successful outcome of an `app new` run.
type summary struct {
	data        templateData
	projectRoot string
	plan        *outputPlan
	artifacts   []string
}

// printSummary reports what was generated, without asking the reader to
// maintain client types by hand.
func printSummary(w io.Writer, s summary) {
	appDir := filepath.Join(s.projectRoot, "app", s.data.Layer, s.data.Name)
	fmt.Fprintf(w, "App: %s\n", s.data.Name)
	fmt.Fprintf(w, "Layer: %s\n", s.data.Layer)
	fmt.Fprintf(w, "Path: %s\n", appDir)
	fmt.Fprintf(w, "Image: %s/%s:dev\n", s.data.ImagePrefix, s.data.Name)
	fmt.Fprintf(w, "Port: %d\n", s.data.port())
	fmt.Fprintf(w, "Generated: %d source files\n", len(s.plan.files))
	for _, file := range s.plan.files {
		fmt.Fprintf(w, "  %s\n", file.path)
	}
	for _, dir := range s.plan.emptyDirs {
		fmt.Fprintf(w, "Empty directory: %s\n", dir)
	}
	fmt.Fprintf(w, "Artifacts:\n")
	for _, artifact := range s.artifacts {
		fmt.Fprintf(w, "  %s\n", artifact)
	}
	fmt.Fprintf(w, "Next steps:\n")
	fmt.Fprintf(w, "  make build\n")
	fmt.Fprintf(w, "  make run\n")
}
