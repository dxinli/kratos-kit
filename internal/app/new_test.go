package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewServiceGeneratesSkeleton(t *testing.T) {
	root := newTestProject(t, "github.com/example/demo-project")

	stdout, stderr, code := run(t, "new", "demo", "--service")
	if code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	if stderr != "" {
		t.Errorf("unexpected stderr:\n%s", stderr)
	}

	assertContains(t, stdout, "App: demo")
	assertContains(t, stdout, "Layer: service")
	assertContains(t, stdout, "Path: "+filepath.Join(root, "app", "service", "demo"))
	assertContains(t, stdout, "Image: demo-project/demo:dev")
	assertContains(t, stdout, "Port: 9000")
	assertContains(t, stdout, "Artifacts:")
	assertContains(t, stdout, "Next steps:")
	assertContains(t, stdout, "make build")
	assertContains(t, stdout, "make run")
	assertNotContains(t, stdout, "types")

	assertFile(t, root, "go.mod", "module github.com/example/demo-project\n\ngo 1.27.4\n")
	assertFile(t, root, "app/service/demo/Makefile", "include ../../../Makefile.svc\n")

	proto := mustRead(t, filepath.Join(root, "api", "demo", "v1", "demo.proto"))
	assertContains(t, proto, "package demo.v1;")
	assertContains(t, proto, `option go_package = "github.com/example/demo-project/api/demo/v1;v1";`)
	assertContains(t, proto, "service Demo {")
	assertContains(t, proto, "// perm: public")
	assertContains(t, proto, "rpc Ping(PingRequest) returns (PingResponse);")
	assertNotContains(t, proto, "option (google.api.http)")
	assertNotContains(t, proto, "google/api/annotations.proto")

	main := mustRead(t, filepath.Join(root, "app", "service", "demo", "cmd", "main.go"))
	assertContains(t, main, `env.NewSource("DEMO_")`)
	assertContains(t, main, "bc.Validate()")

	compose := mustRead(t, filepath.Join(root, "deploy", "compose", "services", "demo.yml"))
	assertContains(t, compose, "image: demo-project/demo:dev")
	assertContains(t, compose, "restart: unless-stopped")
	assertContains(t, compose, `"9000:9000"`)
	assertContains(t, compose, `test: ["CMD", "grpc_health_probe", "-addr=127.0.0.1:9000"]`)
	assertContains(t, compose, "build:")
	assertContains(t, compose, "context: ../../..")
	assertContains(t, compose, "dockerfile: deploy/docker/demo.Dockerfile")

	dockerfile := mustRead(t, filepath.Join(root, "deploy", "docker", "demo.Dockerfile"))
	assertContains(t, dockerfile, "FROM golang:1.27 AS build")
	assertContains(t, dockerfile, `RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/demo ./app/service/demo/cmd`)
	assertContains(t, dockerfile, "FROM alpine:3.20")
	assertContains(t, dockerfile, "ca-certificates")
	assertContains(t, dockerfile, "USER 65532:65532")
	assertContains(t, dockerfile, "EXPOSE 9000")

	// Data backends are component territory: no migrations, sqlc or queries.
	assertMissing(t, root, "app/service/demo/migrations")
	assertMissing(t, root, "app/service/demo/sqlc.yaml")
	assertMissing(t, root, "app/service/demo/internal/data/queries")
}

func TestNewUsesCustomGRPCPort(t *testing.T) {
	root := newTestProject(t, "github.com/example/demo-project")

	stdout, stderr, code := run(t, "new", "demo", "--service", "--grpc-port", "9100")
	if code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	assertContains(t, stdout, "Port: 9100")
	compose := mustRead(t, filepath.Join(root, "deploy", "compose", "services", "demo.yml"))
	assertContains(t, compose, `"9100:9100"`)
	config := mustRead(t, filepath.Join(root, "app", "service", "demo", "configs", "config.yaml"))
	assertContains(t, config, "0.0.0.0:9100")
}

func TestNewDerivesModuleAndEnvPrefix(t *testing.T) {
	root := newTestProject(t, "github.com/example/demo-project")

	stdout, stderr, code := run(t, "new", "order-api", "--service")
	if code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	assertContains(t, stdout, "Image: demo-project/order-api:dev")

	proto := mustRead(t, filepath.Join(root, "api", "order-api", "v1", "order-api.proto"))
	assertContains(t, proto, "package order_api.v1;")
	assertContains(t, proto, "service OrderApi {")
	assertContains(t, proto, `"github.com/example/demo-project/api/order-api/v1;v1"`)

	main := mustRead(t, filepath.Join(root, "app", "service", "order-api", "cmd", "main.go"))
	assertContains(t, main, `env.NewSource("ORDER_API_")`)
}

func TestNewImagePrefixOverride(t *testing.T) {
	root := newTestProject(t, "github.com/example/demo-project")

	stdout, stderr, code := run(t, "new", "demo", "--service", "--image-prefix", "registry.example.com/team")
	if code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	assertContains(t, stdout, "Image: registry.example.com/team/demo:dev")
	compose := mustRead(t, filepath.Join(root, "deploy", "compose", "services", "demo.yml"))
	assertContains(t, compose, "image: registry.example.com/team/demo:dev")
}

func TestNewFindsProjectRootFromSubdirectory(t *testing.T) {
	root := newTestProject(t, "github.com/example/demo-project")
	sub := filepath.Join(root, "app", "service")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("create subdirectory: %v", err)
	}
	t.Chdir(sub)

	_, stderr, code := run(t, "new", "demo", "--service")
	if code != 0 {
		t.Fatalf("app new from subdirectory exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	assertFile(t, root, "app/service/demo/Makefile", "include ../../../Makefile.svc\n")
}

func TestNewRequiresGoMod(t *testing.T) {
	t.Chdir(t.TempDir())

	_, stderr, code := run(t, "new", "demo", "--service")
	if code == 0 {
		t.Fatal("exit code = 0, want failure")
	}
	assertContains(t, stderr, "go.mod")
}

func TestNewRejectsExistingOutputRoots(t *testing.T) {
	cases := []struct {
		name  string
		rel   string
		isDir bool
	}{
		{"service app dir", "app/service/demo", true},
		{"interface app dir", "app/interface/demo", true},
		{"api dir", "api/demo", true},
		{"compose fragment", "deploy/compose/services/demo.yml", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := newTestProject(t, "github.com/example/demo-project")
			if tc.isDir {
				writeFile(t, root, filepath.Join(tc.rel, "keep.txt"), "keep\n")
			} else {
				writeFile(t, root, tc.rel, "keep\n")
			}

			_, stderr, code := run(t, "new", "demo", "--service")
			if code == 0 {
				t.Fatal("exit code = 0, want failure")
			}
			assertContains(t, stderr, "already exists")
			assertContains(t, stderr, tc.rel)
			if tc.isDir {
				assertFile(t, root, filepath.Join(tc.rel, "keep.txt"), "keep\n")
			} else {
				assertFile(t, root, tc.rel, "keep\n")
			}
			assertMissing(t, root, "app/service/demo/internal/conf/conf.proto")
		})
	}
}

func TestNewFailsOnSecondRun(t *testing.T) {
	root := newTestProject(t, "github.com/example/demo-project")

	if _, stderr, code := run(t, "new", "demo", "--service"); code != 0 {
		t.Fatalf("first run exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	before := mustRead(t, filepath.Join(root, "api", "demo", "v1", "demo.proto"))

	_, stderr, code := run(t, "new", "demo", "--service")
	if code == 0 {
		t.Fatal("second run exit code = 0, want failure")
	}
	assertContains(t, stderr, "already exists")
	if after := mustRead(t, filepath.Join(root, "api", "demo", "v1", "demo.proto")); after != before {
		t.Errorf("second run modified an existing proto")
	}
}

// TestNewSourceWriterDoesNotGenerateCompileArtifactsOrSQLC pins the split of
// responsibilities for both layers: the source writer never writes compiled
// outputs itself, and app new never runs sqlc or rewrites the project's buf
// configuration.
func TestNewSourceWriterDoesNotGenerateCompileArtifactsOrSQLC(t *testing.T) {
	for _, layer := range []string{layerService, layerInterface} {
		t.Run(layer, func(t *testing.T) {
			root := newTestProject(t, "github.com/example/demo-project")
			const bufgen = "version: v2\nplugins: []\n"
			const bufconfig = "version: v2\nplugins:\n  - local: protoc-gen-go\n    out: gen\n"
			writeFile(t, root, "buf.gen.yaml", bufgen)
			writeFile(t, root, "buf.gen.config.yaml", bufconfig)

			if _, stderr, code := run(t, "new", "demo", "--"+layer); code != 0 {
				t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
			}

			appDir := "app/" + layer + "/demo"
			assertFile(t, root, "buf.gen.yaml", bufgen)
			assertFile(t, root, "buf.gen.config.yaml", bufconfig)
			assertMissing(t, root, appDir+"/internal/conf/conf.pb.go")
			assertMissing(t, root, appDir+"/cmd/wire_gen.go")
			assertMissing(t, root, "sqlc.yaml")
			assertMissing(t, root, appDir+"/sqlc.yaml")
			assertMissing(t, root, appDir+"/internal/data/queries")

			err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if d.IsDir() {
					if d.Name() == "queries" {
						t.Errorf("unexpected queries directory: %s", p)
					}
					return nil
				}
				if strings.HasSuffix(d.Name(), ".pb.go") {
					t.Errorf("unexpected compile artifact: %s", p)
				}
				return nil
			})
			if err != nil {
				t.Fatalf("walk generated project: %v", err)
			}
		})
	}
}
