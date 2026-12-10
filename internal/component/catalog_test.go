package component

import (
	"io/fs"
	"testing"
	"testing/fstest"
)

// fakeCatalog is a Catalog backed by fstest.MapFS, so tests observe component
// lookups without the embedded tree.
type fakeCatalog struct {
	fs     fstest.MapFS
	opened []string
}

func (f *fakeCatalog) Components() []string {
	var names []string
	entries, err := fs.ReadDir(f.fs, ".")
	if err != nil {
		return names
	}
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names
}

func (f *fakeCatalog) Known(name string) (bool, error) {
	_, err := fs.Stat(f.fs, name)
	if err != nil {
		return false, nil
	}
	return true, nil
}

func (f *fakeCatalog) Open(name string) (fs.FS, error) {
	f.opened = append(f.opened, name)
	dir := name
	if _, err := fs.Stat(f.fs, dir); err != nil {
		return nil, &fs.PathError{Op: "stat", Path: dir, Err: fs.ErrNotExist}
	}
	return fs.Sub(f.fs, dir)
}

// TestEmbeddedCatalogWithoutComponents pins the production catalog contract
// before #23 adds the first embedded components: it is serviceable (the embed
// floor exists), lists no components yet and reports unknown names.
func TestEmbeddedCatalogWithoutComponents(t *testing.T) {
	catalog := EmbeddedCatalog{}
	if components := catalog.Components(); len(components) != 0 {
		t.Fatalf("components = %v, want none until #23 adds embedded components", components)
	}
	if _, err := catalog.Open("postgres"); err == nil {
		t.Fatal("open postgres succeeded, want an unknown-component error")
	}
	if _, err := catalog.Open("../escape"); err == nil {
		t.Fatal("open escaping component succeeded, want an error")
	}
	if known, err := catalog.Known("postgres"); err != nil || known {
		t.Fatalf("known postgres = %v, %v; want false, nil before #23", known, err)
	}
}

// TestFakeCatalogObservesLookups proves tests can observe component lookups
// through the Catalog seam with an in-memory filesystem, without the
// embedded tree.
func TestFakeCatalogObservesLookups(t *testing.T) {
	fake := &fakeCatalog{fs: fstest.MapFS{
		"postgres/component.toml":         &fstest.MapFile{Data: []byte("schema = 1\n")},
		"postgres/templates/data.go.tmpl": &fstest.MapFile{Data: []byte("package data\n")},
	}}
	if got := fake.Components(); len(got) != 1 || got[0] != "postgres" {
		t.Fatalf("components = %v, want [postgres]", got)
	}
	fsys, err := fake.Open("postgres")
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	data, err := fs.ReadFile(fsys, "component.toml")
	if err != nil {
		t.Fatalf("read component.toml: %v", err)
	}
	if string(data) != "schema = 1\n" {
		t.Fatalf("component.toml = %q, want the fake content", data)
	}
	if len(fake.opened) != 1 || fake.opened[0] != "postgres" {
		t.Fatalf("opened = %v, want [postgres]", fake.opened)
	}
	if _, err := fake.Open("missing"); err == nil {
		t.Fatal("open missing component succeeded, want an error")
	}
}

// TestEmbeddedCatalogEmbedFloor proves the embed directive compiles, so the
// production catalog is backed by the embedded tree, not a filesystem read.
func TestEmbeddedCatalogEmbedFloor(t *testing.T) {
	if _, err := fs.Stat(embeddedCatalog, "catalog/README.md"); err != nil {
		t.Fatalf("embedded catalog floor file is missing: %v", err)
	}
}
