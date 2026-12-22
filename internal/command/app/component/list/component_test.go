package list_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/command/app/internal/apptest"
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
		{Name: "postgres", Category: "data", Layers: []string{"service", "admin"}, Description: "Postgres integration.", RulePacks: []string{"service-data"}},
		{Name: "sqlc", Category: "codegen", Layers: []string{"service", "admin"}, Requires: []string{"postgres"}, Generator: "data", Description: "sqlc data backend.", RulePacks: []string{"service-data"}},
		{Name: "redis", Category: "data", Layers: []string{"service", "admin", "interface"}, Description: "Redis integration.", RulePacks: []string{"service-data"}},
		{Name: "rocketmq", Category: "data", Layers: []string{"service", "admin"}, Description: "RocketMQ integration.", RulePacks: []string{"messaging"}},
		{Name: "grpc-client", Category: "client", Layers: []string{"interface"}, Description: "Downstream gRPC clients.", RulePacks: []string{"interface-client"}},
		{Name: "auth", Category: "contrib", Layers: []string{"service", "admin", "interface"}, Description: "JWT auth middleware."},
		{Name: "logging", Category: "contrib", Layers: []string{"service", "admin", "interface"}, Description: "Request logging middleware."},
		{Name: "tracing", Category: "contrib", Layers: []string{"service", "admin", "interface"}, Description: "OpenTelemetry tracing."},
	}
}

// registryWithComponents is a project whose service app records two
// components in its metadata.
func registryWithComponents(t *testing.T) string {
	t.Helper()
	root := apptest.NewTestProject(t, "example.com/xianke")
	apptest.WriteFile(t, root, "kratos-kit.toml", `schema = 1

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
	apptest.WriteFile(t, root, "app/service/fulfillment/main.go", "package main\n")
	return root
}

// TestComponentListAvailableTable pins the no-app mode: available components
// are listed from the catalog with category, layers, requires and generator.
func TestComponentListAvailableTable(t *testing.T) {
	registryWithComponents(t)
	stdout, _, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, manifestCatalog{manifests: v1Manifests()}, "component", "list")
	if code != 0 {
		t.Fatalf("app component list exit code = %d; stdout:\n%s", code, stdout)
	}
	for _, want := range []string{
		"NAME", "CATEGORY", "LAYERS", "REQUIRES", "GENERATOR", "RULE_PACKS",
		"postgres", "data", "service", "service-data",
		"redis", "service, admin, interface",
		"sqlc", "codegen", "postgres",
		"rocketmq", "messaging",
		"grpc-client", "client", "interface", "interface-client",
		"auth", "contrib",
		"logging", "tracing",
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
		{Name: "postgres", Category: "data", Layers: []string{"service", "admin"}, Description: "Postgres integration."},
	}
	stdout, _, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, manifestCatalog{manifests: manifests}, "component", "list")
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
	stdout, _, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, manifestCatalog{manifests: v1Manifests()}, "component", "list", "--json")
	if code != 0 {
		t.Fatalf("app component list --json exit code = %d; stdout:\n%s", code, stdout)
	}
	var comps []struct {
		Name        string   `json:"name"`
		Category    string   `json:"category"`
		Layers      []string `json:"layers"`
		Requires    []string `json:"requires"`
		Generator   string   `json:"generator"`
		RulePacks   []string `json:"rule_packs"`
		Description string   `json:"description"`
	}
	if err := json.Unmarshal([]byte(stdout), &comps); err != nil {
		t.Fatalf("decode JSON: %v; stdout:\n%s", err, stdout)
	}
	if len(comps) != 8 {
		t.Fatalf("components = %d, want 8", len(comps))
	}
	if comps[0].Name != "auth" || comps[0].Category != "contrib" {
		t.Errorf("first = %#v, want sorted auth", comps[0])
	}
	byName := map[string]struct {
		category  string
		layers    []string
		requires  []string
		generator string
		rulePacks []string
	}{}
	for _, c := range comps {
		byName[c.Name] = struct {
			category  string
			layers    []string
			requires  []string
			generator string
			rulePacks []string
		}{c.Category, c.Layers, c.Requires, c.Generator, c.RulePacks}
	}
	if byName["postgres"].category != "data" || !reflect.DeepEqual(byName["postgres"].layers, []string{"service", "admin"}) {
		t.Errorf("postgres = %#v", byName["postgres"])
	}
	if !reflect.DeepEqual(byName["postgres"].rulePacks, []string{"service-data"}) {
		t.Errorf("postgres rule_packs = %#v", byName["postgres"].rulePacks)
	}
	if byName["sqlc"].generator != "data" || !reflect.DeepEqual(byName["sqlc"].requires, []string{"postgres"}) {
		t.Errorf("sqlc = %#v", byName["sqlc"])
	}
	if byName["redis"].category != "data" || !reflect.DeepEqual(byName["redis"].layers, []string{"service", "admin", "interface"}) {
		t.Errorf("redis = %#v", byName["redis"])
	}
	if byName["rocketmq"].rulePacks[0] != "messaging" {
		t.Errorf("rocketmq rule_packs = %#v", byName["rocketmq"].rulePacks)
	}
	if byName["grpc-client"].category != "client" || byName["grpc-client"].rulePacks[0] != "interface-client" {
		t.Errorf("grpc-client = %#v", byName["grpc-client"])
	}
	if byName["auth"].rulePacks == nil || len(byName["auth"].rulePacks) != 0 {
		t.Errorf("auth rule_packs = %#v, want []", byName["auth"].rulePacks)
	}
	// The generator and rule_packs fields are always present in every element;
	// rule_packs is an empty array when the component declares none.
	var rawComps []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stdout), &rawComps); err != nil {
		t.Fatalf("decode raw JSON: %v", err)
	}
	for _, raw := range rawComps {
		if _, ok := raw["generator"]; !ok {
			t.Errorf("JSON element %v has no generator field, want it always present", raw)
		}
		if _, ok := raw["rule_packs"]; !ok {
			t.Errorf("JSON element %v has no rule_packs field, want it always present", raw)
		}
	}
}

// TestComponentListInstalledTable pins the with-app mode: the app's recorded
// components are listed with their source and status.
func TestComponentListInstalledTable(t *testing.T) {
	registryWithComponents(t)
	stdout, _, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, manifestCatalog{manifests: v1Manifests()}, "component", "list", "fulfillment")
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
	stdout, _, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, manifestCatalog{manifests: v1Manifests()}, "component", "list", "fulfillment", "--json")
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
	apptest.WriteFile(t, root, "kratos-kit.toml", strings.Replace(writeManifest(t, root), "postgres", "mysql", 1))
	_, stderr, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, manifestCatalog{manifests: v1Manifests()}, "component", "list", "fulfillment")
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
	_, stderr, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, manifestCatalog{manifests: v1Manifests()}, "component", "list", "guest")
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
	apptest.WriteFile(t, root, "go.mod", "module example.com/xianke\n\ngo 1.27.4\n")
	t.Chdir(root)
	_, stderr, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, manifestCatalog{manifests: v1Manifests()}, "component", "list", "fulfillment")
	if code == 0 {
		t.Fatal("app component list without metadata succeeded, want an error")
	}
	if !strings.Contains(stderr, "project init") {
		t.Errorf("stderr = %q, want a project init hint", stderr)
	}
	if _, err := os.Stat(filepath.Join(apptest.MustGetwd(t), "kratos-kit.toml")); err == nil {
		t.Fatal("app component list created metadata itself")
	}
}

// TestComponentListAvailableNeedsNoProject proves the no-app catalog query is a
// pure read that works before any project exists and without metadata.
func TestComponentListAvailableNeedsNoProject(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	stdout, stderr, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, manifestCatalog{manifests: v1Manifests()}, "component", "list", "--json")
	if code != 0 {
		t.Fatalf("app component list outside project exit = %d; stderr:\n%s", code, stderr)
	}
	var comps []struct {
		Name      string   `json:"name"`
		RulePacks []string `json:"rule_packs"`
	}
	if err := json.Unmarshal([]byte(stdout), &comps); err != nil {
		t.Fatalf("decode JSON: %v; stdout:\n%s", err, stdout)
	}
	if len(comps) != len(v1Manifests()) {
		t.Errorf("components = %d, want %d", len(comps), len(v1Manifests()))
	}
	if _, err := os.Stat(filepath.Join(root, "kratos-kit.toml")); !os.IsNotExist(err) {
		t.Errorf("component list created metadata")
	}
}
