package install

import (
	"strings"
	"testing"
)

// TestCompositionServiceDataComponents proves the additive seam contract: two
// data components on one service app compose instead of overwriting each
// other, in either install order, and re-installing changes nothing.
func TestCompositionServiceDataComponents(t *testing.T) {
	orders := [][]string{
		{"postgres", "redis"},
		{"redis", "postgres"},
	}
	for _, order := range orders {
		t.Run(strings.Join(order, "-then-"), func(t *testing.T) {
			root := newFixtureApp(t, "fulfillment")
			if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, order...)); err != nil {
				t.Fatalf("install %v: %v", order, err)
			}
			assertComposedServiceData(t, root)

			// A third run of both components is a no-op and byte-identical.
			before := treeSnapshot(t, root)
			runner := &recordingRunner{t: t}
			if err := Run(installOptions(root, "fulfillment", runner, order...)); err != nil {
				t.Fatalf("reinstall %v: %v", order, err)
			}
			if after := treeSnapshot(t, root); before != after {
				t.Errorf("reinstall changed the tree:\n%s\n--\n%s", before, after)
			}
			if len(runner.steps) != 0 {
				t.Errorf("reinstall ran tool steps though nothing changed: %v", runner.steps)
			}

			// Installing the missing component later still composes.
			other := "redis"
			if order[0] == "redis" {
				other = "postgres"
			}
			if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, other)); err != nil {
				t.Fatalf("install %s after %v: %v", other, order, err)
			}
			assertComposedServiceData(t, root)
		})
	}
}

// assertComposedServiceData checks both components' fragments are present
// exactly once in the shared files, and that every touched Go file is valid
// gofmt output (the writer formats before writing, so a failed format aborts
// the install).
func assertComposedServiceData(t *testing.T, root string) {
	t.Helper()
	data := mustRead(t, root, "app/service/fulfillment/internal/data/data.go")
	for _, want := range []string{
		"db *pgxpool.Pool",
		"rdb *redis.Client",
		"dataCfg *conf.Data,",
		"if dataCfg.Database != nil && dataCfg.Database.Source != \"\" {",
		"if dataCfg.Redis != nil && dataCfg.Redis.Addr != \"\" {",
		"d.db.Close()",
		"_ = d.rdb.Close()",
	} {
		if got := countNormalized(data, want); got != 1 {
			t.Errorf("data.go has %q %d times, want exactly 1:\n%s", want, got, data)
		}
	}

	wire := mustRead(t, root, "app/service/fulfillment/cmd/wire.go")
	for _, want := range []string{"dataCfg *conf.Data,", "cfg *conf.Server"} {
		if got := countNormalized(wire, want); got != 1 {
			t.Errorf("wire.go has %q %d times, want exactly 1:\n%s", want, got, wire)
		}
	}
	main := mustRead(t, root, "app/service/fulfillment/cmd/main.go")
	if got := countNormalized(main, "bc.Data,"); got != 1 {
		t.Errorf("main.go passes bc.Data %d times, want exactly 1:\n%s", got, main)
	}
	shared := mustRead(t, root, "app/service/fulfillment/internal/conf/conf.proto")
	for _, want := range []string{
		"conf_postgres.proto",
		"conf_redis.proto",
		"Database database = 1",
		"Redis redis = 2",
	} {
		if got := countNormalized(shared, want); got != 1 {
			t.Errorf("conf.proto has %q %d times, want exactly 1:\n%s", want, got, shared)
		}
	}
	config := mustRead(t, root, "app/service/fulfillment/configs/config.yaml")
	for _, want := range []string{
		"database:",
		"redis:",
		"FULFILLMENT_DATA_DATABASE_SOURCE",
		"FULFILLMENT_DATA_REDIS_ADDR",
		`"${DATA_DATABASE_SOURCE:}"`,
		`"${DATA_REDIS_ADDR:127.0.0.1:6379}"`,
	} {
		if got := countNormalized(config, want); got != 1 {
			t.Errorf("config.yaml has %q %d times, want exactly 1:\n%s", want, got, config)
		}
	}
	recorded := mustRead(t, root, "kratos-kit.toml")
	for _, want := range []string{`name = "postgres"`, `name = "redis"`} {
		if got := countNormalized(recorded, want); got != 1 {
			t.Errorf("metadata has %q %d times, want exactly 1:\n%s", want, got, recorded)
		}
	}
}

// TestCompositionInterfaceClientsAndData proves the interface layer composes
// redis (data root) and grpc-client (clients root) in either order, keeps the
// data-downstreams marker inside Data for a later gen data --downstream, and
// stays idempotent.
func TestCompositionInterfaceClientsAndData(t *testing.T) {
	orders := [][]string{
		{"redis", "grpc-client"},
		{"grpc-client", "redis"},
	}
	for _, order := range orders {
		t.Run(strings.Join(order, "-then-"), func(t *testing.T) {
			root := newFixtureInterfaceApp(t, "staff")
			if err := Run(installOptions(root, "staff", &recordingRunner{t: t}, order...)); err != nil {
				t.Fatalf("install %v: %v", order, err)
			}
			assertComposedInterfaceData(t, root)

			before := treeSnapshot(t, root)
			runner := &recordingRunner{t: t}
			if err := Run(installOptions(root, "staff", runner, order...)); err != nil {
				t.Fatalf("reinstall %v: %v", order, err)
			}
			if after := treeSnapshot(t, root); before != after {
				t.Errorf("reinstall changed the tree:\n%s\n--\n%s", before, after)
			}
			if len(runner.steps) != 0 {
				t.Errorf("reinstall ran tool steps though nothing changed: %v", runner.steps)
			}
		})
	}
}

func assertComposedInterfaceData(t *testing.T, root string) {
	t.Helper()
	data := mustRead(t, root, "app/interface/staff/internal/data/data.go")
	for _, want := range []string{
		"rdb *redis.Client",
		"// kratos-kit:data-downstreams",
		"dataCfg *conf.Data,",
		"clientsCfg *conf.Clients,",
	} {
		if got := countNormalized(data, want); got != 1 {
			t.Errorf("data.go has %q %d times, want exactly 1:\n%s", want, got, data)
		}
	}
	wire := mustRead(t, root, "app/interface/staff/cmd/wire.go")
	for _, want := range []string{"dataCfg *conf.Data,", "clientsCfg *conf.Clients,"} {
		if got := countNormalized(wire, want); got != 1 {
			t.Errorf("wire.go has %q %d times, want exactly 1:\n%s", want, got, wire)
		}
	}
	main := mustRead(t, root, "app/interface/staff/cmd/main.go")
	for _, want := range []string{"bc.Data,", "bc.Clients,"} {
		if got := countNormalized(main, want); got != 1 {
			t.Errorf("main.go has %q %d times, want exactly 1:\n%s", want, got, main)
		}
	}
	shared := mustRead(t, root, "app/interface/staff/internal/conf/conf.proto")
	for _, want := range []string{"conf_redis.proto", "conf_grpc_client.proto", "Redis redis = 2", "Clients clients = 3"} {
		if got := countNormalized(shared, want); got != 1 {
			t.Errorf("conf.proto has %q %d times, want exactly 1:\n%s", want, got, shared)
		}
	}
	if strings.Contains(data, "map[string]*grpc.ClientConn") {
		t.Errorf("data.go holds a connection map; adapters own their connections:\n%s", data)
	}
	config := mustRead(t, root, "app/interface/staff/configs/config.yaml")
	for _, want := range []string{
		"data:",
		"clients: {}  # kratos-kit:config-data",
		"STAFF_DATA_REDIS_ADDR",
		`"${DATA_REDIS_ADDR:127.0.0.1:6379}"`,
	} {
		if got := countNormalized(config, want); got != 1 {
			t.Errorf("config.yaml has %q %d times, want exactly 1:\n%s", want, got, config)
		}
	}
}

// countNormalized counts occurrences of want in content with every line
// whitespace-normalized, so gofmt column alignment does not hide a match.
func countNormalized(content, want string) int {
	return strings.Count(normalizeContent(content), normalizeContent(want))
}

// normalizeContent trims and collapses the whitespace of every line.
func normalizeContent(content string) string {
	var lines []string
	for _, line := range strings.Split(content, "\n") {
		lines = append(lines, normalizeLine(line))
	}
	return strings.Join(lines, "\n")
}

// TestGenDataShapeSurvivesComponentInstall proves the providers marker keeps
// its additive shape after a data component install, so gen data can append a
// Repo constructor and a later component install still composes.
func TestGenDataShapeSurvivesComponentInstall(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres", "sqlc")); err != nil {
		t.Fatalf("install postgres sqlc: %v", err)
	}
	data := mustRead(t, root, "app/service/fulfillment/internal/data/data.go")
	for _, want := range []string{
		"var ProviderSet = wire.NewSet(",
		"NewData,",
		"// kratos-kit:providers",
	} {
		if !strings.Contains(data, want) {
			t.Errorf("data.go lost the providers seam %q:\n%s", want, data)
		}
	}
	// Simulate gen data's additive ProviderSet entry at the marker.
	patched := strings.Replace(data, "\t// kratos-kit:providers", "\t// kratos-kit:providers\n\tNewStoreRepo,", 1)
	writeFixtureFile(t, root, "app/service/fulfillment/internal/data/data.go", patched)

	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "redis")); err != nil {
		t.Fatalf("install redis after gen-data-shaped data.go: %v", err)
	}
	data = mustRead(t, root, "app/service/fulfillment/internal/data/data.go")
	for _, want := range []string{"NewStoreRepo,", "rdb *redis.Client", "// kratos-kit:providers"} {
		if !strings.Contains(data, want) {
			t.Errorf("data.go lacks %q after redis install:\n%s", want, data)
		}
	}
}
