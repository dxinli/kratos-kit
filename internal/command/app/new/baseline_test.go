package new_test

import (
	"path/filepath"
	"testing"

	"github.com/dxinli/kratos-kit/internal/command/app/internal/apptest"
	"github.com/dxinli/kratos-kit/internal/gomod"
)

// TestNewWritesBaselineDepsPreservingExisting pins the app new dependency
// contract: missing skeleton runtime modules are added at the baseline
// version, while an existing require line keeps the project's version.
func TestNewWritesBaselineDepsPreservingExisting(t *testing.T) {
	root := apptest.NewTestProject(t, "github.com/example/demo-project")
	apptest.WriteFile(t, root, "go.mod", `module github.com/example/demo-project

go 1.27.4

require github.com/go-kratos/kratos/v3 v3.9.9
`)

	if _, stderr, code := apptest.Run(t, "new", "demo", "--service"); code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	file, err := gomod.Read(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	want := map[string]string{
		"buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go": "v1.36.12-20260825204119-511051f7f437.2",
		"buf.build/go/protovalidate":                                 "v1.4.1",
		"github.com/go-kratos/kratos/v3":                             "v3.9.9",
		"github.com/google/wire":                                     "v0.7.0",
		"google.golang.org/genproto/googleapis/api":                  "v0.0.0-20260819154853-08b0e4226688",
		"google.golang.org/grpc":                                     "v1.85.0",
		"google.golang.org/protobuf":                                 "v1.36.12",
	}
	for path, version := range want {
		if got := gomod.RequireVersion(file, path); got != version {
			t.Errorf("go.mod requires %s at %q, want %q", path, got, version)
		}
	}
}
