package install

import (
	"strings"
	"testing"
)

// TestInstallGrpcClientIntoInterfaceApp installs grpc-client into a fresh
// interface app and asserts the whole write set: the Clients message, the
// Bootstrap field 3, the clients config root key, the data-layer wire params
// and metadata, in the documented tool step order.
func TestInstallGrpcClientIntoInterfaceApp(t *testing.T) {
	root := newFixtureInterfaceApp(t, "staff")
	runner := &recordingRunner{t: t}
	if err := Run(installOptions(root, "staff", runner, "grpc-client")); err != nil {
		t.Fatalf("install grpc-client: %v", err)
	}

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
		"// kratos-kit:data-downstreams",
		"clientsCfg *conf.Clients,",
		"if clientsCfg == nil {",
	} {
		if !strings.Contains(data, want) {
			t.Errorf("data.go lacks %q:\n%s", want, data)
		}
	}
	wire := mustRead(t, root, "app/interface/staff/cmd/wire.go")
	for _, want := range []string{"func wireApp(", "clientsCfg *conf.Clients,", "cfg *conf.Server"} {
		if !strings.Contains(wire, want) {
			t.Errorf("wire.go lacks %q:\n%s", want, wire)
		}
	}
	main := mustRead(t, root, "app/interface/staff/cmd/main.go")
	for _, want := range []string{"wireApp(", "bc.Clients,", "bc.Server, logger"} {
		if !strings.Contains(main, want) {
			t.Errorf("main.go lacks %q:\n%s", want, main)
		}
	}
	// A body-less clients root is written as a present empty mapping, not
	// YAML null, so the required Clients message exists at startup.
	config := mustRead(t, root, "app/interface/staff/configs/config.yaml")
	if !strings.Contains(config, "clients: {}") {
		t.Errorf("config.yaml lacks the empty clients mapping:\n%s", config)
	}
	if strings.Contains(data, "map[string]*grpc.ClientConn") {
		t.Errorf("data.go holds a connection map; adapters own their connections:\n%s", data)
	}
	assertMissing(t, root, "app/interface/staff/internal/data/grpc_client.go")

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
	err := Run(installOptions(root, "fulfillment", runner, "grpc-client"))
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
	if err := Run(installOptions(root, "staff", &recordingRunner{t: t}, "grpc-client")); err != nil {
		t.Fatalf("first install: %v", err)
	}
	before := treeSnapshot(t, root)
	runner := &recordingRunner{t: t}
	if err := Run(installOptions(root, "staff", runner, "grpc-client")); err != nil {
		t.Fatalf("second install: %v", err)
	}
	if after := treeSnapshot(t, root); before != after {
		t.Errorf("reinstall changed the tree:\n%s\n--\n%s", before, after)
	}
	if len(runner.steps) != 0 {
		t.Errorf("second install ran tool steps though nothing changed: %v", runner.steps)
	}
}
