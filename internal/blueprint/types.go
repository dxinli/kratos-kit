// Package blueprint parses, validates and expands consumer-owned blueprint
// declarations. Kit only reads blueprints; validation and planning never write
// files or metadata.
package blueprint

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/preset"
)

// App is one resolved application declaration: defaults from the preset
// profile are applied to port and components, and ComponentClosure is the
// dependency-first component DAG order used for installation.
type App struct {
	Name                   string
	Layer                  string
	Port                   int
	Components             []string
	ComponentClosure       []string
	DependsOn              []string
	DependsOnDeclared      bool
	ExternalDeps           []string
	Responsibility         string
	ResponsibilityDeclared bool
	DataOwnership          []string
	ADRs                   []string
}

// Frontend is one declared frontend application. Frontends are declaration and
// diagram input only; this iteration does not generate frontend code.
type Frontend struct {
	Name                   string
	Framework              string
	Kind                   string
	DependsOn              []string
	DependsOnDeclared      bool
	Responsibility         string
	ResponsibilityDeclared bool
	ADRs                   []string
}

// ExternalSystem is one external dependency declared by the blueprint.
type ExternalSystem struct {
	Name        string
	Kind        string
	Description string
}

// DataOwnership is one structured data ownership declaration.
type DataOwnership struct {
	Subject     string
	Owner       string
	Description string
}

// Result is a validated, resolved blueprint. Callers must call Close to clean
// up temporary clones made while resolving git-URL presets.
type Result struct {
	Path            string
	Preset          *preset.Result
	Packs           []string
	Apps            []App
	Frontends       []Frontend
	ExternalSystems []ExternalSystem
	DataOwnership   []DataOwnership
	Policies        map[string]any
	Warnings        []string
	ADRDir          string

	absPath      string
	blueprintDir string
	projectRoot  string
}

// Close releases temporary resources such as git preset clones.
func (r *Result) Close() error {
	if r == nil || r.Preset == nil {
		return nil
	}
	return r.Preset.Close()
}

// PresetInfo is the stable JSON shape of the resolved preset reference.
type PresetInfo struct {
	Name   string        `json:"name"`
	Source preset.Source `json:"source"`
}

// Info returns the resolved preset name and source.
func (r *Result) Info() PresetInfo {
	if r == nil || r.Preset == nil {
		return PresetInfo{}
	}
	return PresetInfo{Name: r.Preset.Name, Source: r.Preset.Source}
}

// ValidationError is one field-level validation failure.
type ValidationError struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Failure is the validation error carrying the blueprint path so commands can
// print the stable JSON failure object and a readable human error.
type Failure struct {
	Path   string
	Errors []ValidationError
}

// Error renders every collected validation error in a readable single line.
func (f *Failure) Error() string {
	if f == nil {
		return "blueprint validation failed"
	}
	if len(f.Errors) == 0 {
		return "blueprint validation failed"
	}
	parts := make([]string, 0, len(f.Errors))
	for _, e := range f.Errors {
		if e.Path != "" {
			if e.Code != "" {
				parts = append(parts, fmt.Sprintf("%s (%s): %s", e.Path, e.Code, e.Message))
			} else {
				parts = append(parts, fmt.Sprintf("%s: %s", e.Path, e.Message))
			}
		} else if e.Code != "" {
			parts = append(parts, fmt.Sprintf("%s: %s", e.Code, e.Message))
		} else {
			parts = append(parts, e.Message)
		}
	}
	return "blueprint validation failed: " + strings.Join(parts, "; ")
}

// Options configures blueprint validation and planning.
type Options struct {
	// Path is the explicit blueprint path; empty resolves the default
	// blueprint.toml in the current directory or project root.
	Path string
	// Preset confirms or supplies the preset reference.
	Preset string
	// PresetRef pins a git ref for a git URL preset.
	PresetRef string
	// ADRDir explicitly overrides the ADR lookup directory.
	ADRDir string
	// ProjectDir explicitly selects the project directory for plan status
	// and ADR lookup. Empty means search upward from the current directory.
	ProjectDir string
	// Catalog is the component catalog seam.
	Catalog component.Catalog
}

// Project describes the project context used to compute plan step statuses.
type Project struct {
	Dir    string `json:"dir"`
	Exists bool   `json:"exists"`
}

// Step is one deterministic orchestration step in a plan.
type Step struct {
	ID         string
	Kind       string
	App        string
	Layer      string
	Port       int
	Components []string
	Files      []string
	Status     string
}

// MarshalJSON emits only the fields belonging to the step kind.
func (s Step) MarshalJSON() ([]byte, error) {
	switch s.Kind {
	case "app_new":
		components := s.Components
		if components == nil {
			components = []string{}
		}
		return json.Marshal(struct {
			ID         string   `json:"id"`
			Kind       string   `json:"kind"`
			App        string   `json:"app"`
			Layer      string   `json:"layer"`
			Port       int      `json:"port"`
			Components []string `json:"components"`
			Status     string   `json:"status"`
		}{s.ID, s.Kind, s.App, s.Layer, s.Port, components, s.Status})
	case "component_add":
		components := s.Components
		if components == nil {
			components = []string{}
		}
		return json.Marshal(struct {
			ID         string   `json:"id"`
			Kind       string   `json:"kind"`
			App        string   `json:"app"`
			Components []string `json:"components"`
			Status     string   `json:"status"`
		}{s.ID, s.Kind, s.App, components, s.Status})
	case "docs_render":
		files := s.Files
		if files == nil {
			files = []string{}
		}
		return json.Marshal(struct {
			ID     string   `json:"id"`
			Kind   string   `json:"kind"`
			Files  []string `json:"files"`
			Status string   `json:"status"`
		}{s.ID, s.Kind, files, s.Status})
	default:
		return json.Marshal(struct {
			ID     string `json:"id"`
			Kind   string `json:"kind"`
			Status string `json:"status"`
		}{s.ID, s.Kind, s.Status})
	}
}

// PlanResult is the deterministic expansion of a validated blueprint.
type PlanResult struct {
	OK        bool       `json:"ok"`
	Blueprint string     `json:"blueprint"`
	Preset    PresetInfo `json:"preset"`
	Project   Project    `json:"project"`
	Packs     []string   `json:"packs"`
	Steps     []Step     `json:"steps"`
	Warnings  []string   `json:"warnings"`
}
