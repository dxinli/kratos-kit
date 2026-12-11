package app

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/component"
)

// manifestCatalog is a component.Catalog serving fixed manifests, so app
// component list tests control exactly which components exist and what they
// declare.
type manifestCatalog struct{ manifests []component.Manifest }

func (f manifestCatalog) Components() []string {
	names := make([]string, 0, len(f.manifests))
	for _, m := range f.manifests {
		names = append(names, m.Name)
	}
	sort.Strings(names)
	return names
}

func (f manifestCatalog) Known(name string) (bool, error) {
	for _, m := range f.manifests {
		if m.Name == name {
			return true, nil
		}
	}
	return false, nil
}

func (f manifestCatalog) Open(name string) (fs.FS, error) {
	return nil, fs.ErrNotExist
}

func (f manifestCatalog) Manifest(name string) (component.Manifest, error) {
	for _, m := range f.manifests {
		if m.Name == name {
			return m, nil
		}
	}
	return component.Manifest{}, os.ErrNotExist
}

func v1Manifests() []component.Manifest {
	return []component.Manifest{
		{Name: "postgres", Category: "data", Layers: []string{"service"}, Description: "Postgres integration."},
		{Name: "sqlc", Category: "codegen", Layers: []string{"service"}, Requires: []string{"postgres"}, Generator: "data", Description: "sqlc data backend."},
		{Name: "redis", Category: "data", Layers: []string{"service", "interface"}, Description: "Redis integration."},
		{Name: "grpc-client", Category: "client", Layers: []string{"interface"}, Description: "Downstream gRPC clients."},
	}
}

// registryWithComponents is a project whose service app records two
// components in its metadata.
func registryWithComponents(t *testing.T) string {
	t.Helper()
	root := newTestProject(t, "example.com/xianke")
	writeFile(t, root, "kratos-kit.toml", `schema = 1

[project]
name = "xianke"

[[app]]
name = "fulfillment"
layer = "service"
port = 9004
image = "xianke/fulfillment"

[[app.component]]
name = "postgres"
source = "embedded"

[[app.component]]
name = "sqlc"
source = "embedded"
`)
	writeFile(t, root, "app/service/fulfillment/main.go", "package main\n")
	return root
}

// TestComponentListAvailableTable pins the no-app mode: available components
// are listed from the catalog with category, layers, requires and generator.
func TestComponentListAvailableTable(t *testing.T) {
	registryWithComponents(t)
	stdout, _, code := runWithCatalog(t, &fakeToolRunner{t: t}, manifestCatalog{manifests: v1Manifests()}, "component", "list")
	if code != 0 {
		t.Fatalf("app component list exit code = %d; stdout:\n%s", code, stdout)
	}
	for _, want := range []string{
		"NAME", "CATEGORY", "LAYERS", "REQUIRES", "GENERATOR",
		"postgres", "data", "service",
		"redis", "service, interface",
		"sqlc", "codegen", "postgres",
		"grpc-client", "client", "interface",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("available table missing %q:\n%s", want, stdout)
		}
	}
}

// TestComponentListAvailableTableOmitsGeneratorWhenNone declares pins the
// stable table format: no component declares a generator, so the column is
// absent rather than empty.
func TestComponentListAvailableTableOmitsGeneratorColumn(t *testing.T) {
	registryWithComponents(t)
	manifests := []component.Manifest{
		{Name: "postgres", Category: "data", Layers: []string{"service"}, Description: "Postgres integration."},
	}
	stdout, _, code := runWithCatalog(t, &fakeToolRunner{t: t}, manifestCatalog{manifests: manifests}, "component", "list")
	if code != 0 {
		t.Fatalf("app component list exit code = %d; stdout:\n%s", code, stdout)
	}
	if strings.Contains(stdout, "GENERATOR") {
		t.Errorf("table shows a GENERATOR column although no component declares one:\n%s", stdout)
	}
}

// TestComponentListAvailableJSON pins the --json element shape for available
// components: name, category, layers, requires, generator, description.
func TestComponentListAvailableJSON(t *testing.T) {
	registryWithComponents(t)
	stdout, _, code := runWithCatalog(t, &fakeToolRunner{t: t}, manifestCatalog{manifests: v1Manifests()}, "component", "list", "--json")
	if code != 0 {
		t.Fatalf("app component list --json exit code = %d; stdout:\n%s", code, stdout)
	}
	var comps []struct {
		Name        string   `json:"name"`
		Category    string   `json:"category"`
		Layers      []string `json:"layers"`
		Requires    []string `json:"requires"`
		Generator   string   `json:"generator"`
		Description string   `json:"description"`
	}
	if err := json.Unmarshal([]byte(stdout), &comps); err != nil {
		t.Fatalf("decode JSON: %v; stdout:\n%s", err, stdout)
	}
	if len(comps) != 4 {
		t.Fatalf("components = %d, want 4", len(comps))
	}
	if comps[0].Name != "grpc-client" || comps[0].Category != "client" {
		t.Errorf("first = %#v, want sorted grpc-client", comps[0])
	}
	byName := map[string]struct {
		category  string
		layers    []string
		requires  []string
		generator string
	}{}
	for _, c := range comps {
		byName[c.Name] = struct {
			category  string
			layers    []string
			requires  []string
			generator string
		}{c.Category, c.Layers, c.Requires, c.Generator}
	}
	if byName["postgres"].category != "data" || !reflect.DeepEqual(byName["postgres"].layers, []string{"service"}) {
		t.Errorf("postgres = %#v", byName["postgres"])
	}
	if byName["sqlc"].generator != "data" || !reflect.DeepEqual(byName["sqlc"].requires, []string{"postgres"}) {
		t.Errorf("sqlc = %#v", byName["sqlc"])
	}
	if byName["redis"].category != "data" || !reflect.DeepEqual(byName["redis"].layers, []string{"service", "interface"}) {
		t.Errorf("redis = %#v", byName["redis"])
	}
	if byName["grpc-client"].category != "client" {
		t.Errorf("grpc-client = %#v", byName["grpc-client"])
	}
	// The generator field is always present in every element, empty when
	// the component declares none.
	var rawComps []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stdout), &rawComps); err != nil {
		t.Fatalf("decode raw JSON: %v", err)
	}
	for _, raw := range rawComps {
		if _, ok := raw["generator"]; !ok {
			t.Errorf("JSON element %v has no generator field, want it always present", raw)
		}
	}
}

// TestComponentListInstalledTable pins the with-app mode: the app's recorded
// components are listed with their source and status.
func TestComponentListInstalledTable(t *testing.T) {
	registryWithComponents(t)
	stdout, _, code := runWithCatalog(t, &fakeToolRunner{t: t}, manifestCatalog{manifests: v1Manifests()}, "component", "list", "fulfillment")
	if code != 0 {
		t.Fatalf("app component list fulfillment exit code = %d; stdout:\n%s", code, stdout)
	}
	for _, want := range []string{"NAME", "SOURCE", "STATUS", "BACKEND", "postgres", "embedded", "installed", "sqlc", "data"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("installed table missing %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "redis") {
		t.Errorf("installed table lists a component the app does not have:\n%s", stdout)
	}
}

// TestComponentListInstalledJSON pins the --json element shape for installed
// components: name, source, status.
func TestComponentListInstalledJSON(t *testing.T) {
	registryWithComponents(t)
	stdout, _, code := runWithCatalog(t, &fakeToolRunner{t: t}, manifestCatalog{manifests: v1Manifests()}, "component", "list", "fulfillment", "--json")
	if code != 0 {
		t.Fatalf("app component list --json exit code = %d; stdout:\n%s", code, stdout)
	}
	var comps []struct {
		Name      string `json:"name"`
		Source    string `json:"source"`
		Status    string `json:"status"`
		Generator string `json:"generator"`
	}
	if err := json.Unmarshal([]byte(stdout), &comps); err != nil {
		t.Fatalf("decode JSON: %v; stdout:\n%s", err, stdout)
	}
	if len(comps) != 2 {
		t.Fatalf("components = %d, want 2", len(comps))
	}
	want := []struct{ name, source, status, generator string }{
		{"postgres", "embedded", "installed", ""},
		{"sqlc", "embedded", "installed", "data"},
	}
	for i, w := range want {
		if comps[i].Name != w.name || comps[i].Source != w.source || comps[i].Status != w.status || comps[i].Generator != w.generator {
			t.Errorf("component %d = %#v, want %#v", i, comps[i], w)
		}
	}
}

// TestComponentListUnknownComponentErrors pins that a component recorded in
// metadata but unknown to the catalog is an error, not silently listed.
func TestComponentListUnknownComponentErrors(t *testing.T) {
	root := registryWithComponents(t)
	writeFile(t, root, "kratos-kit.toml", strings.Replace(writeManifest(t, root), "postgres", "mysql", 1))
	_, stderr, code := runWithCatalog(t, &fakeToolRunner{t: t}, manifestCatalog{manifests: v1Manifests()}, "component", "list", "fulfillment")
	if code == 0 {
		t.Fatal("app component list with an unknown component succeeded, want an error")
	}
	if !strings.Contains(stderr, "mysql") {
		t.Errorf("stderr = %q, want the unknown component mentioned", stderr)
	}
}

// writeManifest returns the app's metadata content for mutation helpers.
func writeManifest(t *testing.T, root string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "kratos-kit.toml"))
	if err != nil {
		t.Fatalf("read metadata: %v", err)
	}
	return string(data)
}

// TestComponentListUnknownAppErrors pins that an app name the registry does
// not know is an error, not an empty listing.
func TestComponentListUnknownAppErrors(t *testing.T) {
	registryWithComponents(t)
	_, stderr, code := runWithCatalog(t, &fakeToolRunner{t: t}, manifestCatalog{manifests: v1Manifests()}, "component", "list", "guest")
	if code == 0 {
		t.Fatal("app component list with an unknown app succeeded, want an error")
	}
	if !strings.Contains(stderr, "guest") {
		t.Errorf("stderr = %q, want the unknown app mentioned", stderr)
	}
}

// TestComponentListRequiresMetadata pins the missing-metadata contract: a
// project without kratos-kit.toml errors with a project init hint and does
// not create the file.
func TestComponentListRequiresMetadata(t *testing.T) {
	// newTestProject now pre-registers metadata; this test needs the opposite.
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module example.com/xianke\n\ngo 1.27.4\n")
	t.Chdir(root)
	_, stderr, code := runWithCatalog(t, &fakeToolRunner{t: t}, manifestCatalog{manifests: v1Manifests()}, "component", "list", "fulfillment")
	if code == 0 {
		t.Fatal("app component list without metadata succeeded, want an error")
	}
	if !strings.Contains(stderr, "project init") {
		t.Errorf("stderr = %q, want a project init hint", stderr)
	}
	if _, err := os.Stat(filepath.Join(mustGetwd(t), "kratos-kit.toml")); err == nil {
		t.Fatal("app component list created metadata itself")
	}
}

// TestComponentAddInstallsPostgres installs postgres into a service app
// through the command, with the fake runner, and asserts the whole write set
// lands: component files, shared conf.proto seams, config.yaml data, wire
// params and the metadata entry.
func TestComponentAddInstallsPostgres(t *testing.T) {
	root := newTestProject(t, "github.com/example/demo-project")
	if _, stderr, code := run(t, "new", "demo", "--service"); code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	stdout, stderr, code := runWithCatalog(t, &fakeToolRunner{t: t, writeArtifacts: true}, &component.EmbeddedCatalog{},
		"component", "add", "demo", "postgres")
	if code != 0 {
		t.Fatalf("component add exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	dir := filepath.Join(root, "app", "service", "demo")
	for _, rel := range []string{
		"internal/data/postgres.go",
		"internal/conf/conf_postgres.proto",
		"internal/conf/db_helper.go",
	} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("component file %s missing after install: %v", rel, err)
		}
	}
	shared, err := os.ReadFile(filepath.Join(dir, "internal", "conf", "conf.proto"))
	if err != nil {
		t.Fatalf("read conf.proto: %v", err)
	}
	for _, want := range []string{
		"import \"app/service/demo/internal/conf/conf_postgres.proto\";",
		"Database database = 1 [(buf.validate.field).required = true];",
	} {
		if !strings.Contains(string(shared), want) {
			t.Errorf("conf.proto lacks %q after install:\n%s", want, shared)
		}
	}
	config, err := os.ReadFile(filepath.Join(dir, "configs", "config.yaml"))
	if err != nil {
		t.Fatalf("read config.yaml: %v", err)
	}
	if !strings.Contains(string(config), "DEMO_DATA_DATABASE_SOURCE") {
		t.Errorf("config.yaml lacks the data section after install:\n%s", config)
	}
	wire, err := os.ReadFile(filepath.Join(dir, "cmd", "wire.go"))
	if err != nil {
		t.Fatalf("read wire.go: %v", err)
	}
	if !strings.Contains(string(wire), "dataCfg *conf.Data,") {
		t.Errorf("wire.go signature not extended after install:\n%s", wire)
	}
	metadata, err := os.ReadFile(filepath.Join(root, "kratos-kit.toml"))
	if err != nil {
		t.Fatalf("read metadata: %v", err)
	}
	if !strings.Contains(string(metadata), "name = \"postgres\"") {
		t.Errorf("metadata lacks the postgres entry after install:\n%s", metadata)
	}
}

// TestComponentAddRejectsWrongLayer proves the command refuses a component
// whose layers exclude the app's layer, without writing.
func TestComponentAddRejectsWrongLayer(t *testing.T) {
	root := newTestProject(t, "github.com/example/demo-project")
	if _, stderr, code := run(t, "new", "demo", "--interface"); code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	stdout, stderr, code := runWithCatalog(t, &fakeToolRunner{t: t}, &component.EmbeddedCatalog{},
		"component", "add", "demo", "postgres")
	if code == 0 {
		t.Fatalf("component add into interface app exit code = 0, want failure; stdout:\n%s", stdout)
	}
	if !strings.Contains(stderr, "does not allow the interface layer") {
		t.Errorf("stderr lacks the layer refusal:\n%s", stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "app", "interface", "demo", "data", "postgres.go")); err == nil {
		t.Errorf("layer-refused install wrote component files")
	}
}

// TestComponentAddDryRun proves --dry-run prints the plan and writes nothing.
func TestComponentAddDryRun(t *testing.T) {
	root := newTestProject(t, "github.com/example/demo-project")
	if _, stderr, code := run(t, "new", "demo", "--service"); code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	stdout, _, code := runWithCatalog(t, &fakeToolRunner{t: t}, &component.EmbeddedCatalog{},
		"component", "add", "demo", "postgres", "--dry-run")
	if code != 0 {
		t.Fatalf("dry run exit code = %d, want 0; stdout:\n%s", code, stdout)
	}
	for _, want := range []string{"dry run for app demo (service)", "component postgres", "write internal/data/postgres.go"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("dry run plan lacks %q:\n%s", want, stdout)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "app", "service", "demo", "data", "postgres.go")); err == nil {
		t.Errorf("dry run wrote component files")
	}
}

// TestComponentAddIdempotent proves repeated installs change nothing.
func TestComponentAddIdempotent(t *testing.T) {
	root := newTestProject(t, "github.com/example/demo-project")
	if _, stderr, code := run(t, "new", "demo", "--service"); code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	if _, _, code := runWithCatalog(t, &fakeToolRunner{t: t}, &component.EmbeddedCatalog{},
		"component", "add", "demo", "postgres"); code != 0 {
		t.Fatalf("first install failed")
	}
	if _, _, code := runWithCatalog(t, &fakeToolRunner{t: t}, &component.EmbeddedCatalog{},
		"component", "add", "demo", "postgres"); code != 0 {
		t.Fatalf("second install failed")
	}
	metadata, err := os.ReadFile(filepath.Join(root, "kratos-kit.toml"))
	if err != nil {
		t.Fatalf("read metadata: %v", err)
	}
	if strings.Count(string(metadata), "name = \"postgres\"") != 1 {
		t.Errorf("repeated install duplicated the metadata entry:\n%s", metadata)
	}
}
