package list_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/command/app/internal/apptest"
	"github.com/dxinli/kratos-kit/internal/component"
)

// fakeAppCatalog is a component.Catalog backed by a fixed name set, so app
// list tests control which components --check considers known.
type fakeAppCatalog struct {
	known map[string]bool
}

func (f fakeAppCatalog) Components() []string {
	var names []string
	for name := range f.known {
		if f.known[name] {
			names = append(names, name)
		}
	}
	return names
}

func (f fakeAppCatalog) Known(name string) (bool, error) {
	return f.known[name], nil
}

func (f fakeAppCatalog) Open(name string) (fs.FS, error) {
	return nil, fs.ErrNotExist
}

func (f fakeAppCatalog) Manifest(name string) (component.Manifest, error) {
	if f.known[name] && name == "postgres" {
		return component.Manifest{
			Name: "postgres",
			Files: []component.File{
				{Dst: "internal/data/postgres.go"},
			},
			ProtoFiles: []component.ProtoFile{
				{Dst: "internal/conf/conf_postgres.proto"},
			},
			Seams: []component.Seam{
				{Target: "internal/data/data.go", Marker: "data-fields"},
			},
		}, nil
	}
	return component.Manifest{}, fs.ErrNotExist
}

// registryFixture is a project with metadata and a service app.
func registryFixture(t *testing.T) string {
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
`)
	apptest.WriteFile(t, root, "app/service/fulfillment/main.go", "package main\n")
	return root
}

func TestListTableOutput(t *testing.T) {
	registryFixture(t)
	stdout, _, code := apptest.RunWith(t, &apptest.FakeToolRunner{T: t}, "list")
	if code != 0 {
		t.Fatalf("app list exit code = %d, want 0; stdout:\n%s", code, stdout)
	}
	for _, want := range []string{"NAME", "LAYER", "PORT", "COMPONENTS", "PATH",
		"fulfillment", "service", "9004", "postgres", "app/service/fulfillment"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("app list table missing %q:\n%s", want, stdout)
		}
	}
}

func TestListJSONOutput(t *testing.T) {
	registryFixture(t)
	stdout, _, code := apptest.RunWith(t, &apptest.FakeToolRunner{T: t}, "list", "--json")
	if code != 0 {
		t.Fatalf("app list --json exit code = %d, want 0; stdout:\n%s", code, stdout)
	}
	var apps []struct {
		Name       string `json:"name"`
		Layer      string `json:"layer"`
		Port       int    `json:"port"`
		Image      string `json:"image"`
		Components []struct {
			Name   string `json:"name"`
			Source string `json:"source"`
		} `json:"components"`
		Path string `json:"path"`
	}
	if err := json.Unmarshal([]byte(stdout), &apps); err != nil {
		t.Fatalf("decode JSON: %v; stdout:\n%s", err, stdout)
	}
	if len(apps) != 1 {
		t.Fatalf("apps = %d, want 1", len(apps))
	}
	app := apps[0]
	if app.Name != "fulfillment" || app.Layer != "service" || app.Port != 9004 || app.Image != "xianke/fulfillment" || app.Path != "app/service/fulfillment" {
		t.Errorf("app = %#v", app)
	}
	if len(app.Components) != 1 || app.Components[0].Name != "postgres" || app.Components[0].Source != "embedded" {
		t.Errorf("components = %#v", app.Components)
	}
}

func TestListJSONStableShapeWithoutComponents(t *testing.T) {
	root := apptest.NewTestProject(t, "example.com/xianke")
	apptest.WriteFile(t, root, "app/service/solo/main.go", "package main\n")
	apptest.WriteFile(t, root, "kratos-kit.toml", `schema = 1

[project]
name = "xianke"

[[app]]
name = "solo"
layer = "service"
port = 9000
image = "xianke/solo"
`)
	stdout, _, code := apptest.RunWith(t, &apptest.FakeToolRunner{T: t}, "list", "--json")
	if code != 0 {
		t.Fatalf("app list --json exit code = %d, want 0", code)
	}
	if !strings.Contains(stdout, `"components": []`) {
		t.Errorf("components must always be present, empty included:\n%s", stdout)
	}
}

func TestListRequiresMetadata(t *testing.T) {
	// A bare project without the registry app list must refuse to guess at.
	root := t.TempDir()
	apptest.WriteFile(t, root, "go.mod", "module example.com/xianke\n\ngo 1.27.4\n")
	t.Chdir(root)

	_, stderr, code := apptest.RunWith(t, &apptest.FakeToolRunner{T: t}, "list")
	if code == 0 {
		t.Fatal("app list without metadata succeeded, want an error")
	}
	if !strings.Contains(stderr, "project init") {
		t.Errorf("stderr = %q, want a project init hint", stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "kratos-kit.toml")); err == nil {
		t.Fatal("app list created metadata itself")
	}
}

func TestListCheckPassesWhenRegistryAgrees(t *testing.T) {
	registryFixture2(t)
	catalog := fakeAppCatalog{}
	stdout, _, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, catalog, "list", "--check")
	if code != 0 {
		t.Fatalf("app list --check exit code = %d, want 0; stdout:\n%s", code, stdout)
	}
	// --check reports agreement on stderr and prints nothing on stdout.
	if stdout != "" {
		t.Errorf("app list --check printed apps to stdout:\n%s", stdout)
	}
}

func TestListCheckFailsOnMissingAppDir(t *testing.T) {
	root := registryFixture(t)
	_ = os.RemoveAll(filepath.Join(root, "app", "service", "fulfillment"))
	_, stderr, code := apptest.RunWith(t, &apptest.FakeToolRunner{T: t}, "list", "--check")
	if code == 0 {
		t.Fatal("app list --check passed with a missing app directory")
	}
	if !strings.Contains(stderr, "missing") {
		t.Errorf("stderr = %q, want a missing-directory drift", stderr)
	}
}

func TestListCheckFailsOnUnregisteredDir(t *testing.T) {
	registryFixture(t)
	root := registryFixture2(t)
	apptest.WriteFile(t, root, "app/service/guest/main.go", "package main\n")
	_, stderr, code := apptest.RunWith(t, &apptest.FakeToolRunner{T: t}, "list", "--check")
	if code == 0 {
		t.Fatal("app list --check passed with an unregistered app directory")
	}
	if !strings.Contains(stderr, "guest") {
		t.Errorf("stderr = %q, want the unregistered directory mentioned", stderr)
	}
}

func TestListCheckFailsOnUnknownComponent(t *testing.T) {
	registryFixture(t)
	catalog := fakeAppCatalog{known: map[string]bool{}} // catalog knows nothing
	_, stderr, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, catalog, "list", "--check")
	if code == 0 {
		t.Fatal("app list --check passed with an unknown component")
	}
	if !strings.Contains(stderr, "unknown") {
		t.Errorf("stderr = %q, want an unknown-component drift", stderr)
	}
}

func TestListCheckFailsOnMissingComponentFiles(t *testing.T) {
	registryFixture(t)
	catalog := fakeAppCatalog{known: map[string]bool{"postgres": true}}
	// The registry claims postgres, but the file system has no data/postgres.go
	// and no assembly seams.
	_, stderr, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, catalog, "list", "--check")
	if code == 0 {
		t.Fatal("app list --check passed with missing component files")
	}
	if !strings.Contains(stderr, "postgres") {
		t.Errorf("stderr = %q, want the missing component mentioned", stderr)
	}
}

// TestListCheckFailsOnUnregisteredComponentFiles covers the reverse drift: a
// deleted [[app.component]] entry leaves the component files on disk, so the
// install still builds but gen data no longer sees the component. --check
// reports it and names the explicit --adopt recovery.
func TestListCheckFailsOnUnregisteredComponentFiles(t *testing.T) {
	root := registryFixture2(t)
	apptest.WriteFile(t, root, "app/service/fulfillment/internal/conf/conf_postgres.proto", "syntax = \"proto3\";\n")
	catalog := fakeAppCatalog{known: map[string]bool{"postgres": true}}

	_, stderr, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, catalog, "list", "--check")
	if code == 0 {
		t.Fatal("app list --check passed with unregistered component files")
	}
	for _, want := range []string{"postgres", "not recorded", "--adopt"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr = %q, want %q", stderr, want)
		}
	}
}

func TestListCheckIgnoresPortAndImageDrift(t *testing.T) {
	root := registryFixture2(t)
	// config.yaml and the Compose fragment disagree with the registry on
	// port/image values; that is not structural drift.
	apptest.WriteFile(t, root, "app/service/fulfillment/configs/config.yaml", "server:\n  grpc:\n    address: \"127.0.0.1:1234\"\n")
	apptest.WriteFile(t, root, "deploy/compose/services/fulfillment.yml", "image: something/else\n")
	if _, _, code := apptest.RunWith(t, &apptest.FakeToolRunner{T: t}, "list", "--check"); code != 0 {
		t.Fatal("app list --check failed on port/image value drift, want it ignored")
	}
}

// TestListCheckDerivesFromManifest proves the check follows each component
// manifest: a fully installed project agrees, then a missing manifest file and
// a missing manifest seam each drift. The embedded catalog is the authority,
// so no hardcoded component file list is involved.
func TestListCheckDerivesFromManifest(t *testing.T) {
	t.Run("fully installed agrees", func(t *testing.T) {
		apptest.NewTestProject(t, "github.com/example/demo-project")
		if _, stderr, code := apptest.Run(t, "new", "demo", "--service"); code != 0 {
			t.Fatalf("app new exit code = %d; stderr:\n%s", code, stderr)
		}
		if _, stderr, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t, WriteArtifacts: true}, &component.EmbeddedCatalog{}, "component", "add", "demo", "postgres"); code != 0 {
			t.Fatalf("component add exit code = %d; stderr:\n%s", code, stderr)
		}
		stdout, stderr, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, &component.EmbeddedCatalog{}, "list", "--check")
		if code != 0 {
			t.Fatalf("app list --check = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
	})

	t.Run("missing manifest file drifts", func(t *testing.T) {
		root := apptest.NewTestProject(t, "github.com/example/demo-project")
		if _, stderr, code := apptest.Run(t, "new", "demo", "--service"); code != 0 {
			t.Fatalf("app new exit code = %d; stderr:\n%s", code, stderr)
		}
		if _, stderr, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t, WriteArtifacts: true}, &component.EmbeddedCatalog{}, "component", "add", "demo", "postgres"); code != 0 {
			t.Fatalf("component add exit code = %d; stderr:\n%s", code, stderr)
		}
		if err := os.Remove(filepath.Join(root, "app", "service", "demo", "internal", "data", "postgres.go")); err != nil {
			t.Fatalf("remove postgres.go: %v", err)
		}
		_, stderr, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, &component.EmbeddedCatalog{}, "list", "--check")
		if code == 0 {
			t.Fatal("app list --check passed with a missing manifest file")
		}
		if !strings.Contains(stderr, "postgres.go") {
			t.Errorf("stderr lacks the missing file:\n%s", stderr)
		}
	})

	t.Run("missing project dev fragment drifts", func(t *testing.T) {
		root := apptest.NewTestProject(t, "github.com/example/demo-project")
		if _, stderr, code := apptest.Run(t, "new", "demo", "--service"); code != 0 {
			t.Fatalf("app new exit code = %d; stderr:\n%s", code, stderr)
		}
		if _, stderr, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t, WriteArtifacts: true}, &component.EmbeddedCatalog{}, "component", "add", "demo", "postgres"); code != 0 {
			t.Fatalf("component add exit code = %d; stderr:\n%s", code, stderr)
		}
		if err := os.Remove(filepath.Join(root, "deploy", "compose", "dev", "postgres.yml")); err != nil {
			t.Fatalf("remove dev compose fragment: %v", err)
		}
		_, stderr, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, &component.EmbeddedCatalog{}, "list", "--check")
		if code == 0 {
			t.Fatal("app list --check passed with a missing project dev fragment")
		}
		if !strings.Contains(stderr, "deploy/compose/dev/postgres.yml") {
			t.Errorf("stderr lacks the missing dev fragment:\n%s", stderr)
		}
	})

	t.Run("missing manifest seam drifts", func(t *testing.T) {
		root := apptest.NewTestProject(t, "github.com/example/demo-project")
		if _, stderr, code := apptest.Run(t, "new", "demo", "--service"); code != 0 {
			t.Fatalf("app new exit code = %d; stderr:\n%s", code, stderr)
		}
		if _, stderr, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t, WriteArtifacts: true}, &component.EmbeddedCatalog{}, "component", "add", "demo", "postgres"); code != 0 {
			t.Fatalf("component add exit code = %d; stderr:\n%s", code, stderr)
		}
		dataPath := filepath.Join(root, "app", "service", "demo", "internal", "data", "data.go")
		data, err := os.ReadFile(dataPath)
		if err != nil {
			t.Fatalf("read data.go: %v", err)
		}
		edited := strings.Replace(string(data), "// kratos-kit:data-fields", "// marker removed", 1)
		if err := os.WriteFile(dataPath, []byte(edited), 0o644); err != nil {
			t.Fatalf("write data.go: %v", err)
		}
		_, stderr, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, &component.EmbeddedCatalog{}, "list", "--check")
		if code == 0 {
			t.Fatal("app list --check passed with a missing manifest seam")
		}
		if !strings.Contains(stderr, "kratos-kit:data-fields") {
			t.Errorf("stderr lacks the missing seam marker:\n%s", stderr)
		}
	})
}

// TestListCheckRocketMQConsumerDrift proves app list --check discovers a
// missing consumer stub/leaf file and a missing app lifecycle seam fragment
// for the real rocketmq component catalog entry.
func TestListCheckRocketMQConsumerDrift(t *testing.T) {
	installServiceRocketMQ := func(t *testing.T) string {
		t.Helper()
		root := apptest.NewTestProject(t, "github.com/example/demo-project")
		runner := &apptest.FakeToolRunner{T: t, WriteArtifacts: true}
		if _, stderr, code := apptest.RunWithCatalog(t, runner, &component.EmbeddedCatalog{}, "new", "demo", "--service"); code != 0 {
			t.Fatalf("app new exit code = %d; stderr:\n%s", code, stderr)
		}
		if _, stderr, code := apptest.RunWithCatalog(t, runner, &component.EmbeddedCatalog{}, "component", "add", "demo", "rocketmq"); code != 0 {
			t.Fatalf("component add exit code = %d; stderr:\n%s", code, stderr)
		}
		if _, stderr, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, &component.EmbeddedCatalog{}, "list", "--check"); code != 0 {
			t.Fatalf("app list --check after install = %d; stderr:\n%s", code, stderr)
		}
		return root
	}

	t.Run("missing consumer file drifts", func(t *testing.T) {
		root := installServiceRocketMQ(t)
		if err := os.Remove(filepath.Join(root, "app", "service", "demo", "internal", "data", "rocketmq.go")); err != nil {
			t.Fatalf("remove rocketmq.go: %v", err)
		}
		_, stderr, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, &component.EmbeddedCatalog{}, "list", "--check")
		if code == 0 {
			t.Fatal("app list --check passed with the missing consumer file")
		}
		if !strings.Contains(stderr, "rocketmq.go") {
			t.Errorf("stderr lacks the missing consumer file:\n%s", stderr)
		}
	})

	t.Run("missing consumer stub file drifts", func(t *testing.T) {
		root := installServiceRocketMQ(t)
		if err := os.Remove(filepath.Join(root, "app", "service", "demo", "internal", "data", "rocketmq_handlers.go")); err != nil {
			t.Fatalf("remove rocketmq_handlers.go: %v", err)
		}
		_, stderr, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, &component.EmbeddedCatalog{}, "list", "--check")
		if code == 0 {
			t.Fatal("app list --check passed with the missing subscription stub")
		}
		if !strings.Contains(stderr, "rocketmq_handlers.go") {
			t.Errorf("stderr lacks the missing subscription stub:\n%s", stderr)
		}
	})

	t.Run("missing consumer lifecycle seam drifts", func(t *testing.T) {
		root := installServiceRocketMQ(t)
		mainPath := filepath.Join(root, "app", "service", "demo", "cmd", "main.go")
		data, err := os.ReadFile(mainPath)
		if err != nil {
			t.Fatalf("read main.go: %v", err)
		}
		edited := strings.Replace(string(data), "\trocketmqConsumer,\n", "", 1)
		if edited == string(data) {
			t.Fatalf("main.go lacks the app-servers consumer line:\n%s", data)
		}
		if err := os.WriteFile(mainPath, []byte(edited), 0o644); err != nil {
			t.Fatalf("write main.go: %v", err)
		}
		_, stderr, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, &component.EmbeddedCatalog{}, "list", "--check")
		if code == 0 {
			t.Fatal("app list --check passed with the missing app-servers fragment")
		}
		if !strings.Contains(stderr, "kratos-kit:app-servers") {
			t.Errorf("stderr lacks the missing app-servers seam:\n%s", stderr)
		}
	})
}

func registryFixture2(t *testing.T) string {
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
`)
	apptest.WriteFile(t, root, "app/service/fulfillment/main.go", "package main\n")
	return root
}

// TestListCheckSkipsLegacyApps verifies a pre-component (v1) app registered
// through --adopt: it has none of the component-model files or seam markers,
// and --check must not report that as drift.
func TestListCheckSkipsLegacyApps(t *testing.T) {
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
`)
	apptest.WriteFile(t, root, "app/service/fulfillment/internal/conf/conf.proto", `syntax = "proto3";

package conf;

message Bootstrap {
  Data data = 2;
}

message Data {
  Database database = 1;
}

message Database {
  string driver = 1;
}
`)
	apptest.WriteFile(t, root, "app/service/fulfillment/configs/config.yaml", "data:\n  database:\n    driver: pgx\n")
	apptest.WriteFile(t, root, "app/service/fulfillment/internal/data/data.go", "package data\n\ntype Data struct{}\n")

	catalog := fakeAppCatalog{known: map[string]bool{"postgres": true}}
	stdout, stderr, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, catalog, "list", "--check")
	if code != 0 {
		t.Fatalf("app list --check on a legacy app = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if !strings.Contains(stdout+stderr, "agree") {
		t.Errorf("app list --check success message missing:\nstdout:\n%s\nstderr:\n%s", stdout, stderr)
	}
}

func TestListAdminAppPath(t *testing.T) {
	root := apptest.NewTestProject(t, "example.com/xianke")
	apptest.WriteFile(t, root, "app/admin/ops/main.go", "package main\n")
	apptest.WriteFile(t, root, "kratos-kit.toml", `schema = 1

[project]
name = "xianke"

[[app]]
name = "ops"
layer = "admin"
port = 9000
image = "xianke/ops"
`)
	stdout, _, code := apptest.RunWith(t, &apptest.FakeToolRunner{T: t}, "list")
	if code != 0 {
		t.Fatalf("app list exit code = %d, want 0", code)
	}
	for _, want := range []string{"ops", "admin", "app/admin/ops"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("app list table missing %q:\n%s", want, stdout)
		}
	}
	if _, stderr, code := apptest.RunWith(t, &apptest.FakeToolRunner{T: t}, "list", "--check"); code != 0 {
		t.Fatalf("app list --check exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	apptest.WriteFile(t, root, "app/admin/guest/main.go", "package main\n")
	_, stderr, code := apptest.RunWith(t, &apptest.FakeToolRunner{T: t}, "list", "--check")
	if code == 0 {
		t.Fatal("app list --check passed with an unregistered admin directory")
	}
	if !strings.Contains(stderr, "app/admin/guest") {
		t.Errorf("stderr = %q, want the unregistered admin directory named", stderr)
	}
}
