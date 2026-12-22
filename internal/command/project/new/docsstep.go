package new

import (
	"github.com/dxinli/kratos-kit/internal/blueprint"
	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/preset"
)

// docsAction is one planned managed-document action in the project new output.
type docsAction struct {
	Path   string `json:"path"`
	Action string `json:"action"`
}

// docsRenderInput is the complete initial-creation context handed to the
// managed documentation renderer. Ticket #72 implements the renderer behind
// runInitialDocs; project new owns planning, ordering, rollback and reporting.
type docsRenderInput struct {
	ProjectRoot string
	Project     meta.Project
	Packs       []string
	Blueprint   *blueprint.Result
	Preset      *preset.Result
	Actions     []docsAction
	Warnings    []string
	Catalog     component.Catalog
}

// renderInitialDocs invokes the initial documentation render hook after the
// apps and components are complete.
func (o *orchestration) renderInitialDocs() error {
	return runInitialDocs(docsRenderInput{
		ProjectRoot: o.ctx.target,
		Project:     o.project,
		Packs:       nonNilStrings(o.packs),
		Blueprint:   o.bpResult,
		Preset:      o.presetResult,
		Actions:     o.docsPlan,
		Warnings:    o.warnings,
		Catalog:     o.catalog,
	})
}

// runInitialDocs is the extension point ticket #72 replaces with the shared
// docs renderer (initial creation mode). Until then project new keeps the
// legacy layout docs exactly as copied into the skeleton and writes nothing
// extra.
//
// Actions are computed against the pre-skeleton target state: "skip-existing"
// marks consumer pre-seeded files (for example docs/adr/README.md or a
// consumer ADR) that the initial renderer must never overwrite; "create"
// marks managed outputs the initial renderer writes, replacing any legacy
// layout copies in the skeleton with finished consumer documents.
func runInitialDocs(docsRenderInput) error {
	return nil
}
