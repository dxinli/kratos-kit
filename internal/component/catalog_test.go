package component

import (
	"io/fs"
	"reflect"
	"strings"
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

// Manifest serves a manifest parsed from the fake's own component.toml.
func (f *fakeCatalog) Manifest(name string) (Manifest, error) {
	data, err := fs.ReadFile(f.fs, name+"/component.toml")
	if err != nil {
		return Manifest{}, &fs.PathError{Op: "read", Path: name + "/component.toml", Err: fs.ErrNotExist}
	}
	return ParseManifest(data)
}

// TestEmbeddedCatalogListsV1Components pins the production contract: the
// embedded catalog serves the v1 component set, sorted.
func TestEmbeddedCatalogListsV1Components(t *testing.T) {
	catalog := EmbeddedCatalog{}
	got := catalog.Components()
	want := []string{"auth", "client-contract", "grpc-client", "logging", "postgres", "redis", "rocketmq", "sqlc", "tracing"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("components = %v, want %v", got, want)
	}
	for _, name := range want {
		known, err := catalog.Known(name)
		if err != nil || !known {
			t.Errorf("known %s = %v, %v; want true, nil", name, known, err)
		}
	}
	if known, err := catalog.Known("mysql"); err != nil || known {
		t.Errorf("known mysql = %v, %v; want false, nil", known, err)
	}
	if _, err := catalog.Open("../escape"); err == nil {
		t.Fatal("open escaping component succeeded, want an error")
	}
}

// TestEmbeddedCatalogManifestsAreValid pins the production manifests: every
// embedded component.toml parses, validates and declares the contract fields
// that #23 promises (category, layers, requires, generator, description).
func TestEmbeddedCatalogManifestsAreValid(t *testing.T) {
	catalog := EmbeddedCatalog{}
	want := map[string]struct {
		category   string
		layers     []string
		requires   []string
		generator  string
		rulePacks  []string
		fieldCount int
	}{
		"postgres":        {"data", []string{"service", "admin"}, nil, "", []string{"service-data"}, 1},
		"sqlc":            {"codegen", []string{"service", "admin"}, []string{"postgres"}, "data", []string{"service-data"}, 0},
		"redis":           {"data", []string{"service", "admin", "interface"}, nil, "", []string{"service-data"}, 1},
		"rocketmq":        {"data", []string{"service", "admin"}, nil, "", []string{"messaging"}, 1},
		"grpc-client":     {"client", []string{"interface"}, nil, "", []string{"interface-client"}, 1},
		"client-contract": {"client", []string{"interface"}, nil, "", []string{"interface-client"}, 0},
		"auth":            {"contrib", []string{"service", "admin", "interface"}, nil, "", nil, 1},
		"logging":         {"contrib", []string{"service", "admin", "interface"}, nil, "", nil, 0},
		"tracing":         {"contrib", []string{"service", "admin", "interface"}, nil, "", nil, 1},
	}
	for name, expect := range want {
		m, err := catalog.Manifest(name)
		if err != nil {
			t.Fatalf("manifest %s: %v", name, err)
		}
		if m.Category != expect.category {
			t.Errorf("%s category = %q, want %q", name, m.Category, expect.category)
		}
		if !reflect.DeepEqual(m.Layers, expect.layers) {
			t.Errorf("%s layers = %v, want %v", name, m.Layers, expect.layers)
		}
		if !reflect.DeepEqual(m.Requires, expect.requires) {
			t.Errorf("%s requires = %v, want %v", name, m.Requires, expect.requires)
		}
		if m.Generator != expect.generator {
			t.Errorf("%s generator = %q, want %q", name, m.Generator, expect.generator)
		}
		if !reflect.DeepEqual(m.RulePacks, expect.rulePacks) {
			t.Errorf("%s rule_packs = %v, want %v", name, m.RulePacks, expect.rulePacks)
		}
		if m.Description == "" {
			t.Errorf("%s has no description", name)
		}
		if len(m.ProtoFields) != expect.fieldCount {
			t.Errorf("%s proto_fields = %d, want %d", name, len(m.ProtoFields), expect.fieldCount)
		}
	}
}

// TestDataComponentsFollowStartupContract pins the cross-component contract:
// a data component validates its required config in its conf proto and its
// templates never return a nil handle as a success value. New data components
// (for example an MQ integration) inherit these assertions automatically.
func TestDataComponentsFollowStartupContract(t *testing.T) {
	catalog := EmbeddedCatalog{}
	for _, name := range catalog.Components() {
		m, err := catalog.Manifest(name)
		if err != nil {
			t.Fatalf("manifest %s: %v", name, err)
		}
		if m.Category != "data" {
			continue
		}
		fsys, err := catalog.Open(name)
		if err != nil {
			t.Fatalf("open %s: %v", name, err)
		}
		for _, protoFile := range m.ProtoFiles {
			data, err := fs.ReadFile(fsys, protoFile.Src)
			if err != nil {
				t.Fatalf("%s: read %s: %v", name, protoFile.Src, err)
			}
			if !strings.Contains(string(data), "(buf.validate") {
				t.Errorf("%s: %s has no protovalidate rule; required config must fail Bootstrap.Validate()", name, protoFile.Src)
			}
		}
		for _, file := range m.Files {
			if !strings.HasSuffix(file.Src, ".go.tmpl") {
				continue
			}
			data, err := fs.ReadFile(fsys, file.Src)
			if err != nil {
				t.Fatalf("%s: read %s: %v", name, file.Src, err)
			}
			if strings.Contains(string(data), "return nil, nil") {
				t.Errorf("%s: %s returns (nil, nil); the contract requires a usable handle or an error", name, file.Src)
			}
		}
	}
}

// TestEmbeddedCatalogServesComponentFiles pins Open: the embedded directory
// of one component is readable and rooted at that directory.
func TestEmbeddedCatalogServesComponentFiles(t *testing.T) {
	catalog := EmbeddedCatalog{}
	fsys, err := catalog.Open("postgres")
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	if _, err := fs.Stat(fsys, "component.toml"); err != nil {
		t.Errorf("open postgres does not serve component.toml: %v", err)
	}
	if _, err := fs.Stat(fsys, "files/internal/data/postgres.go.tmpl"); err != nil {
		t.Errorf("open postgres does not serve its templates: %v", err)
	}
	if _, err := catalog.Open("missing"); err == nil {
		t.Fatal("open missing succeeded, want an error")
	}
}

// TestFakeCatalogObservesLookups proves tests can observe component lookups
// through the Catalog seam with an in-memory filesystem, without the
// embedded tree.
func TestFakeCatalogObservesLookups(t *testing.T) {
	fake := &fakeCatalog{fs: fstest.MapFS{
		"postgres/component.toml": &fstest.MapFile{Data: []byte("schema = 1\nname = \"postgres\"\ncategory = \"data\"\nlayers = [\"service\"]\ndescription = \"Postgres.\"\n")},
		"postgres/data.go.tmpl":   &fstest.MapFile{Data: []byte("package data\n")},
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
	if string(data) != "schema = 1\nname = \"postgres\"\ncategory = \"data\"\nlayers = [\"service\"]\ndescription = \"Postgres.\"\n" {
		t.Fatalf("component.toml = %q, want the fake content", data)
	}
	if len(fake.opened) != 1 || fake.opened[0] != "postgres" {
		t.Fatalf("opened = %v, want [postgres]", fake.opened)
	}
	m, err := fake.Manifest("postgres")
	if err != nil {
		t.Fatalf("manifest postgres: %v", err)
	}
	if m.Name != "postgres" || m.Category != "data" {
		t.Errorf("manifest = %#v", m)
	}
	if _, err := fake.Manifest("missing"); err == nil {
		t.Fatal("manifest missing succeeded, want an error")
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

// TestEmbeddedCatalogDevAssets proves each component's local development
// contribution is declared by its manifest and shipped as component assets.
func TestEmbeddedCatalogDevAssets(t *testing.T) {
	catalog := EmbeddedCatalog{}
	want := map[string]struct {
		compose, env, script bool
	}{
		"postgres": {true, true, true},
		"redis":    {true, false, false},
		"rocketmq": {true, false, false},
		"sqlc":     {false, false, true},
	}
	for name, expect := range want {
		m, err := catalog.Manifest(name)
		if err != nil {
			t.Fatalf("manifest %s: %v", name, err)
		}
		got := struct{ compose, env, script bool }{m.Dev.Compose != "", m.Dev.Env != "", m.Dev.Script != ""}
		if got != expect {
			t.Errorf("%s dev declarations = %+v, want %+v", name, got, expect)
		}
		fsys, err := catalog.Open(name)
		if err != nil {
			t.Fatalf("open %s: %v", name, err)
		}
		for _, src := range []string{m.Dev.Compose, m.Dev.Env, m.Dev.Script} {
			if src == "" {
				continue
			}
			if _, err := fs.Stat(fsys, src); err != nil {
				t.Errorf("%s dev template %s missing: %v", name, src, err)
			}
		}
	}
}

// TestEmbeddedCatalogGenAndSetupAssets proves generation and setup
// contributions are declared and shipped by their components.
func TestEmbeddedCatalogGenAndSetupAssets(t *testing.T) {
	catalog := EmbeddedCatalog{}
	want := map[string]struct {
		genScript, setupScript bool
		genFiles               int
	}{
		"sqlc":            {true, false, 0},
		"client-contract": {true, true, 4},
	}
	for name, expect := range want {
		m, err := catalog.Manifest(name)
		if err != nil {
			t.Fatalf("manifest %s: %v", name, err)
		}
		if got := (m.Gen.Script != ""); got != expect.genScript {
			t.Errorf("%s gen script = %v, want %v", name, got, expect.genScript)
		}
		if got := (m.Setup.Script != ""); got != expect.setupScript {
			t.Errorf("%s setup script = %v, want %v", name, got, expect.setupScript)
		}
		if len(m.Gen.Files) != expect.genFiles {
			t.Errorf("%s gen files = %d, want %d", name, len(m.Gen.Files), expect.genFiles)
		}
		fsys, err := catalog.Open(name)
		if err != nil {
			t.Fatalf("open %s: %v", name, err)
		}
		for _, src := range []string{m.Gen.Script, m.Setup.Script} {
			if src == "" {
				continue
			}
			if _, err := fs.Stat(fsys, src); err != nil {
				t.Errorf("%s template %s missing: %v", name, src, err)
			}
		}
		for _, file := range m.Gen.Files {
			if _, err := fs.Stat(fsys, file.Src); err != nil {
				t.Errorf("%s gen file template %s missing: %v", name, file.Src, err)
			}
		}
	}
}
