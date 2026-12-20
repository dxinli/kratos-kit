package layout

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dxinli/kratos-kit/internal/gomod"
	"github.com/dxinli/kratos-kit/internal/versions"
)

// TestLayoutGoModKeepsToolchainBaseline guards the project-level toolchain
// baseline that layout/ carries for every generated project: go tool
// directives and their pinned module versions. Skeleton runtime libraries are
// inserted by app new; indirect/transitive entries belong to go mod tidy.
func TestLayoutGoModKeepsToolchainBaseline(t *testing.T) {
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
		{versions.ProtocGenGoHTTPPath, versions.ProtocGenGoHTTPVersion},
		{"github.com/google/wire", "v0.7.0"},
		{"google.golang.org/grpc/cmd/protoc-gen-go-grpc", "v1.6.2"},
		{"google.golang.org/protobuf", "v1.36.12"},
	}
	for _, want := range requires {
		if got := gomod.RequireVersion(file, want.path); got != want.version {
			t.Errorf("layout/go.mod requires %s at %q, want %q", want.path, got, want.version)
		}
	}

	tools := []string{
		versions.ProtocGenGoHTTPPath,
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
