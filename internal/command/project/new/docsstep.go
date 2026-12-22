package new

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"

	"github.com/dxinli/kratos-kit/internal/blueprint"
	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/docs"
	"github.com/dxinli/kratos-kit/internal/gomod"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/preset"
)

// docsAction is one planned managed-document action in the project new output.
type docsAction struct {
	Path   string `json:"path"`
	Action string `json:"action"`
}

// docsRenderInput is the complete initial-creation context handed to the
// managed documentation renderer. project new owns planning, ordering,
// rollback and reporting; the renderer owns content synthesis.
type docsRenderInput struct {
	ProjectRoot string
	Module      string
	Project     meta.Project
	Packs       []string
	Blueprint   *blueprint.Result
	Preset      *preset.Result
	Actions     []docsAction
	Warnings    []string
	Catalog     component.Catalog
	LayoutRoot  string
}

// renderInitialDocs invokes the initial documentation renderer after the apps
// and components are complete.
func (o *orchestration) renderInitialDocs() error {
	return runInitialDocs(docsRenderInput{
		ProjectRoot: o.ctx.target,
		Module:      o.ctx.targetIdentity.module,
		Project:     o.project,
		Packs:       nonNilStrings(o.packs),
		Blueprint:   o.bpResult,
		Preset:      o.presetResult,
		Actions:     o.docsPlan,
		Warnings:    o.warnings,
		Catalog:     o.catalog,
		LayoutRoot:  o.ctx.source.Root(),
	})
}

// runInitialDocs renders every managed document in memory and writes the
// planned create actions atomically. "skip-existing" entries (pre-seeded
// consumer files such as docs/adr/README.md) are never overwritten; "create"
// entries overwrite any legacy layout copy present in the skeleton with the
// finished consumer document.
func runInitialDocs(input docsRenderInput) error {
	project := input.Project
	apps := []meta.App(nil)
	if rec, err := meta.Load(meta.ProjectRoot(input.ProjectRoot)); err == nil {
		project = rec.Project
		apps = rec.Apps
	} else if !errors.Is(err, meta.ErrMetadataMissing) {
		return err
	}
	module := input.Module
	if module == "" {
		var err error
		module, err = gomod.Module(input.ProjectRoot)
		if err != nil {
			return err
		}
	}
	relations := docs.RelationsFromPreset(input.Preset)
	if input.Blueprint != nil {
		relations = input.Blueprint.DocsRelations()
	}
	rendered, err := docs.Render(docs.Input{
		ProjectRoot: input.ProjectRoot,
		Module:      module,
		Project:     project,
		Apps:        apps,
		Packs:       input.Packs,
		Preset:      input.Preset,
		Relations:   relations,
		ADRDir:      filepath.Join(input.ProjectRoot, "docs", "adr"),
		Catalog:     input.Catalog,
		LayoutRoot:  input.LayoutRoot,
	})
	if err != nil {
		return err
	}
	actions := make(map[string]string, len(input.Actions))
	for _, action := range input.Actions {
		actions[action.Path] = action.Action
	}
	writes := make([]docs.FileWrite, 0, len(rendered))
	for _, file := range rendered {
		if actions[file.Path] == "skip-existing" {
			continue
		}
		writes = append(writes, docs.FileWrite(file))
	}
	return docs.WriteFiles(input.ProjectRoot, writes, nil)
}

// docsReady reports whether every managed render output exists in finished
// form. Files carrying the ownership header are finished (or consumer-kept);
// pre-seeded consumer files under docs/adr are allowed without the header;
// skeleton layout copies without the header are unfinished.
func docsReady(root string, files []string, layoutRoot string) bool {
	for _, rel := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		data, err := os.ReadFile(full)
		if err != nil {
			return false
		}
		if docs.HasOwnershipHeader(data) {
			continue
		}
		if isPreseedableManagedDoc(rel) && !isLayoutSourceCopy(full, layoutRoot, rel) {
			continue
		}
		return false
	}
	return true
}

// docsActionForResume chooses the resume plan action for one managed path:
// finished or consumer-owned files are skipped; missing files and unfinished
// skeleton layout copies are created (overwritten) by the initial renderer.
func docsActionForResume(root, rel, layoutRoot string) string {
	full := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		return "create"
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return "create"
	}
	if docs.HasOwnershipHeader(data) {
		return "skip-existing"
	}
	if isPreseedableManagedDoc(rel) && !isLayoutSourceCopy(full, layoutRoot, rel) {
		return "skip-existing"
	}
	return "create"
}

func isPreseedableManagedDoc(rel string) bool {
	return rel == "docs/adr/README.md" || rel == "docs/adr/_template.md"
}

func isLayoutSourceCopy(target, layoutRoot, rel string) bool {
	if layoutRoot == "" {
		return false
	}
	targetData, err := os.ReadFile(target)
	if err != nil {
		return false
	}
	sourceData, err := os.ReadFile(filepath.Join(layoutRoot, filepath.FromSlash(rel)))
	if err != nil {
		return false
	}
	return bytes.Equal(targetData, sourceData)
}
