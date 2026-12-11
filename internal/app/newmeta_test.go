package app

import (
	"path/filepath"
	"testing"

	"github.com/dxinli/kratos-kit/internal/meta"
)

// TestNewGeneratesCoreOnlySkeleton pins the shrink of app new: both layers
// generate the five-layer Ping core with no data backend baked in — no
// Database message, no data config, no pgx, no migrations, no sqlc, no
// queries. The data layer stays a minimal marked seam.
func TestNewGeneratesCoreOnlySkeleton(t *testing.T) {
	for _, layer := range []string{layerService, layerInterface} {
		t.Run(layer, func(t *testing.T) {
			root := newTestProject(t, "github.com/example/demo-project")
			if _, stderr, code := run(t, "new", "demo", "--"+layer); code != 0 {
				t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
			}
			appDir := "app/" + layer + "/demo"
			confDir := appDir + "/internal/conf"

			confProto := mustRead(t, filepath.Join(root, confDir, "conf.proto"))
			assertContains(t, confProto, "Server server = 1")
			assertContains(t, confProto, "Data data = 2 [(buf.validate.field).required = true];")
			// Data is an empty message extended by components at the marker.
			assertContains(t, confProto, "// kratos-kit:conf-fields")
			assertContains(t, confProto, "// kratos-kit:conf-imports")
			assertNotContains(t, confProto, "Database")
			assertNotContains(t, confProto, "driver")
			assertNotContains(t, confProto, "max_open_conns")

			config := mustRead(t, filepath.Join(root, appDir, "configs", "config.yaml"))
			assertContains(t, config, "server:")
			assertNotContains(t, config, "data:")
			assertNotContains(t, config, "database")
			assertNotContains(t, config, "pgx")

			helpers := mustRead(t, filepath.Join(root, confDir, "helpers.go"))
			assertNotContains(t, helpers, "ConnLifetime")
			assertNotContains(t, helpers, "Database")

			data := mustRead(t, filepath.Join(root, appDir, "internal", "data", "data.go"))
			for _, marker := range []string{
				"// kratos-kit:data-fields",
				"// kratos-kit:data-params",
				"// kratos-kit:providers",
				"// kratos-kit:data-init",
				"// kratos-kit:data-close",
			} {
				assertContains(t, data, marker)
			}
			assertNotContains(t, data, "pgx")
			assertNotContains(t, data, "sqlcgen")
			assertNotContains(t, data, "Tx(ctx")
			assertNotContains(t, data, "conf.Data")

			wire := mustRead(t, filepath.Join(root, appDir, "cmd", "wire.go"))
			assertContains(t, wire, "// kratos-kit:wire-params")
			assertContains(t, wire, "cfg *conf.Server, logger *slog.Logger,")
			assertNotContains(t, wire, "*conf.Data")

			main := mustRead(t, filepath.Join(root, appDir, "cmd", "main.go"))
			assertContains(t, main, "// kratos-kit:composition-root")
			assertContains(t, main, "bc.Server, logger)")
			assertNotContains(t, main, "bc.Data")

			// Data backends belong to app component add, never app new.
			for _, absent := range []string{
				appDir + "/migrations",
				appDir + "/sqlc.yaml",
				appDir + "/internal/data/queries",
				appDir + "/internal/data/postgres.go",
			} {
				assertMissing(t, root, absent)
			}
			assertMissing(t, root, "sqlc.yaml")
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
		{layer: layerInterface, port: "8080", probe: "curl"},
	}
	for _, tc := range cases {
		t.Run(tc.layer, func(t *testing.T) {
			root := newTestProject(t, "github.com/example/demo-project")
			if _, stderr, code := run(t, "new", "demo", "--"+tc.layer); code != 0 {
				t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
			}

			dockerfile := mustRead(t, filepath.Join(root, "deploy", "docker", "demo.Dockerfile"))
			assertContains(t, dockerfile, "FROM golang:1.27 AS build")
			assertContains(t, dockerfile, "FROM alpine:3.20")
			assertContains(t, dockerfile, "ca-certificates")
			assertContains(t, dockerfile, "USER 65532:65532")
			assertContains(t, dockerfile, "EXPOSE "+tc.port)
			assertContains(t, dockerfile, "ENTRYPOINT")
			wantBuild := `RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/demo ./app/` + tc.layer + `/demo/cmd`
			assertContains(t, dockerfile, wantBuild)
			if tc.layer == layerService {
				assertContains(t, dockerfile, "ARG TARGETARCH")
				assertContains(t, dockerfile, "grpc_health_probe-linux-${TARGETARCH}")
				assertNotContains(t, dockerfile, "grpc_health_probe-linux-amd64")
			}

			compose := mustRead(t, filepath.Join(root, "deploy", "compose", "services", "demo.yml"))
			assertContains(t, compose, tc.probe)
			assertContains(t, compose, "build:")
			assertContains(t, compose, "context: ../../..")
			assertContains(t, compose, "dockerfile: deploy/docker/demo.Dockerfile")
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
		{layer: layerInterface, port: 8080},
	} {
		t.Run(tc.layer, func(t *testing.T) {
			root := newTestProject(t, "github.com/example/demo-project")
			if _, stderr, code := run(t, "new", "demo", "--"+tc.layer); code != 0 {
				t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
			}

			loaded, err := meta.Load(meta.ProjectRoot(root))
			if err != nil {
				t.Fatalf("load registry: %v", err)
			}
			app := loaded.AppByName("demo")
			if app == nil {
				t.Fatalf("registry has no demo entry:\n%s", mustRead(t, filepath.Join(root, "kratos-kit.toml")))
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
	writeFile(t, root, "go.mod", "module github.com/example/demo-project\n\ngo 1.27.4\n")
	t.Chdir(root)

	_, stderr, code := run(t, "new", "demo", "--service")
	if code == 0 {
		t.Fatal("exit code = 0, want failure")
	}
	assertContains(t, stderr, "project init")
	assertContains(t, stderr, "kratos-kit.toml")
	assertMissing(t, root, "app/service/demo")
}

// TestNewRollsBackMetadataOnFailure proves the registry is written last: a
// tool failure inside the run leaves the registry exactly as it was, without
// the app entry for the rolled-back tree.
func TestNewRollsBackMetadataOnFailure(t *testing.T) {
	root := newTestProject(t, "github.com/example/demo-project")
	before, err := meta.Load(meta.ProjectRoot(root))
	if err != nil {
		t.Fatalf("load registry: %v", err)
	}

	fake := &fakeToolRunner{t: t, failAt: "wire", writeArtifacts: true}
	if _, _, code := runWith(t, fake, "new", "demo", "--service"); code == 0 {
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

// TestRegisterAppIsIdempotent pins the append/update semantics of the registry
// write: adding the same app again updates the entry instead of duplicating
// it, so later commands re-registering an app stay consistent.
func TestRegisterAppIsIdempotent(t *testing.T) {
	rec := registerApp(meta.Record{Schema: 1, Project: meta.Project{Name: "x"}}, meta.App{
		Name: "demo", Layer: layerService, Port: 9000, Image: "x/demo",
	})
	if len(rec.Apps) != 1 {
		t.Fatalf("first register added %d apps, want 1", len(rec.Apps))
	}

	rec = registerApp(rec, meta.App{Name: "demo", Layer: layerService, Port: 9100, Image: "x/demo"})
	if len(rec.Apps) != 1 {
		t.Fatalf("re-register duplicated the app: %#v", rec.Apps)
	}
	if rec.Apps[0].Port != 9100 {
		t.Errorf("port = %d, want 9100", rec.Apps[0].Port)
	}
}
