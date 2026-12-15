// Package tool runs the external tools a kratos-kit command shells out to:
// buf (conf and API compile artifacts), wire (app wiring), sqlc (data backend
// schema) and go (mod tidy, build). It is the seam commands depend on, so
// production wires the real runner while tests inject fakes and observe the
// exact invocation sequence without installing buf or wire.
package tool

import (
	"bytes"
	"fmt"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/dxinli/kratos-kit/internal/gomod"
)

// SqlcToolPackage is the go.mod tool package that provides the sqlc data
// backend; the sqlc component declares it on github.com/sqlc-dev/sqlc.
const SqlcToolPackage = "github.com/sqlc-dev/sqlc/cmd/sqlc"

// Request carries everything a tool step needs. All paths are
// project-relative slash paths except ProjectRoot, so a request is independent
// of where the project happens to live.
type Request struct {
	// ProjectRoot is the absolute project directory.
	ProjectRoot string
	// AppDir is the application directory, e.g. app/service/demo.
	AppDir string
	// ConfPath is the buf --path target for the app configuration package.
	ConfPath string
	// APIPath is the buf --path target for the app API package.
	APIPath string
}

// ToolRunner generates the compile artifacts and install checks of a
// generation command. Preflight runs before any source file is written; the
// generation steps run after the source tree is on disk; Tidy and Build run
// after generation when a command must prove its output compiles. Any error
// from a step makes the command roll back the whole run.
type ToolRunner interface {
	// Preflight checks that buf and wire are available before the source
	// tree is written, so a missing tool fails with an actionable message
	// and no files.
	Preflight(Request) error
	// GenerateConf generates the app configuration Go package from its proto
	// using the project-level buf.gen.config.yaml template.
	GenerateConf(Request) error
	// GenerateAPI generates the app API Go package from its proto using the
	// project-level buf.gen.yaml template.
	GenerateAPI(Request) error
	// GenerateWire regenerates cmd/wire_gen.go inside the app directory.
	GenerateWire(Request) error
	// GenerateSchema regenerates the data backend code from the app's
	// sqlc.yaml (migrations and queries), e.g. sqlc models and queries.
	GenerateSchema(Request) error
	// Tidy refreshes go.mod and go.sum for the project root.
	Tidy(Request) error
	// Build compiles every package of the project root.
	Build(Request) error
}

// NewRunner returns the production ToolRunner.
func NewRunner() ToolRunner { return &execRunner{} }

// execRunner is the production ToolRunner. It shells out to the project's buf
// and wire installations and never edits the project's buf configuration.
type execRunner struct{}

// Preflight checks that buf and wire are available before the source tree is
// written, so a missing tool fails with an actionable message and no files.
func (r *execRunner) Preflight(req Request) error {
	if _, err := exec.LookPath("buf"); err != nil {
		return fmt.Errorf("buf is required to generate compile artifacts: %v; run `make setup`", err)
	}
	wire, err := ResolveWire(req.ProjectRoot)
	if err != nil {
		return fmt.Errorf("wire is required to generate cmd/wire_gen.go: %v; run `make setup`", err)
	}
	if isGoTool(wire) {
		// A tool directive only proves wire is declared. Resolve it now, before
		// any source file is written, so an uncached or broken tool fails here
		// rather than midway through generation.
		if err := probeGoTool(req.ProjectRoot, "wire"); err != nil {
			return fmt.Errorf("wire is required to generate cmd/wire_gen.go: %v; run `make setup`", err)
		}
	}
	return nil
}

// isGoTool reports whether argv invokes a go.mod tool directive.
func isGoTool(argv []string) bool {
	return len(argv) >= 2 && argv[0] == "go" && argv[1] == "tool"
}

// probeGoTool resolves a declared tool with `go tool -n`, which prints the
// command without running it but still builds the tool into the build cache.
// That makes an unavailable or uncached tool fail during preflight.
func probeGoTool(dir, tool string) error {
	cmd := exec.Command("go", "tool", "-n", tool)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if detail := strings.TrimSpace(stderr.String()); detail != "" {
			return fmt.Errorf("go tool -n %s: %v: %s", tool, err, detail)
		}
		return fmt.Errorf("go tool -n %s: %v", tool, err)
	}
	return nil
}

// GenerateConf generates the app configuration Go package from its proto using
// the project-level buf.gen.config.yaml template.
func (r *execRunner) GenerateConf(req Request) error {
	return r.run(req.ProjectRoot, "buf",
		"generate", "--template", "buf.gen.config.yaml", "--path", req.ConfPath)
}

// GenerateAPI generates the app API Go package from its proto using the
// project-level buf.gen.yaml template.
func (r *execRunner) GenerateAPI(req Request) error {
	return r.run(req.ProjectRoot, "buf",
		"generate", "--template", "buf.gen.yaml", "--path", req.APIPath)
}

// GenerateWire generates cmd/wire_gen.go inside the app directory.
func (r *execRunner) GenerateWire(req Request) error {
	wire, err := ResolveWire(req.ProjectRoot)
	if err != nil {
		return err
	}
	args := append(append([]string{}, wire[1:]...), "./cmd")
	dir := filepath.Join(req.ProjectRoot, filepath.FromSlash(req.AppDir))
	return r.run(dir, wire[0], args...)
}

// GenerateSchema regenerates the data backend code from the app's sqlc.yaml.
// sqlc is installed as a go.mod tool directive by the sqlc component, so the
// command runs through `go tool sqlc` rather than a PATH binary. sqlc reads
// migrations and queries, so it runs in the app directory where the sqlc
// component installs sqlc.yaml, migrations/ and queries/.
func (r *execRunner) GenerateSchema(req Request) error {
	command, err := ResolveGoTool(req.ProjectRoot, SqlcToolPackage)
	if err != nil {
		return fmt.Errorf("sqlc is required to generate data code: %v", err)
	}
	args := append(append([]string{}, command[1:]...), "generate")
	dir := filepath.Join(req.ProjectRoot, filepath.FromSlash(req.AppDir))
	return r.run(dir, command[0], args...)
}

// ResolveGoTool returns the `go tool <name>` command prefix for a tool
// declared in the project's go.mod tool directives.
func ResolveGoTool(projectRoot, packagePath string) ([]string, error) {
	gomodPath := filepath.Join(projectRoot, "go.mod")
	file, err := gomod.Read(gomodPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %v", gomodPath, err)
	}
	if !gomod.HasTool(file, packagePath) {
		return nil, fmt.Errorf("%s is not declared in go.mod tool directives", packagePath)
	}
	if _, err := exec.LookPath("go"); err != nil {
		return nil, fmt.Errorf("go tool %s: %v", path.Base(packagePath), err)
	}
	return []string{"go", "tool", path.Base(packagePath)}, nil
}

// Tidy refreshes go.mod and go.sum so a component's new dependencies are
// recorded before the build step compiles the tree.
func (r *execRunner) Tidy(req Request) error {
	return r.run(req.ProjectRoot, "go", "mod", "tidy")
}

// Build compiles every package of the project, proving a generation command's
// output compiles before its metadata is written.
func (r *execRunner) Build(req Request) error {
	return r.run(req.ProjectRoot, "go", "build", "./...")
}

// run executes one tool step and folds stderr into the returned error so the
// CLI reports the tool's own diagnosis.
func (r *execRunner) run(dir, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		command := strings.Join(append([]string{name}, args...), " ")
		if detail := strings.TrimSpace(stderr.String()); detail != "" {
			return fmt.Errorf("%s failed: %v: %s", command, err, detail)
		}
		return fmt.Errorf("%s failed: %v", command, err)
	}
	return nil
}

// ResolveWire returns the command prefix for wire. A project go.mod tool
// directive takes precedence (go tool wire); otherwise a wire binary on PATH is
// used. The project-level tool directive keeps the generated wiring on the
// project's pinned wire version.
func ResolveWire(projectRoot string) ([]string, error) {
	tool, err := hasWireTool(projectRoot)
	if err != nil {
		return nil, err
	}
	if tool {
		if _, err := exec.LookPath("go"); err != nil {
			return nil, fmt.Errorf("go tool wire: %v", err)
		}
		return []string{"go", "tool", "wire"}, nil
	}
	if _, err := exec.LookPath("wire"); err != nil {
		return nil, fmt.Errorf("neither a go.mod tool directive for github.com/google/wire/cmd/wire nor a wire binary in PATH: %v", err)
	}
	return []string{"wire"}, nil
}

// hasWireTool reports whether the project go.mod declares wire as a tool.
func hasWireTool(projectRoot string) (bool, error) {
	gomodPath := filepath.Join(projectRoot, "go.mod")
	file, err := gomod.Read(gomodPath)
	if err != nil {
		return false, fmt.Errorf("read %s: %v", gomodPath, err)
	}
	return gomod.HasTool(file, "github.com/google/wire/cmd/wire"), nil
}
