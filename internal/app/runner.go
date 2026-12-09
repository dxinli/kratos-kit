package app

import (
	"bytes"
	"fmt"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dxinli/kratos-kit/internal/gomod"
)

// RunRequest carries everything the compile-artifact runner needs. All paths
// are project-relative slash paths except ProjectRoot, so the request is
// independent of where the project happens to live. It is layer-generic: the
// same contract serves service and interface applications. The embedded
// identity is part of the seam (tests and fake runners assert the module and
// application identity); execRunner itself only reads the paths below.
type RunRequest struct {
	ProjectRoot string
	appIdentity
	// AppDir is the application directory, e.g. app/service/demo.
	AppDir string
	// ConfPath is the buf --path target for the app configuration package.
	ConfPath string
	// APIPath is the buf --path target for the app API package.
	APIPath string
}

// newRunRequest derives the runner request for one rendered application.
func newRunRequest(projectRoot string, data templateData) RunRequest {
	return RunRequest{
		ProjectRoot: projectRoot,
		appIdentity: data.appIdentity,
		AppDir:      data.paths.appDir(),
		ConfPath:    data.paths.confPath(),
		APIPath:     data.paths.apiPath(),
	}
}

// Runner generates the compile artifacts of one application unit. Preflight
// runs before any source file is written; the three generation steps run after
// the source tree is on disk, in conf, API, wire order. Any error from a step
// makes the command roll back the whole run.
type Runner interface {
	Preflight(RunRequest) error
	GenerateConf(RunRequest) error
	GenerateAPI(RunRequest) error
	GenerateWire(RunRequest) error
}

// execRunner is the production Runner. It shells out to the project's buf and
// wire installations and never edits the project's buf configuration.
type execRunner struct{}

// newExecRunner returns the production Runner.
func newExecRunner() Runner { return &execRunner{} }

// Preflight checks that buf and wire are available before the source tree is
// written, so a missing tool fails with an actionable message and no files.
func (r *execRunner) Preflight(req RunRequest) error {
	if _, err := exec.LookPath("buf"); err != nil {
		return fmt.Errorf("buf is required to generate compile artifacts: %v; run `make setup`", err)
	}
	wire, err := resolveWire(req.ProjectRoot)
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
func (r *execRunner) GenerateConf(req RunRequest) error {
	return r.run(req.ProjectRoot, "buf",
		"generate", "--template", "buf.gen.config.yaml", "--path", req.ConfPath)
}

// GenerateAPI generates the app API Go package from its proto using the
// project-level buf.gen.yaml template.
func (r *execRunner) GenerateAPI(req RunRequest) error {
	return r.run(req.ProjectRoot, "buf",
		"generate", "--template", "buf.gen.yaml", "--path", req.APIPath)
}

// GenerateWire generates cmd/wire_gen.go inside the app directory.
func (r *execRunner) GenerateWire(req RunRequest) error {
	wire, err := resolveWire(req.ProjectRoot)
	if err != nil {
		return err
	}
	args := append(append([]string{}, wire[1:]...), "./cmd")
	dir := filepath.Join(req.ProjectRoot, filepath.FromSlash(req.AppDir))
	return r.run(dir, wire[0], args...)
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

// resolveWire returns the command prefix for wire. A project go.mod tool
// directive takes precedence (go tool wire); otherwise a wire binary on PATH is
// used. The project-level tool directive keeps the generated wiring on the
// project's pinned wire version.
func resolveWire(projectRoot string) ([]string, error) {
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

// compileArtifacts lists the compile artifacts for the summary. The conf and
// wire paths are deterministic. API artifacts are globbed from the app's API
// directory when the generator actually wrote them; otherwise the expected
// path is reported.
func compileArtifacts(projectRoot string, req RunRequest) []string {
	artifacts := []string{path.Join(req.ConfPath, "conf.pb.go")}

	apiDir := filepath.Join(projectRoot, filepath.FromSlash(req.APIPath))
	matches, err := filepath.Glob(filepath.Join(apiDir, "*.pb.go"))
	if err == nil && len(matches) > 0 {
		sort.Strings(matches)
		for _, match := range matches {
			rel, err := filepath.Rel(projectRoot, match)
			if err != nil {
				continue
			}
			artifacts = append(artifacts, filepath.ToSlash(rel))
		}
	} else {
		artifacts = append(artifacts, path.Join(req.APIPath, req.Name+".pb.go"))
	}

	artifacts = append(artifacts, path.Join(req.AppDir, "cmd", "wire_gen.go"))
	return artifacts
}
