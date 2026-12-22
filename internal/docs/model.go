package docs

import (
	"slices"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/preset"
)

// Input is the complete deterministic context for rendering managed consumer
// documentation. Relations carries the optional blueprint-provided intent so
// this package does not import the blueprint package (blueprint planning uses
// ManagedPaths from here).
type Input struct {
	ProjectRoot string
	Module      string
	Project     meta.Project
	Apps        []meta.App
	Packs       []string
	Preset      *preset.Result
	Relations   Relations
	ADRDir      string
	Catalog     component.Catalog
	LayoutRoot  string
	Warnings    []string
}

// Relations is the blueprint-provided intent: relations, responsibilities,
// frontends, external systems, data ownership, ADR references and policy
// overrides. Present is true only when a blueprint was supplied.
type Relations struct {
	Present         bool
	Apps            []RelationApp
	Frontends       []RelationFrontend
	ExternalSystems []RelationExternalSystem
	DataOwnership   []RelationDataOwnership
	Policies        map[string]any
}

// RelationsFromPreset converts preset-declared apps into the relation intent
// used when no blueprint is supplied. Present stays false because no blueprint
// exists; responsibility and explicit depends_on declarations render as
// declared values, while omitted depends_on still renders as TODO.
func RelationsFromPreset(result *preset.Result) Relations {
	rel := Relations{}
	if result == nil {
		return rel
	}
	rel.Apps = make([]RelationApp, 0, len(result.Apps))
	for _, app := range result.Apps {
		rel.Apps = append(rel.Apps, RelationApp{
			Name:                   app.Name,
			DependsOn:              slices.Clone(app.DependsOn),
			DependsOnDeclared:      app.DependsOnDeclared,
			Responsibility:         app.Responsibility,
			ResponsibilityDeclared: app.Responsibility != "",
		})
	}
	return rel
}

// RelationApp is one blueprint app declaration.
type RelationApp struct {
	Name                   string
	DependsOn              []string
	DependsOnDeclared      bool
	ExternalDeps           []string
	Responsibility         string
	ResponsibilityDeclared bool
	DataOwnership          []string
	ADRs                   []string
}

// RelationFrontend is one blueprint frontend declaration.
type RelationFrontend struct {
	Name                   string
	Framework              string
	Kind                   string
	DependsOn              []string
	DependsOnDeclared      bool
	Responsibility         string
	ResponsibilityDeclared bool
	ADRs                   []string
}

// RelationExternalSystem is one blueprint external system declaration.
type RelationExternalSystem struct {
	Name        string
	Kind        string
	Description string
}

// RelationDataOwnership is one blueprint structured data ownership entry.
type RelationDataOwnership struct {
	Subject     string
	Owner       string
	Description string
}

// RenderedFile is one rendered managed document.
type RenderedFile struct {
	Path    string
	Content []byte
}

// FileWrite is one file to write atomically.
type FileWrite struct {
	Path    string
	Content []byte
}

// RenderError carries a stable code for render failures.
type RenderError struct {
	Code    string
	Message string
	Err     error
}

func (e *RenderError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return e.Code
}

func (e *RenderError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// TemplateModel is the whitelisted data model available to the builtin and
// preset doc_template architecture renderers. It deliberately excludes preset
// names, source paths, environment values and template slots.
type TemplateModel struct {
	ProjectName     string
	Module          string
	Blueprint       bool
	Applications    []TemplateApp
	Frontends       []TemplateFrontend
	ExternalSystems []TemplateExternalSystem
	DataOwnership   []TemplateDataOwnership
	ConfigSections  []TemplateConfigSection
	Components      []TemplateComponent
	Packs           []string
	Policies        []TemplatePolicy
	ADRReferences   []TemplateADR
	Topology        []string

	ArchitectureDiagram string
}

// TemplateApp is one application row in the template model.
type TemplateApp struct {
	Name              string
	Layer             string
	Port              int
	Path              string
	Transport         string
	Components        []string
	Responsibility    string
	DependsOn         []string
	DependsOnText     string
	DataOwnership     []string
	DataOwnershipText string
	ADRs              []string
	ADRText           string
	ConfigSections    []string
}

// TemplateFrontend is one frontend row in the template model.
type TemplateFrontend struct {
	Name           string
	Framework      string
	Kind           string
	Responsibility string
	DependsOn      []string
	DependsOnText  string
	ContractText   string
	ADRs           []string
	ADRText        string
}

// TemplateExternalSystem is one external system row in the template model.
type TemplateExternalSystem struct {
	Name        string
	Kind        string
	Description string
}

// TemplateDataOwnership is one data ownership row in the template model.
type TemplateDataOwnership struct {
	Subject     string
	Owner       string
	Description string
}

// TemplateConfigSection is one application's config sections.
type TemplateConfigSection struct {
	App      string
	Sections []string
	Text     string
}

// TemplateComponent is one installed component summary row.
type TemplateComponent struct {
	Name        string
	Category    string
	Description string
	Apps        []string
}

// TemplatePolicy is one resolved policy key/value.
type TemplatePolicy struct {
	Key   string
	Value string
}

// TemplateADR is one referenced ADR with its resolved link.
type TemplateADR struct {
	ID     string
	Title  string
	Status string
	File   string
	Link   string
}
