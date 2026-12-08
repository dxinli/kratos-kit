package app

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/mod/modfile"
)

// RunRequest carries everything the compile-artifact runner needs. All paths
// are project-relative slash paths except ProjectRoot, so the request is
// independent of where the project happens to live. It is layer-generic: the
// same contract serves service and interface applications.
type RunRequest struct {
	ProjectRoot string
	Module      string
	Name        string
	PascalName  string
	ProtoPkg    string
	EnvPrefix   string
	Layer       string
	// AppDir is the application directory, e.g. app/service/demo.
	AppDir string
	// ConfPath is the buf --path target for the app configuration package.
	ConfPath string
	// APIPath is the buf --path target for the app API package.
	APIPath string
}

// newRunRequest derives the runner request for one rendered application.
func newRunRequest(projectRoot string, data templateData) RunRequest {
	appDir := path.Join("app", data.Layer, data.Name)
	return RunRequest{
		ProjectRoot: projectRoot,
		Module:      data.Module,
		Name:        data.Name,
		PascalName:  data.PascalName,
		ProtoPkg:    data.ProtoPkg,
		EnvPrefix:   data.EnvPrefix,
		Layer:       data.Layer,
		AppDir:      appDir,
		ConfPath:    path.Join(appDir, "internal", "conf"),
		APIPath:     path.Join("api", data.Name, "v1"),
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
	if _, err := resolveWire(req.ProjectRoot); err != nil {
		return fmt.Errorf("wire is required to generate cmd/wire_gen.go: %v; run `make setup`", err)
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
	gomod := filepath.Join(projectRoot, "go.mod")
	data, err := os.ReadFile(gomod)
	if err != nil {
		return false, fmt.Errorf("read %s: %v", gomod, err)
	}
	file, err := modfile.Parse(gomod, data, nil)
	if err != nil {
		return false, fmt.Errorf("parse %s: %v", gomod, err)
	}
	for _, tool := range file.Tool {
		if tool.Path == "github.com/google/wire/cmd/wire" {
			return true, nil
		}
	}
	return false, nil
}

// compileArtifacts lists the compile artifacts for the summary. The conf and
// wire paths are deterministic. API artifacts are globbed from the app's API
// directory when the generator actually wrote them; otherwise the expected
// path is reported.
func compileArtifacts(projectRoot string, req RunRequest) []string {
	artifacts := []string{path.Join(req.AppDir, "internal", "conf", "conf.pb.go")}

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
