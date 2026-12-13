package data

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/dxinli/kratos-kit/internal/tool"
)

// TestGenDataDownstreamBuilds exercises the real buf and wire runner end to
// end: install grpc-client into a generated interface app, generate the
// downstream adapter for a hand-written downstream proto, and build every
// package. It skips with an explicit reason when the tools, buf dependencies
// or module cache are unavailable.
func TestGenDataDownstreamBuilds(t *testing.T) {
	binDirs := toolBinDirs(t, "buf", "protoc-gen-go", "protoc-gen-go-grpc", "protoc-gen-go-http")
	if len(binDirs) == 0 {
		t.Skip("generation tools are not installed; run `make setup`")
	}
	// The runner and buf children inherit this PATH, so the mise-provided
	// tools are visible to every subprocess of the test.
	t.Setenv("PATH", strings.Join(append(binDirs, os.Getenv("PATH")), string(os.PathListSeparator)))

	root := t.TempDir()
	t.Chdir(root)
	writeGenFixture(t, root)

	if _, err := tool.ResolveWire(root); err != nil {
		t.Skipf("wire is unavailable: %v; run `make setup`", err)
	}
	t.Setenv("GOFLAGS", "-mod=mod")
	if out, err := runCommand(t, root, "go", "mod", "download", "all"); err != nil {
		t.Skipf("required module dependencies unavailable (offline module cache?): %v\n%s", err, out)
	}
	// go tool wire type-checks the tool module itself; tidy records the
	// sums wire needs before any generation runs.
	if out, err := runCommand(t, root, "go", "mod", "tidy"); err != nil {
		t.Skipf("go mod tidy unavailable (offline module cache?): %v\n%s", err, out)
	}
	if out, err := runCommand(t, root, "buf", "dep", "update"); err != nil {
		t.Skipf("buf dependencies unavailable (offline?): %v\n%s", err, out)
	}

	if _, stderr, code := runGen(t, "app", "new", "staff", "--interface"); code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr=%q", code, stderr)
	}
	if _, stderr, code := runGen(t, "app", "component", "add", "staff", "grpc-client"); code != 0 {
		t.Fatalf("component add exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	if _, stderr, code := runGen(t, "gen", "data", "staff", "--downstream", "fulfillment.StoreService"); code != 0 {
		t.Fatalf("gen data exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	// The placeholder Ping service is the regression for a scalar response
	// field being mistaken for a wrapped message.
	if _, stderr, code := runGen(t, "gen", "data", "staff", "--downstream", "fulfillment.Fulfillment"); code != 0 {
		t.Fatalf("placeholder gen data exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	dir := filepath.Join(root, "app", "interface", "staff")
	for _, rel := range []string{
		"internal/data/store.go",
		"internal/data/fulfillment.go",
		"internal/biz/repo.go",
		"internal/conf/conf_grpc_client.pb.go",
		"cmd/wire_gen.go",
	} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected %s after gen data: %v", rel, err)
		}
	}

	if out, err := runCommand(t, root, "go", "build", "./..."); err != nil {
		if data, derr := os.ReadFile(filepath.Join(root, "app", "interface", "staff", "internal", "data", "data.go")); derr == nil {
			t.Errorf("data.go after gen:\n%s", data)
		}
		if looksLikeMissingDependencies(out) {
			t.Skipf("required module dependencies unavailable: %s", strings.TrimSpace(out))
		}
		t.Fatalf("go build ./... failed after gen data:\n%s", out)
	}

	// Idempotency: the second run writes nothing and leaves the tree intact.
	before := treeSnapshot2(t, root)
	if _, stderr, code := runGen(t, "gen", "data", "staff", "--downstream", "fulfillment.StoreService"); code != 0 {
		t.Fatalf("second gen data exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	if _, stderr, code := runGen(t, "gen", "data", "staff", "--downstream", "fulfillment.Fulfillment"); code != 0 {
		t.Fatalf("second placeholder gen data exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	if after := treeSnapshot2(t, root); before != after {
		t.Errorf("repeated --downstream changed the tree:\n%s\n--\n%s", before, after)
	}
}

// toolBinDirs returns the mise install bin directories that provide every
// named tool, so the integration test can prepend them to PATH when the
// tools are not already on it.
func toolBinDirs(t *testing.T, tools ...string) []string {
	t.Helper()
	root := filepath.Join(homeDir(t), ".local", "share", "mise", "installs")
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var dirs []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		// mise installs live under <pkg>/<version>/bin; collect every version.
		versions, err := os.ReadDir(filepath.Join(root, entry.Name()))
		if err != nil {
			continue
		}
		for _, version := range versions {
			bin := filepath.Join(root, entry.Name(), version.Name(), "bin")
			if _, err := os.Stat(bin); err != nil {
				continue
			}
			dirs = append(dirs, bin)
		}
	}
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			found := false
			for _, dir := range dirs {
				if _, err := os.Stat(filepath.Join(dir, tool)); err == nil {
					found = true
				}
			}
			if !found {
				return nil
			}
		}
	}
	return dirs
}

// homeDir returns the user's home directory.
func homeDir(t *testing.T) string {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("home directory: %v", err)
	}
	return home
}

// runCommand runs one command with the mise-provided PATH prepended.
func runCommandWithPath(t *testing.T, dir string, binDirs []string, name string, args ...string) (string, error) {
	t.Helper()
	return runCommandEnviron(t, dir, append(binDirs, os.Getenv("PATH")), name, args...)
}

// runCommandEnviron runs one command with a custom PATH.
func runCommandEnviron(t *testing.T, dir string, path []string, name string, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+strings.Join(path, string(os.PathListSeparator)))
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// kitBinary is the CLI binary built once per `go test` process so repeated
// commands in one test run share it.
var kitBinary string

// runGen runs one CLI command as a subprocess of the kit binary, so the
// real root command tree executes with the test cwd and PATH.
// the real root command tree executes with the test's PATH (the
// mise-provided tools) and cwd (the fixture project).
func runGen(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	if kitBinary == "" {
		_, file, _, ok := runtime.Caller(0)
		if !ok {
			t.Fatal("runtime.Caller failed")
		}
		root := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(file)))))
		dir := filepath.Join(os.TempDir(), "kk-integration-build")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
		if out, err := runCommand(t, root, "go", "build", "-o", filepath.Join(dir, "kk"), "."); err != nil {
			t.Fatalf("build kit binary: %v\n%s", err, out)
		}
		kitBinary = filepath.Join(dir, "kk")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, kitBinary, args...)
	cmd.Dir = mustGenGetwd(t)
	out, err := cmd.CombinedOutput()
	stderr = string(out)
	if err != nil {
		stderr = fmt.Sprintf("%v\n%s", err, stderr)
		code = 1
	}
	return "", stderr, code
}

// mustGenGetwd returns the test's working directory.
func mustGenGetwd(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	return wd
}

// writeGenFixture writes a project fixture for the downstream integration
// test: metadata, buf modules and templates, the validation middleware, and
// the hand-written downstream proto contract under api/fulfillment/v1.
func writeGenFixture(t *testing.T, root string) {
	t.Helper()
	writeGenTestFile(t, root, "go.mod", `module github.com/example/demo

go 1.27.4

require (
	buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go v1.36.12-20260825204119-511051f7f437.2
	buf.build/go/protovalidate v1.4.1
	github.com/go-kratos/kratos/v3 v3.0.0
	github.com/google/wire v0.7.0
	google.golang.org/genproto/googleapis/api v0.0.0-20260819154853-08b0e4226688
	google.golang.org/grpc v1.85.0
	google.golang.org/protobuf v1.36.12
)

require (
	// Dependencies of the go.mod tool directive; the main module records them
	// so go tool -n wire does not ask for a go.mod update.
	github.com/google/subcommands v1.2.0 // indirect
	github.com/pmezard/go-difflib v1.0.0 // indirect
	golang.org/x/mod v0.20.0 // indirect
	golang.org/x/sync v0.8.0 // indirect
	golang.org/x/tools v0.24.1 // indirect
)

tool github.com/google/wire/cmd/wire
`)
	writeGenTestFile(t, root, "kratos-kit.toml", "schema = 1\n\n[project]\nname = \"demo\"\n")
	writeGenTestFile(t, root, "buf.yaml", `version: v2
modules:
  - path: api
  - path: app
deps:
  - buf.build/bufbuild/protovalidate
  - buf.build/googleapis/googleapis
lint:
  use:
    - STANDARD
  except:
    - PACKAGE_DIRECTORY_MATCH
    - SERVICE_SUFFIX
    - ENUM_VALUE_PREFIX
breaking:
  use:
    - FILE
`)
	writeGenTestFile(t, root, "app/placeholder.proto", `syntax = "proto3";

package demo.conf.v1;

option go_package = "github.com/example/demo/app/placeholder/v1;placeholder";
`)
	writeGenTestFile(t, root, "buf.gen.config.yaml", `version: v2
inputs:
  - directory: app
plugins:
  - local: protoc-gen-go
    out: app
    opt: paths=source_relative
`)
	writeGenTestFile(t, root, "buf.gen.yaml", `version: v2
inputs:
  - directory: api
plugins:
  - local: protoc-gen-go
    out: api
    opt: paths=source_relative
  - local: protoc-gen-go-grpc
    out: api
    opt: paths=source_relative
  - local: protoc-gen-go-http
    out: api
    opt: paths=source_relative
`)
	writeGenTestFile(t, root, "pkg/validation/validation.go", `// Package validation wires protovalidate into the Kratos validation middleware.
package validation

import (
	"buf.build/go/protovalidate"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/middleware/validate"
	"google.golang.org/protobuf/proto"
)

// Middleware runs the buf.validate CEL rules declared in the proto.
func Middleware() middleware.Middleware {
	return validate.Validator(func(v any) error {
		if msg, ok := v.(proto.Message); ok {
			return protovalidate.Validate(msg)
		}
		return nil
	})
}
`)
	writeGenTestFile(t, root, filepath.Join("api", "fulfillment", "v1", "store.proto"), `syntax = "proto3";

package fulfillment.v1;

import "google/protobuf/timestamp.proto";
import "buf/validate/validate.proto";

option go_package = "github.com/example/demo/api/fulfillment/v1;v1";

// StoreService 是门店主数据的内部契约：只开 gRPC，不写 google.api.http。
service StoreService {
  // GetStore 查询门店详情。
  rpc GetStore(GetStoreRequest) returns (GetStoreResponse);
}

message GetStoreRequest {
  string store_id = 1 [(buf.validate.field).string = {min_len: 1, max_len: 64}];
}

message GetStoreResponse {
  Store store = 1 [(buf.validate.field).required = true];
}

message Store {
  string store_id = 1;
  string city_id = 2;
  string name = 3;
  string status = 4;
  google.protobuf.Timestamp expected_resume_at = 5;
  StoreBusinessStatus business_status = 6;
}

enum StoreBusinessStatus {
  STORE_BUSINESS_STATUS_UNSPECIFIED = 0;
  STORE_BUSINESS_STATUS_OPEN = 1;
}
`)
	writeGenTestFile(t, root, filepath.Join("api", "fulfillment", "v1", "fulfillment.proto"), `syntax = "proto3";

package fulfillment.v1;

option go_package = "github.com/example/demo/api/fulfillment/v1;v1";

// Fulfillment 是 fulfillment 服务的占位契约。
service Fulfillment {
  rpc Ping(PingRequest) returns (PingResponse);
}

message PingRequest {
  string msg = 1;
}

message PingResponse {
  string msg = 1;
}
`)
}

// runCommand runs one integration command with a bounded duration.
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
// limitation rather than a generator failure.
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
