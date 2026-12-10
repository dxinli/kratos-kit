package install

import (
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/tool"
)

// newFixtureInterfaceApp writes an interface application skeleton exactly
// like app new leaves it (markers, server-only config, metadata entry) and
// returns its project root.
func newFixtureInterfaceApp(t *testing.T, appName string) string {
	t.Helper()
	root := t.TempDir()
	writeFixtureFile(t, root, "go.mod", "module "+fixtureModule+"\n\ngo 1.27.4\n")
	writeFixtureFile(t, root, "app/interface/"+appName+"/cmd/wire.go", wireGoInterface)
	writeFixtureFile(t, root, "app/interface/"+appName+"/cmd/main.go", mainGoInterface)
	writeFixtureFile(t, root, "app/interface/"+appName+"/internal/data/data.go", dataGoInterface)
	writeFixtureFile(t, root, "app/interface/"+appName+"/internal/conf/conf.proto", confProtoInterface)
	writeFixtureFile(t, root, "app/interface/"+appName+"/internal/server/http.go", httpServer)
	writeFixtureFile(t, root, "app/interface/"+appName+"/configs/config.yaml", configYAMLInterface)
	rec := meta.Record{
		Schema:  1,
		Project: meta.Project{Name: "fixture"},
		Apps: []meta.App{{
			Name:  appName,
			Layer: "interface",
			Port:  8080,
			Image: "fixture/" + appName,
		}},
	}
	writeFixtureFile(t, root, meta.FileName, mustMarshal(t, rec))
	return root
}

// interfaceInstallOptions derives an Options for one install of components
// into a fixture interface app.
func interfaceInstallOptions(root, appName string, runner tool.ToolRunner, names ...string) Options {
	rec, err := meta.Load(meta.ProjectRoot(root))
	if err != nil {
		panic(err)
	}
	app := *rec.AppByName(appName)
	return Options{
		ProjectRoot: root,
		App:         app,
		Names:       names,
		Catalog:     &component.EmbeddedCatalog{},
		Runner:      runner,
		Stdout:      &strings.Builder{},
	}
}

// TestInstallGrpcClientIntoInterfaceApp installs grpc-client into a fresh
// interface app and asserts the whole write set: the Clients message, the
// Bootstrap field 3, the clients config root key, the data-layer wire params
// and metadata, in the documented tool step order.
func TestInstallGrpcClientIntoInterfaceApp(t *testing.T) {
	root := newFixtureInterfaceApp(t, "staff")
	runner := &recordingRunner{t: t}
	if err := Run(interfaceInstallOptions(root, "staff", runner, "grpc-client")); err != nil {
		t.Fatalf("install grpc-client: %v", err)
	}

	// Component-owned files.
	assertFileExists(t, root, "app/interface/staff/internal/data/grpc_client.go")
	gc := mustRead(t, root, "app/interface/staff/internal/conf/conf_grpc_client.proto")
	for _, want := range []string{
		"syntax = \"proto3\";",
		"package staff.conf.v1;",
		"message Clients {",
		"// kratos-kit:clients-fields",
	} {
		if !strings.Contains(gc, want) {
			t.Errorf("conf_grpc_client.proto lacks %q:\n%s", want, gc)
		}
	}

	// Shared conf.proto seams: import line and the Bootstrap field 3.
	shared := mustRead(t, root, "app/interface/staff/internal/conf/conf.proto")
	for _, want := range []string{
		"import \"app/interface/staff/internal/conf/conf_grpc_client.proto\";",
		"Clients clients = 3 [(buf.validate.field).required = true];",
	} {
		if !strings.Contains(shared, want) {
			t.Errorf("conf.proto lacks %q:\n%s", want, shared)
		}
	}

	// Assembly seams: data-layer client wiring, wire params, config clients.
	data := mustRead(t, root, "app/interface/staff/internal/data/data.go")
	for _, want := range []string{
		"type Data struct {",
		"func NewData(cfg *conf.Clients) (*Data, func(), error) {",
	} {
		if !strings.Contains(data, want) {
			t.Errorf("data.go lacks %q:\n%s", want, data)
		}
	}
	wire := mustRead(t, root, "app/interface/staff/cmd/wire.go")
	if !strings.Contains(wire, "func wireApp(*conf.Server, *conf.Clients, *slog.Logger)") {
		t.Errorf("wire.go signature unchanged:\n%s", wire)
	}
	main := mustRead(t, root, "app/interface/staff/cmd/main.go")
	if !strings.Contains(main, "wireApp(bc.Server, bc.Clients, logger)") {
		t.Errorf("main.go composition root unchanged:\n%s", main)
	}
	config := mustRead(t, root, "app/interface/staff/configs/config.yaml")
	if !strings.Contains(config, "clients:") {
		t.Errorf("config.yaml lacks the clients root key:\n%s", config)
	}

	// Metadata records the component, written last.
	recorded := mustRead(t, root, "kratos-kit.toml")
	if !strings.Contains(recorded, "name = \"grpc-client\"") {
		t.Errorf("metadata lacks the grpc-client entry:\n%s", recorded)
	}

	// Tool steps in the documented order.
	wantSteps := []string{"preflight", "conf", "tidy", "wire", "build"}
	if len(runner.steps) != len(wantSteps) {
		t.Fatalf("tool steps = %v, want %v", runner.steps, wantSteps)
	}
	for i, step := range wantSteps {
		if runner.steps[i] != step {
			t.Fatalf("tool steps = %v, want %v", runner.steps, wantSteps)
		}
	}
}

// TestInstallGrpcClientRejectsServiceLayer proves the layer restriction:
// grpc-client declares interface only, so a service app refuses it.
func TestInstallGrpcClientRejectsServiceLayer(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	runner := &recordingRunner{t: t}
	err := Run(interfaceInstallOptions(root, "fulfillment", runner, "grpc-client"))
	if err == nil || !strings.Contains(err.Error(), "does not allow the service layer") {
		t.Fatalf("install grpc-client into service app error = %v, want layer refusal", err)
	}
	if len(runner.steps) != 0 {
		t.Fatalf("tool steps ran despite layer refusal: %v", runner.steps)
	}
}

// TestInstallGrpcClientIdempotent installs twice and asserts the second run
// writes nothing and leaves the tree byte-identical, even though the
// component declares a co-located fragment (initialize after assign).
func TestInstallGrpcClientIdempotent(t *testing.T) {
	root := newFixtureInterfaceApp(t, "staff")
	if err := Run(interfaceInstallOptions(root, "staff", &recordingRunner{t: t}, "grpc-client")); err != nil {
		t.Fatalf("first install: %v", err)
	}
	before := treeSnapshot(t, root)
	runner := &recordingRunner{t: t}
	if err := Run(interfaceInstallOptions(root, "staff", runner, "grpc-client")); err != nil {
		t.Fatalf("second install: %v", err)
	}
	if after := treeSnapshot(t, root); before != after {
		t.Errorf("reinstall changed the tree:\n%s\n--\n%s", before, after)
	}
	if len(runner.steps) != 0 {
		t.Errorf("second install ran tool steps though nothing changed: %v", runner.steps)
	}
}
