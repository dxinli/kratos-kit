package new_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/command/app/internal/apptest"
	"github.com/dxinli/kratos-kit/internal/versions"
)

func TestNewServiceGeneratesSkeleton(t *testing.T) {
	root := apptest.NewTestProject(t, "github.com/example/demo-project")

	stdout, stderr, code := apptest.Run(t, "new", "demo", "--service")
	if code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	if stderr != "" {
		t.Errorf("unexpected stderr:\n%s", stderr)
	}

	apptest.AssertContains(t, stdout, "App: demo")
	apptest.AssertContains(t, stdout, "Layer: service")
	apptest.AssertContains(t, stdout, "Path: "+filepath.Join(root, "app", "service", "demo"))
	apptest.AssertContains(t, stdout, "Image: demo-project/demo:dev")
	apptest.AssertContains(t, stdout, "Port: 9000")
	apptest.AssertContains(t, stdout, "Artifacts:")
	apptest.AssertContains(t, stdout, "Next steps:")
	apptest.AssertContains(t, stdout, "make build")
	apptest.AssertContains(t, stdout, "make run")
	apptest.AssertNotContains(t, stdout, "types")

	goMod := apptest.MustRead(t, filepath.Join(root, "go.mod"))
	apptest.AssertContains(t, goMod, "module github.com/example/demo-project")
	apptest.AssertContains(t, goMod, "go 1.27.4")
	apptest.AssertContains(t, goMod, "github.com/go-kratos/kratos/v3 "+versions.KratosVersion)
	apptest.AssertFile(t, root, "app/service/demo/Makefile", "include ../../../Makefile.svc\n")

	proto := apptest.MustRead(t, filepath.Join(root, "api", "demo", "v1", "demo.proto"))
	apptest.AssertContains(t, proto, "package demo.v1;")
	apptest.AssertContains(t, proto, `option go_package = "github.com/example/demo-project/api/demo/v1;v1";`)
	apptest.AssertContains(t, proto, "service Demo {")
	apptest.AssertContains(t, proto, "// perm: public")
	apptest.AssertContains(t, proto, "rpc Ping(PingRequest) returns (PingResponse);")
	apptest.AssertNotContains(t, proto, "option (google.api.http)")
	apptest.AssertNotContains(t, proto, "google/api/annotations.proto")

	errorReason := apptest.MustRead(t, filepath.Join(root, "api", "demo", "v1", "error_reason.proto"))
	apptest.AssertContains(t, errorReason, "package demo.v1;")
	apptest.AssertContains(t, errorReason, `option go_package = "github.com/example/demo-project/api/demo/v1;v1";`)
	apptest.AssertContains(t, errorReason, "enum ErrorReason {")
	apptest.AssertContains(t, errorReason, "DEMO_UNSPECIFIED = 0;")
	apptest.AssertContains(t, errorReason, "errors helper")
	apptest.AssertContains(t, errorReason, "领域服务")
	apptest.AssertNotContains(t, errorReason, "接入层（BFF）")

	main := apptest.MustRead(t, filepath.Join(root, "app", "service", "demo", "cmd", "main.go"))
	apptest.AssertContains(t, main, `env.NewSource("DEMO_")`)
	apptest.AssertContains(t, main, "bc.Validate()")

	compose := apptest.MustRead(t, filepath.Join(root, "deploy", "compose", "services", "demo.yml"))
	apptest.AssertContains(t, compose, "image: demo-project/demo:dev")
	apptest.AssertContains(t, compose, "restart: unless-stopped")
	apptest.AssertContains(t, compose, `"9000:9000"`)
	apptest.AssertContains(t, compose, `test: ["CMD", "grpc_health_probe", "-addr=127.0.0.1:9000"]`)
	apptest.AssertContains(t, compose, "build:")
	apptest.AssertContains(t, compose, "context: ../../..")
	apptest.AssertContains(t, compose, "dockerfile: deploy/docker/demo.Dockerfile")

	dockerfile := apptest.MustRead(t, filepath.Join(root, "deploy", "docker", "demo.Dockerfile"))
	apptest.AssertContains(t, dockerfile, "FROM golang:1.27 AS build")
	apptest.AssertContains(t, dockerfile, `RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/demo ./app/service/demo/cmd`)
	apptest.AssertContains(t, dockerfile, "FROM alpine:3.20")
	apptest.AssertContains(t, dockerfile, "ca-certificates")
	apptest.AssertContains(t, dockerfile, "USER 65532:65532")
	apptest.AssertContains(t, dockerfile, "EXPOSE 9000")

	// Data backends are component territory: no migrations, sqlc or queries.
	apptest.AssertMissing(t, root, "app/service/demo/migrations")
	apptest.AssertMissing(t, root, "app/service/demo/sqlc.yaml")
	apptest.AssertMissing(t, root, "app/service/demo/internal/data/queries")
}

func TestNewUsesCustomGRPCPort(t *testing.T) {
	root := apptest.NewTestProject(t, "github.com/example/demo-project")

	stdout, stderr, code := apptest.Run(t, "new", "demo", "--service", "--grpc-port", "9100")
	if code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	apptest.AssertContains(t, stdout, "Port: 9100")
	compose := apptest.MustRead(t, filepath.Join(root, "deploy", "compose", "services", "demo.yml"))
	apptest.AssertContains(t, compose, `"9100:9100"`)
	config := apptest.MustRead(t, filepath.Join(root, "app", "service", "demo", "configs", "config.yaml"))
	apptest.AssertContains(t, config, "0.0.0.0:9100")
}

func TestNewDerivesModuleAndEnvPrefix(t *testing.T) {
	root := apptest.NewTestProject(t, "github.com/example/demo-project")

	stdout, stderr, code := apptest.Run(t, "new", "order-api", "--service")
	if code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	apptest.AssertContains(t, stdout, "Image: demo-project/order-api:dev")

	proto := apptest.MustRead(t, filepath.Join(root, "api", "order-api", "v1", "order-api.proto"))
	apptest.AssertContains(t, proto, "package order_api.v1;")
	apptest.AssertContains(t, proto, "service OrderApi {")
	apptest.AssertContains(t, proto, `"github.com/example/demo-project/api/order-api/v1;v1"`)

	errorReason := apptest.MustRead(t, filepath.Join(root, "api", "order-api", "v1", "error_reason.proto"))
	apptest.AssertContains(t, errorReason, "package order_api.v1;")
	apptest.AssertContains(t, errorReason, "ORDER_API_UNSPECIFIED = 0;")

	main := apptest.MustRead(t, filepath.Join(root, "app", "service", "order-api", "cmd", "main.go"))
	apptest.AssertContains(t, main, `env.NewSource("ORDER_API_")`)
}

func TestNewImagePrefixOverride(t *testing.T) {
	root := apptest.NewTestProject(t, "github.com/example/demo-project")

	stdout, stderr, code := apptest.Run(t, "new", "demo", "--service", "--image-prefix", "registry.example.com/team")
	if code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	apptest.AssertContains(t, stdout, "Image: registry.example.com/team/demo:dev")
	compose := apptest.MustRead(t, filepath.Join(root, "deploy", "compose", "services", "demo.yml"))
	apptest.AssertContains(t, compose, "image: registry.example.com/team/demo:dev")
}

func TestNewFindsProjectRootFromSubdirectory(t *testing.T) {
	root := apptest.NewTestProject(t, "github.com/example/demo-project")
	sub := filepath.Join(root, "app", "service")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("create subdirectory: %v", err)
	}
	t.Chdir(sub)

	_, stderr, code := apptest.Run(t, "new", "demo", "--service")
	if code != 0 {
		t.Fatalf("app new from subdirectory exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	apptest.AssertFile(t, root, "app/service/demo/Makefile", "include ../../../Makefile.svc\n")
}

func TestNewRequiresGoMod(t *testing.T) {
	t.Chdir(t.TempDir())

	_, stderr, code := apptest.Run(t, "new", "demo", "--service")
	if code == 0 {
		t.Fatal("exit code = 0, want failure")
	}
	apptest.AssertContains(t, stderr, "go.mod")
}

func TestNewRejectsExistingOutputRoots(t *testing.T) {
	cases := []struct {
		name  string
		rel   string
		isDir bool
	}{
		{"service app dir", "app/service/demo", true},
		{"admin app dir", "app/admin/demo", true},
		{"interface app dir", "app/interface/demo", true},
		{"api dir", "api/demo", true},
		{"compose fragment", "deploy/compose/services/demo.yml", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := apptest.NewTestProject(t, "github.com/example/demo-project")
			if tc.isDir {
				apptest.WriteFile(t, root, filepath.Join(tc.rel, "keep.txt"), "keep\n")
			} else {
				apptest.WriteFile(t, root, tc.rel, "keep\n")
			}

			_, stderr, code := apptest.Run(t, "new", "demo", "--service")
			if code == 0 {
				t.Fatal("exit code = 0, want failure")
			}
			apptest.AssertContains(t, stderr, "already exists")
			apptest.AssertContains(t, stderr, tc.rel)
			if tc.isDir {
				apptest.AssertFile(t, root, filepath.Join(tc.rel, "keep.txt"), "keep\n")
			} else {
				apptest.AssertFile(t, root, tc.rel, "keep\n")
			}
			apptest.AssertMissing(t, root, "app/service/demo/internal/conf/conf.proto")
		})
	}
}

func TestNewFailsOnSecondRun(t *testing.T) {
	root := apptest.NewTestProject(t, "github.com/example/demo-project")

	if _, stderr, code := apptest.Run(t, "new", "demo", "--service"); code != 0 {
		t.Fatalf("first run exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	before := apptest.MustRead(t, filepath.Join(root, "api", "demo", "v1", "demo.proto"))

	_, stderr, code := apptest.Run(t, "new", "demo", "--service")
	if code == 0 {
		t.Fatal("second run exit code = 0, want failure")
	}
	apptest.AssertContains(t, stderr, "already exists")
	if after := apptest.MustRead(t, filepath.Join(root, "api", "demo", "v1", "demo.proto")); after != before {
		t.Errorf("second run modified an existing proto")
	}
}

// TestNewSourceWriterDoesNotGenerateCompileArtifactsOrSQLC pins the split of
// responsibilities for both layers: the source writer never writes compiled
// outputs itself, and app new never runs sqlc or rewrites the project's buf
// configuration.
func TestNewSourceWriterDoesNotGenerateCompileArtifactsOrSQLC(t *testing.T) {
	for _, layer := range []string{layerService, layerAdmin, layerInterface} {
		t.Run(layer, func(t *testing.T) {
			root := apptest.NewTestProject(t, "github.com/example/demo-project")
			const bufgen = "version: v2\nplugins: []\n"
			const bufconfig = "version: v2\nplugins:\n  - local: protoc-gen-go\n    out: gen\n"
			apptest.WriteFile(t, root, "buf.gen.yaml", bufgen)
			apptest.WriteFile(t, root, "buf.gen.config.yaml", bufconfig)

			if _, stderr, code := apptest.Run(t, "new", "demo", "--"+layer); code != 0 {
				t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
			}

			appDir := "app/" + layer + "/demo"
			apptest.AssertFile(t, root, "buf.gen.yaml", bufgen)
			apptest.AssertFile(t, root, "buf.gen.config.yaml", bufconfig)
			apptest.AssertMissing(t, root, appDir+"/internal/conf/conf.pb.go")
			apptest.AssertMissing(t, root, appDir+"/cmd/wire_gen.go")
			apptest.AssertMissing(t, root, "sqlc.yaml")
			apptest.AssertMissing(t, root, appDir+"/sqlc.yaml")
			apptest.AssertMissing(t, root, appDir+"/internal/data/queries")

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

const (
	layerService   = "service"
	layerAdmin     = "admin"
	layerInterface = "interface"
)
