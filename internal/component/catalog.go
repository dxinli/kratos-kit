// Package component defines the component catalog seam: commands read the
// kit's embedded component definitions through this interface so production
// serves the embedded catalog while tests inject an fstest.MapFS-backed fake
// and observe which component a command consults without touching the real
// embedded tree.
package component

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
)

//go:embed catalog/**
var embeddedCatalog embed.FS

// Catalog reads the kit's component definitions.
type Catalog interface {
	// Components returns the sorted names of the components the catalog
	// provides.
	Components() []string
	// Known reports whether the catalog provides the named component.
	Known(name string) (bool, error)
	// Open returns the embedded filesystem of one component directory,
	// rooted at that directory, reporting a descriptive error for an unknown
	// name.
	Open(name string) (fs.FS, error)
}

// EmbeddedCatalog is the production Catalog: the components embedded in the
// kit binary under internal/component/catalog.
type EmbeddedCatalog struct{}

// Components returns the sorted names of the embedded components.
func (EmbeddedCatalog) Components() []string {
	entries, err := fs.ReadDir(embeddedCatalog, "catalog")
	if err != nil {
		return nil
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names
}

// Known reports whether the catalog provides the named component.
func (EmbeddedCatalog) Known(name string) (bool, error) {
	if name == "" {
		return false, fmt.Errorf("component name is required")
	}
	for _, part := range strings.Split(name, "/") {
		if part == "." || part == ".." || strings.ContainsAny(part, `/\`) {
			return false, fmt.Errorf("invalid component name %q", name)
		}
	}
	_, err := fs.Stat(embeddedCatalog, path.Join("catalog", name))
	if err != nil {
		return false, nil
	}
	return true, nil
}

// Open returns the embedded filesystem of one component directory.
func (EmbeddedCatalog) Open(name string) (fs.FS, error) {
	if name == "" {
		return nil, fmt.Errorf("component name is required")
	}
	for _, part := range strings.Split(name, "/") {
		if part == "." || part == ".." || strings.ContainsAny(part, `/\`) {
			return nil, fmt.Errorf("invalid component name %q", name)
		}
	}
	dir := path.Join("catalog", name)
	if _, err := fs.Stat(embeddedCatalog, dir); err != nil {
		return nil, fmt.Errorf("unknown component %q: %v", name, err)
	}
	return fs.Sub(embeddedCatalog, dir)
}
