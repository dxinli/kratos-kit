package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestAppNewServiceBuilds exercises the real buf and wire runner end to end:
// generate a service in a fixture project, then build every package. It skips
// with an explicit reason when the tools or module/buf dependencies are not
// available, because golden and command tests must not depend on them.
func TestAppNewServiceBuilds(t *testing.T) {
	for _, tool := range []string{"buf", "protoc-gen-go", "protoc-gen-go-grpc"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not in PATH; run `make setup` to install the generation tools", tool)
		}
	}

	root := t.TempDir()
	writeIntegrationFixture(t, root)
	t.Chdir(root)

	if _, err := resolveWire(root); err != nil {
		t.Skipf("wire is unavailable: %v; run `make setup`", err)
	}

	// Let the go command complete go.sum from the module cache or proxy. If the
	// dependencies cannot be resolved, this is an environment limitation, not a
	// generator failure.
	t.Setenv("GOFLAGS", "-mod=mod")
	if out, err := runCommand(t, root, "go", "mod", "download"); err != nil {
		t.Skipf("required module dependencies unavailable (offline module cache?): %v\n%s", err, out)
	}
	if out, err := runCommand(t, root, "buf", "dep", "update"); err != nil {
		t.Skipf("buf dependencies unavailable (offline?): %v\n%s", err, out)
	}

	stdout, stderr, code := runWith(t, newExecRunner(), "new", "demo", "--service")
	if code != 0 {
		if looksLikeMissingDependencies(stderr) {
			t.Skipf("required module dependencies unavailable: %s", strings.TrimSpace(stderr))
		}
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	assertContains(t, stdout, "Artifacts:")

	for _, rel := range []string{
		"app/service/demo/internal/conf/conf.pb.go",
		"app/service/demo/cmd/wire_gen.go",
		"api/demo/v1/demo.pb.go",
		"api/demo/v1/demo_grpc.pb.go",
	} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected compile artifact %s: %v", rel, err)
		}
	}

	if out, err := runCommand(t, root, "go", "build", "./..."); err != nil {
		if looksLikeMissingDependencies(out) {
			t.Skipf("required module dependencies unavailable: %s", strings.TrimSpace(out))
		}
		t.Fatalf("go build ./... failed after app new:\n%s", out)
	}
}

// writeIntegrationFixture writes a minimal Kratos project with project-level
// buf templates. It intentionally resembles a layout-provided project: the
// generator must reuse those templates and must not rewrite them.
func writeIntegrationFixture(t *testing.T, root string) {
	t.Helper()
	writeFile(t, root, "go.mod", `module example.com/fixture

go 1.27.4

require (
	github.com/go-kratos/kratos/v2 v2.8.0
	github.com/google/wire v0.7.0
	google.golang.org/grpc v1.65.0
	google.golang.org/protobuf v1.33.0
)

tool github.com/google/wire/cmd/wire
`)
	writeFile(t, root, "buf.yaml", `version: v2
modules:
  - path: .
deps:
  - buf.build/bufbuild/protovalidate
`)
	writeFile(t, root, "buf.gen.config.yaml", `version: v2
plugins:
  - local: protoc-gen-go
    out: .
    opt: paths=source_relative
`)
	writeFile(t, root, "buf.gen.yaml", `version: v2
plugins:
  - local: protoc-gen-go
    out: .
    opt: paths=source_relative
  - local: protoc-gen-go-grpc
    out: .
    opt: paths=source_relative
`)
}

// runCommand runs one integration command with a bounded duration and returns
// combined output.
func runCommand(t *testing.T, dir, name string, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// looksLikeMissingDependencies reports whether an error is an environment
// limitation (offline cache, proxy, or missing sums) rather than a generator
// failure. The integration test skips those instead of reporting a pass.
func looksLikeMissingDependencies(output string) bool {
	for _, needle := range []string{
		"missing go.sum entry",
		"module lookup disabled",
		"cannot find module",
		"no required module provides package",
		"dial tcp",
		"connection refused",
		"i/o timeout",
		"proxyconnect",
		"GOPROXY",
		"reading https://",
	} {
		if strings.Contains(output, needle) {
			return true
		}
	}
	return false
}
