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
	"strings"
	"sync"

	"github.com/dxinli/kratos-kit/internal/rulepack"
)

//go:embed all:catalog/**
var embeddedCatalog embed.FS

// Catalog reads the kit's component definitions. Manifests are served
// through the Manifest method, so a command can list a component's
// metadata without touching the embedded filesystem.
type Catalog interface {
	// Components returns the sorted names of the components the catalog
	// provides.
	Components() []string
	// Known reports whether the catalog provides the named component.
	Known(name string) (bool, error)
	// Open returns the embedded filesystem of one component directory,
	// rooted at that directory, reporting a descriptive error for an
	// unknown name.
	Open(name string) (fs.FS, error)
	// Manifest returns the manifest of the named component, reporting a
	// descriptive error for an unknown name.
	Manifest(name string) (Manifest, error)
}

// PackLookup adapts a Catalog to rulepack's component lookup, reporting a
// missing catalog or unknown component as an error.
func PackLookup(catalog Catalog) rulepack.ComponentPacks {
	return func(name string) ([]string, error) {
		if catalog == nil {
			return nil, fmt.Errorf("component catalog is unavailable")
		}
		manifest, err := catalog.Manifest(name)
		if err != nil {
			return nil, fmt.Errorf("load component %q: %v", name, err)
		}
		return manifest.RulePacks, nil
	}
}

// EmbeddedCatalog is the production Catalog: the components embedded in the
// kit binary under internal/component/catalog. Manifests are parsed and
// validated once, on first use; every value copy shares that one load.
type EmbeddedCatalog struct {
	once sync.Once
	svc  *Service
	err  error
}

// service lazily builds the manifest-aware service of the embedded catalog.
func (c *EmbeddedCatalog) service() (*Service, error) {
	c.once.Do(func() {
		root, err := fs.Sub(embeddedCatalog, "catalog")
		if err != nil {
			c.err = err
			return
		}
		c.svc, c.err = LoadCatalog(root)
	})
	return c.svc, c.err
}

// Components returns the sorted names of the embedded components.
func (c *EmbeddedCatalog) Components() []string {
	svc, err := c.service()
	if err != nil {
		return nil
	}
	return svc.Components()
}

// validateComponentName rejects an empty or path-escaping component name.
func validateComponentName(name string) error {
	if name == "" {
		return fmt.Errorf("component name is required")
	}
	for part := range strings.SplitSeq(name, "/") {
		if part == "." || part == ".." || strings.ContainsAny(part, `/\`) {
			return fmt.Errorf("invalid component name %q", name)
		}
	}
	return nil
}

// Known reports whether the catalog provides the named component.
func (c *EmbeddedCatalog) Known(name string) (bool, error) {
	if err := validateComponentName(name); err != nil {
		return false, err
	}
	svc, err := c.service()
	if err != nil {
		return false, err
	}
	return svc.Known(name)
}

// Open returns the embedded filesystem of one component directory.
func (c *EmbeddedCatalog) Open(name string) (fs.FS, error) {
	if err := validateComponentName(name); err != nil {
		return nil, err
	}
	svc, err := c.service()
	if err != nil {
		return nil, err
	}
	return svc.Open(name)
}

// Manifest returns the manifest of one embedded component.
func (c *EmbeddedCatalog) Manifest(name string) (Manifest, error) {
	svc, err := c.service()
	if err != nil {
		return Manifest{}, err
	}
	return svc.Manifest(name)
}
