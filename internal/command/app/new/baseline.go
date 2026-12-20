package new

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/dxinli/kratos-kit/internal/gomod"
	"github.com/dxinli/kratos-kit/internal/versions"
	"golang.org/x/mod/modfile"
)

// baselineModule is one Go module that the generated app skeleton and its
// compiled artifacts import.
type baselineModule struct {
	path    string
	version string
}

// baselineModules is the runtime dependency baseline for generated apps.
// layout/go.mod owns the project toolchain and tool directives; component
// manifests own their modules; app new inserts these missing requires into the
// project go.mod and preserves existing versions.
var baselineModules = []baselineModule{
	{"buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go", "v1.36.12-20260825204119-511051f7f437.2"},
	{"buf.build/go/protovalidate", "v1.4.1"},
	{"github.com/go-kratos/kratos/v3", versions.KratosVersion},
	{"github.com/google/wire", "v0.7.0"},
	{"google.golang.org/genproto/googleapis/api", "v0.0.0-20260819154853-08b0e4226688"},
	{"google.golang.org/grpc", "v1.85.0"},
	{"google.golang.org/protobuf", "v1.36.12"},
}

// ensureBaselineDeps adds the missing baseline modules to the project go.mod.
// Existing require lines are preserved verbatim; go mod tidy later settles
// direct/indirect markers and transitive requirements.
func ensureBaselineDeps(root string) error {
	path := filepath.Join(root, "go.mod")
	file, err := gomod.Read(path)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%s does not exist; app new needs a project go.mod", path)
		}
		return fmt.Errorf("read %s: %w", path, err)
	}
	changed := false
	for _, module := range baselineModules {
		if gomod.HasRequire(file, module.path) {
			continue
		}
		if err := file.AddRequire(module.path, module.version); err != nil {
			return fmt.Errorf("add %s to go.mod: %w", module.path, err)
		}
		changed = true
	}
	if !changed {
		return nil
	}
	if err := os.WriteFile(path, modfile.Format(file.Syntax), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
