package layout

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dxinli/kratos-kit/internal/gomod"
)

// TestLayoutGoModKeepsProjectBaseline guards the dependency baseline that
// layout/ carries for every generated project: the direct runtime libraries
// and project-level go tool versions that app new and app component add rely
// on. Indirect/transitive entries are owned by go mod tidy and intentionally
// not pinned here.
func TestLayoutGoModKeepsProjectBaseline(t *testing.T) {
	path := filepath.Join("..", "..", "layout", "go.mod")
	if _, err := os.Stat(path); err != nil {
		t.Skipf("layout/ source is not present in this checkout: %v", err)
	}
	file, err := gomod.Read(path)
	if err != nil {
		t.Fatalf("read layout go.mod: %v", err)
	}

	requires := []struct {
		path    string
		version string
	}{
		{"buf.build/go/protovalidate", "v1.4.1"},
		{"buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go", "v1.36.12-20260825204119-511051f7f437.2"},
		{"github.com/go-kratos/kratos/v3", "v3.0.0"},
		{"github.com/go-kratos/kratos/cmd/protoc-gen-go-http/v3", "v3.0.0-20260626125723-668db92c2c00"},
		{"github.com/google/wire", "v0.7.0"},
		{"google.golang.org/genproto/googleapis/api", "v0.0.0-20260819154853-08b0e4226688"},
		{"google.golang.org/grpc", "v1.85.0"},
		{"google.golang.org/grpc/cmd/protoc-gen-go-grpc", "v1.6.2"},
		{"google.golang.org/protobuf", "v1.36.12"},
	}
	for _, want := range requires {
		if got := gomod.RequireVersion(file, want.path); got != want.version {
			t.Errorf("layout/go.mod requires %s at %q, want %q", want.path, got, want.version)
		}
	}

	tools := []string{
		"github.com/go-kratos/kratos/cmd/protoc-gen-go-http/v3",
		"github.com/google/wire/cmd/wire",
		"google.golang.org/grpc/cmd/protoc-gen-go-grpc",
		"google.golang.org/protobuf/cmd/protoc-gen-go",
	}
	for _, want := range tools {
		if !gomod.HasTool(file, want) {
			t.Errorf("layout/go.mod lacks tool directive %s", want)
		}
	}
}
