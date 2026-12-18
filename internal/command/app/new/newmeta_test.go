package new_test

import (
	"path/filepath"
	"testing"

	"github.com/dxinli/kratos-kit/internal/command/app/internal/apptest"
	"github.com/dxinli/kratos-kit/internal/meta"
)

// TestNewGeneratesCoreOnlySkeleton pins the shrink of app new: both layers
// generate the five-layer Ping core with no data backend baked in — no
// Database message, no data config, no pgx, no migrations, no sqlc, no
// queries. The data layer stays a minimal marked seam.
func TestNewGeneratesCoreOnlySkeleton(t *testing.T) {
	for _, layer := range []string{layerService, layerAdmin, layerInterface} {
		t.Run(layer, func(t *testing.T) {
			root := apptest.NewTestProject(t, "github.com/example/demo-project")
			if _, stderr, code := apptest.Run(t, "new", "demo", "--"+layer); code != 0 {
				t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
			}
			appDir := "app/" + layer + "/demo"
			confDir := appDir + "/internal/conf"

			confProto := apptest.MustRead(t, filepath.Join(root, confDir, "conf.proto"))
			apptest.AssertContains(t, confProto, "Server server = 1")
			// app new writes no data config and no Data type: the app does not
			// know it needs a data backend. The Data message and the Data
			// data = 2 field arrive on demand with the first data component.
			apptest.AssertNotContains(t, confProto, "Data data = 2")
			apptest.AssertNotContains(t, confProto, "message Data")
			apptest.AssertNotContains(t, confProto, "conf-fields")
			apptest.AssertContains(t, confProto, "// kratos-kit:bootstrap-data")
			apptest.AssertContains(t, confProto, "// kratos-kit:conf-messages")
			apptest.AssertContains(t, confProto, "// kratos-kit:conf-imports")
			apptest.AssertNotContains(t, confProto, "Database")
			apptest.AssertNotContains(t, confProto, "driver")
			apptest.AssertNotContains(t, confProto, "max_open_conns")

			config := apptest.MustRead(t, filepath.Join(root, appDir, "configs", "config.yaml"))
			apptest.AssertContains(t, config, "server:")
			apptest.AssertNotContains(t, config, "data:")
			apptest.AssertNotContains(t, config, "database")
			apptest.AssertNotContains(t, config, "pgx")

			helpers := apptest.MustRead(t, filepath.Join(root, confDir, "helpers.go"))
			apptest.AssertNotContains(t, helpers, "ConnLifetime")
			apptest.AssertNotContains(t, helpers, "Database")

			data := apptest.MustRead(t, filepath.Join(root, appDir, "internal", "data", "data.go"))
			for _, marker := range []string{
				"// kratos-kit:data-fields",
				"// kratos-kit:data-params",
				"// kratos-kit:providers",
				"// kratos-kit:data-init",
				"// kratos-kit:data-close",
			} {
				apptest.AssertContains(t, data, marker)
			}
			apptest.AssertNotContains(t, data, "pgx")
			apptest.AssertNotContains(t, data, "sqlcgen")
			apptest.AssertNotContains(t, data, "Tx(ctx")
			apptest.AssertNotContains(t, data, "conf.Data")

			wire := apptest.MustRead(t, filepath.Join(root, appDir, "cmd", "wire.go"))
			apptest.AssertContains(t, wire, "// kratos-kit:wire-params")
			apptest.AssertContains(t, wire, "cfg *conf.Server, logger *slog.Logger,")
			apptest.AssertNotContains(t, wire, "*conf.Data")

			main := apptest.MustRead(t, filepath.Join(root, appDir, "cmd", "main.go"))
			apptest.AssertContains(t, main, "// kratos-kit:composition-root")
			apptest.AssertContains(t, main, "bc.Server, logger)")
			apptest.AssertNotContains(t, main, "bc.Data")

			// Data backends belong to app component add, never app new.
			for _, absent := range []string{
				appDir + "/migrations",
				appDir + "/sqlc.yaml",
				appDir + "/internal/data/queries",
				appDir + "/internal/data/postgres.go",
			} {
				apptest.AssertMissing(t, root, absent)
			}
			apptest.AssertMissing(t, root, "sqlc.yaml")
		})
	}
}

// TestNewGeneratesDockerfile pins the new deploy/docker unit: a multi-stage
// Dockerfile per layer with the port, the Alpine runtime, ca-certificates, a
// non-root user and the layer's probe tool.
func TestNewGeneratesDockerfile(t *testing.T) {
	cases := []struct {
		layer string
		port  string
		probe string
	}{
		{layer: layerService, port: "9000", probe: "grpc_health_probe"},
		{layer: layerAdmin, port: "9000", probe: "grpc_health_probe"},
		{layer: layerInterface, port: "8080", probe: "curl"},
	}
	for _, tc := range cases {
		t.Run(tc.layer, func(t *testing.T) {
			root := apptest.NewTestProject(t, "github.com/example/demo-project")
			if _, stderr, code := apptest.Run(t, "new", "demo", "--"+tc.layer); code != 0 {
				t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
			}

			dockerfile := apptest.MustRead(t, filepath.Join(root, "deploy", "docker", "demo.Dockerfile"))
			apptest.AssertContains(t, dockerfile, "FROM golang:1.27 AS build")
			apptest.AssertContains(t, dockerfile, "FROM alpine:3.20")
			apptest.AssertContains(t, dockerfile, "ca-certificates")
			apptest.AssertContains(t, dockerfile, "USER 65532:65532")
			apptest.AssertContains(t, dockerfile, "EXPOSE "+tc.port)
			apptest.AssertContains(t, dockerfile, "ENTRYPOINT")
			wantBuild := `RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/demo ./app/` + tc.layer + `/demo/cmd`
			apptest.AssertContains(t, dockerfile, wantBuild)
			if tc.layer != layerInterface {
				apptest.AssertContains(t, dockerfile, "ARG TARGETARCH")
				apptest.AssertContains(t, dockerfile, "grpc_health_probe-linux-${TARGETARCH}")
				apptest.AssertNotContains(t, dockerfile, "grpc_health_probe-linux-amd64")
			}

			compose := apptest.MustRead(t, filepath.Join(root, "deploy", "compose", "services", "demo.yml"))
			apptest.AssertContains(t, compose, tc.probe)
			apptest.AssertContains(t, compose, "build:")
			apptest.AssertContains(t, compose, "context: ../../..")
			apptest.AssertContains(t, compose, "dockerfile: deploy/docker/demo.Dockerfile")
		})
	}
}

// TestNewWritesMetadataAppEntry pins the success path: after a successful run
// the registry gains the app entry with its layer, port, image and an empty
// component list. The kit writes metadata last, so the entry appears only
// after the tree and artifacts are in place.
func TestNewWritesMetadataAppEntry(t *testing.T) {
	for _, tc := range []struct {
		layer string
		port  int
	}{
		{layer: layerService, port: 9000},
		{layer: layerAdmin, port: 9000},
		{layer: layerInterface, port: 8080},
	} {
		t.Run(tc.layer, func(t *testing.T) {
			root := apptest.NewTestProject(t, "github.com/example/demo-project")
			if _, stderr, code := apptest.Run(t, "new", "demo", "--"+tc.layer); code != 0 {
				t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
			}

			loaded, err := meta.Load(meta.ProjectRoot(root))
			if err != nil {
				t.Fatalf("load registry: %v", err)
			}
			app := loaded.AppByName("demo")
			if app == nil {
				t.Fatalf("registry has no demo entry:\n%s", apptest.MustRead(t, filepath.Join(root, "kratos-kit.toml")))
			}
			if app.Layer != tc.layer {
				t.Errorf("layer = %q, want %q", app.Layer, tc.layer)
			}
			if app.Port != tc.port {
				t.Errorf("port = %d, want %d", app.Port, tc.port)
			}
			if app.Image != "demo-project/demo" {
				t.Errorf("image = %q, want demo-project/demo", app.Image)
			}
			if len(app.Components) != 0 {
				t.Errorf("components = %v, want none for a fresh app", app.Components)
			}

			second, err := meta.Load(meta.ProjectRoot(root))
			if err != nil {
				t.Fatalf("load registry again: %v", err)
			}
			if !meta.Equal(loaded, second) {
				t.Errorf("registry changed between reads")
			}
		})
	}
}

// TestNewRequiresRegisteredProject pins that app new refuses an unregistered
// project: the read commands validate the registry instead of guessing.
func TestNewRequiresRegisteredProject(t *testing.T) {
	root := t.TempDir()
	apptest.WriteFile(t, root, "go.mod", "module github.com/example/demo-project\n\ngo 1.27.4\n")
	t.Chdir(root)

	_, stderr, code := apptest.Run(t, "new", "demo", "--service")
	if code == 0 {
		t.Fatal("exit code = 0, want failure")
	}
	apptest.AssertContains(t, stderr, "project init")
	apptest.AssertContains(t, stderr, "kratos-kit.toml")
	apptest.AssertMissing(t, root, "app/service/demo")
}

// TestNewRollsBackMetadataOnFailure proves the registry is written last: a
// tool failure inside the run leaves the registry exactly as it was, without
// the app entry for the rolled-back tree.
func TestNewRollsBackMetadataOnFailure(t *testing.T) {
	root := apptest.NewTestProject(t, "github.com/example/demo-project")
	before, err := meta.Load(meta.ProjectRoot(root))
	if err != nil {
		t.Fatalf("load registry: %v", err)
	}

	fake := &apptest.FakeToolRunner{T: t, FailAt: "wire", WriteArtifacts: true}
	if _, _, code := apptest.RunWith(t, fake, "new", "demo", "--service"); code == 0 {
		t.Fatal("exit code = 0, want failure")
	}

	after, err := meta.Load(meta.ProjectRoot(root))
	if err != nil {
		t.Fatalf("load registry: %v", err)
	}
	if !meta.Equal(before, after) {
		t.Errorf("registry changed despite the rolled-back run:\nbefore\n%#v\nafter\n%#v", before, after)
	}
}
