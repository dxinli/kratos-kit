package data

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestGenDataDownstreamGeneratesAdapter proves the happy path: gen data with
// --downstream adds the strongly typed Clients field, the endpoint config, the
// downstream adapter with typed client and Repo, the biz view, and the wire
// providers, then regenerates conf and wire.
func TestGenDataDownstreamGeneratesAdapter(t *testing.T) {
	root := newDownstreamProject(t)
	appDir := filepath.Join(root, genFixtureAppDir())

	stdout, stderr, code := run(t, "data", staffApp, "--downstream", "fulfillment.StoreService")
	if code != 0 {
		t.Fatalf("gen data exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}

	// Clients message gains the typed downstream message and field.
	clients := mustRead2(t, filepath.Join(appDir, "internal", "conf", "conf_grpc_client.proto"))
	for _, want := range []string{
		"message Fulfillment {",
		"string endpoint = 1 [(buf.validate.field).string.min_len = 1];",
		"Fulfillment fulfillment = 1 [(buf.validate.field).required = true];",
	} {
		assertContains2(t, clients, want)
	}

	// config.yaml gains the endpoint under the clients root key, keyed by
	// downstream app with an env-overridable placeholder.
	config := mustRead2(t, filepath.Join(appDir, "configs", "config.yaml"))
	for _, want := range []string{
		"clients:",
		"fulfillment:",
		"endpoint: \"${CLIENTS_FULFILLMENT_ENDPOINT:127.0.0.1:9000}\"",
	} {
		assertContains2(t, config, want)
	}

	// The data layer gains the downstream adapter: typed gRPC client, conn,
	// Repo methods and the wire providers entry.
	adapter := mustRead2(t, filepath.Join(appDir, "internal", "data", "fulfillment.go"))
	for _, want := range []string{
		"// Package data 的下游适配器：fulfillment.StoreService 的出站 gRPC client。",
		"type fulfillmentRepo struct {",
		"client v1.StoreServiceClient",
		"conn   *grpc.ClientConn",
		"func NewFulfillmentRepo(d *Data) biz.StoreRepo",
		"func newFulfillmentRepo(cfg *conf.Clients_Fulfillment) (*fulfillmentRepo, error)",
	} {
		assertContains2(t, adapter, want)
	}

	// biz/repo.go gains the view type and the downstream Repo interface.
	bizRepo := mustRead2(t, filepath.Join(appDir, "internal", "biz", "repo.go"))
	for _, want := range []string{
		"// Store 是 fulfillment.StoreService 的视图：适配器返回的领域结构。",
		"type Store struct {",
		"ExpectedResumeAt *time.Time",
		"BusinessStatus string",
		"type StoreRepo interface {",
		"GetStore(ctx context.Context, storeID string) (*Store, error)",
		`"time"`,
	} {
		assertContains2(t, bizRepo, want)
	}

	// The converter maps timestamps to *time.Time, enums to string, and
	// passes scalars through.
	for _, want := range []string{
		"out.StoreID = s.GetStoreId()",
		"if ts := s.GetExpectedResumeAt(); ts != nil {",
		"out.ExpectedResumeAt = &t",
		"out.BusinessStatus = s.GetBusinessStatus().String()",
	} {
		assertContains2(t, adapter, want)
	}

	// data.go assembles the adapter: field, init, close, providers.
	data := mustRead2(t, filepath.Join(appDir, "internal", "data", "data.go"))
	for _, want := range []string{
		"fulfillment *fulfillmentRepo",
		"fulfillment, err := newFulfillmentRepo(clientsCfg.Fulfillment)",
		"if d.fulfillment != nil {",
		"NewFulfillmentRepo,",
	} {
		assertContains2(t, data, want)
	}

}

// TestGenDataDownstreamIdempotent runs the same downstream twice and asserts
// the tree is byte-identical and only reads the files it owns.
func TestGenDataDownstreamIdempotent(t *testing.T) {
	root := newDownstreamProject(t)
	if _, _, code := run(t, "data", staffApp, "--downstream", "fulfillment.StoreService"); code != 0 {
		t.Fatalf("first run failed")
	}
	before := treeSnapshot2(t, root)
	if _, _, code := run(t, "data", staffApp, "--downstream", "fulfillment.StoreService"); code != 0 {
		t.Fatalf("second run failed")
	}
	if after := treeSnapshot2(t, root); before != after {
		t.Errorf("repeated --downstream changed the tree:\n%s\n--\n%s", before, after)
	}
}

// TestGenDataDownstreamRejectsWithoutGrpcClient proves the refusal: a
// downstream generation without the grpc-client component installed names
// the exact add command.
func TestGenDataDownstreamRejectsWithoutGrpcClient(t *testing.T) {
	root := newDownstreamProject(t)
	// Drop the grpc-client registration from the metadata.
	metaPath := filepath.Join(root, "kratos-kit.toml")
	meta := strings.Replace(mustRead2(t, metaPath), "\n[[app.component]]\nname = \"grpc-client\"\nsource = \"embedded\"\n", "", 1)
	writeGenTestFile(t, root, "kratos-kit.toml", meta)

	_, stderr, code := run(t, "data", staffApp, "--downstream", "fulfillment.StoreService")
	if code == 0 {
		t.Fatalf("gen data without grpc-client succeeded; want the add-command error")
	}
	want := "app component add " + staffApp + " grpc-client"
	if !strings.Contains(stderr, want) {
		t.Errorf("stderr = %q, want it to name %q", stderr, want)
	}
}

// TestGenDataNamesTheAdoptRecovery covers the refusal left by a deleted
// [[app.component]] entry: the files stay on disk, so the error points at
// app list --check and the explicit --adopt re-registration instead of
// claiming the component was never installed.
func TestGenDataNamesTheAdoptRecovery(t *testing.T) {
	t.Run("data generator", func(t *testing.T) {
		root := genFixtureApp(t)
		metaPath := filepath.Join(root, "kratos-kit.toml")
		meta := strings.Replace(genReadFile(t, metaPath), "\n[[app.component]]\nname = \"sqlc\"\nsource = \"embedded\"\n", "", 1)
		genWriteFile(t, root, "kratos-kit.toml", meta)

		_, stderr, code := runGenWith(t, &genFakeRunner{t: t}, root, "data", "fulfillment", "--all")
		if code == 0 {
			t.Fatal("gen data without the sqlc registration succeeded, want an error")
		}
		for _, want := range []string{"app list --check", "app component add fulfillment sqlc --adopt", "or install it with"} {
			if !strings.Contains(stderr, want) {
				t.Errorf("stderr = %q, want it to contain %q", stderr, want)
			}
		}
	})

	t.Run("postgres requires edge", func(t *testing.T) {
		root := genFixtureApp(t)
		metaPath := filepath.Join(root, "kratos-kit.toml")
		meta := strings.Replace(genReadFile(t, metaPath), "\n[[app.component]]\nname = \"postgres\"\nsource = \"embedded\"\n", "", 1)
		genWriteFile(t, root, "kratos-kit.toml", meta)

		_, stderr, code := runGenWith(t, &genFakeRunner{t: t}, root, "data", "fulfillment", "--all")
		if code == 0 {
			t.Fatal("gen data without the postgres registration succeeded, want an error")
		}
		for _, want := range []string{"app list --check", "app component add fulfillment postgres --adopt"} {
			if !strings.Contains(stderr, want) {
				t.Errorf("stderr = %q, want it to contain %q", stderr, want)
			}
		}
	})
}

// TestGenDataDownstreamRejectsServiceApp proves the layer refusal: a service
// app cannot generate downstream adapters.
func TestGenDataDownstreamRejectsServiceApp(t *testing.T) {
	root := newDownstreamProject(t)
	writeGenTestFile(t, root, "kratos-kit.toml", "schema = 1\n\n[project]\nname = \"demo\"\n\n[[app]]\nname = \"staff\"\nlayer = \"service\"\nport = 9004\nimage = \"demo/staff\"\n")
	_, stderr, code := run(t, "data", staffApp, "--downstream", "fulfillment.StoreService")
	if code == 0 {
		t.Fatalf("gen data downstream into a service app succeeded; want the layer refusal")
	}
	if !strings.Contains(stderr, "interface") {
		t.Errorf("stderr = %q, want an interface-layer refusal", stderr)
	}
}

// TestGenDataDryRunPrintsPlan proves --dry-run only prints the plan.
func TestGenDataDryRunPrintsPlan(t *testing.T) {
	root := newDownstreamProject(t)
	stdout, _, code := run(t, "data", staffApp, "--downstream", "fulfillment.StoreService", "--dry-run")
	if code != 0 {
		t.Fatalf("dry run exit code = %d", code)
	}
	for _, want := range []string{
		"data/fulfillment.go",
		"internal/biz/repo.go",
		"adapter",
		"repo",
	} {
		assertContains2(t, stdout, want)
	}
	if _, err := readOptional(filepath.Join(root, genFixtureAppDir(), "internal", "data", "fulfillment.go")); err == nil {
		t.Errorf("dry run wrote files")
	}
}

// TestGenDataCheckVerifiesInstalledState proves --check reads without writing
// and passes on an up-to-date downstream.
func TestGenDataCheckVerifiesInstalledState(t *testing.T) {
	newDownstreamProject(t)
	if _, _, code := run(t, "data", staffApp, "--downstream", "fulfillment.StoreService"); code != 0 {
		t.Fatalf("generate failed")
	}
	stdout, _, code := run(t, "data", staffApp, "--downstream", "fulfillment.StoreService", "--check")
	if code != 0 {
		t.Fatalf("check exit code = %d; stdout:\n%s", code, stdout)
	}
	assertContains2(t, stdout, "passed")
}

// TestGenDataDownstreamConfigStaysUnderClientsRoot proves the endpoint lands
// under clients even when the config also carries a data root with the same
// config-data marker (redis + grpc-client composition).
func TestGenDataDownstreamConfigStaysUnderClientsRoot(t *testing.T) {
	root := newDownstreamProject(t)
	writeGenTestFile(t, root, filepath.Join("app", "interface", staffApp, "configs", "config.yaml"), `server:
  http:
    network: tcp
    address: 0.0.0.0:8080
data:
  # kratos-kit:config-data
  redis:
    addr: 127.0.0.1:6379
clients:
  # kratos-kit:config-data
`)

	stdout, stderr, code := run(t, "data", staffApp, "--downstream", "fulfillment.StoreService")
	if code != 0 {
		t.Fatalf("gen data --downstream exit code = %d; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	config := mustRead2(t, filepath.Join(root, "app", "interface", staffApp, "configs", "config.yaml"))
	if !strings.Contains(config, "clients:\n  # kratos-kit:config-data\n  fulfillment:") {
		t.Errorf("endpoint is not under the clients root:\n%s", config)
	}
	if strings.Index(config, "fulfillment:") < strings.Index(config, "clients:") {
		t.Errorf("endpoint landed under the data root:\n%s", config)
	}
}
