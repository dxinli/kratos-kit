package data

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/component"
)

// extraDataGeneratorCatalog wraps the embedded catalog and serves one extra
// component that declares generator = "data", so a test can install a second
// data backend beside sqlc.
type extraDataGeneratorCatalog struct {
	component.Catalog
}

func (c extraDataGeneratorCatalog) Components() []string {
	return append(c.Catalog.Components(), "duckdb")
}

func (c extraDataGeneratorCatalog) Known(name string) (bool, error) {
	if name == "duckdb" {
		return true, nil
	}
	return c.Catalog.Known(name)
}

func (c extraDataGeneratorCatalog) Manifest(name string) (component.Manifest, error) {
	if name == "duckdb" {
		return component.Manifest{
			Name:        "duckdb",
			Category:    "codegen",
			Layers:      []string{"service"},
			Description: "Second data backend.",
			Generator:   "data",
		}, nil
	}
	return c.Catalog.Manifest(name)
}

// TestGenDataRejectsMultipleGenerators proves the data-backend dispatch
// refuses an app with two installed generator = "data" components instead of
// picking one. The error names both components and the run writes nothing.
func TestGenDataRejectsMultipleGenerators(t *testing.T) {
	root := genFixtureApp(t)
	genWriteFile(t, root, "kratos-kit.toml", genReadFile(t, filepath.Join(root, "kratos-kit.toml"))+`
[[app.component]]
name = "duckdb"
source = "embedded"
`)
	catalog := extraDataGeneratorCatalog{Catalog: &component.EmbeddedCatalog{}}

	_, stderr, code := runGenWithCatalog(t, &genFakeRunner{t: t}, catalog, root, "data", "fulfillment", "--all")
	if code == 0 {
		t.Fatal("gen data with two data generator components succeeded; want the ambiguity error")
	}
	for _, want := range []string{
		"multiple data generator components",
		"sqlc",
		"duckdb",
		"one is expected",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr = %q, want it to contain %q", stderr, want)
		}
	}

	appDir := filepath.Join(root, "app", "service", "fulfillment")
	for _, rel := range []string{
		"internal/data/stores.go",
		"internal/data/queries/stores.sql",
	} {
		if _, err := os.Stat(filepath.Join(appDir, filepath.FromSlash(rel))); err == nil {
			t.Errorf("%s written before the generator dispatch failed", rel)
		}
	}
}
