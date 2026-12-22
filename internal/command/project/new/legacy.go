package new

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/docs"
	"github.com/dxinli/kratos-kit/internal/layout"
	"github.com/dxinli/kratos-kit/internal/meta"
)

// runLegacy preserves the original project new skeleton flow used when neither
// preset/blueprint orchestration nor the new planning flags are requested.
func runLegacy(ctx *runContext, catalog component.Catalog, stdout, stderr io.Writer) error {
	if err := validateTarget(ctx.target, ctx.source.Root()); err != nil {
		return err
	}
	entries, warnings, err := ctx.source.TrackedEntries(isExcluded)
	if err != nil {
		return err
	}
	for _, warning := range warnings {
		_, _ = fmt.Fprintf(stderr, "warning: %s\n", warning)
	}

	if err := os.MkdirAll(ctx.target, 0o755); err != nil {
		return fmt.Errorf("create target directory %s: %v", ctx.target, err)
	}
	rewritten, err := copyEntries(ctx.source.Root(), ctx.target, entries, ctx.rewriter, false)
	if err != nil {
		return err
	}
	emptyDirs, err := createEmptyDirs(ctx.target)
	if err != nil {
		return err
	}

	// Initial managed documentation is rendered as part of legacy creation:
	// core rules and empty/ TODO documents, replacing legacy layout copies.
	project, err := newProjectRecord(ctx.target, ctx.source, ctx.targetIdentity.name)
	if err != nil {
		return err
	}
	docsPaths := docs.ManagedPaths(nil)
	actions := make([]docsAction, 0, len(docsPaths))
	for _, rel := range docsPaths {
		actions = append(actions, docsAction{Path: rel, Action: "create"})
	}
	if err := runInitialDocs(docsRenderInput{
		ProjectRoot: ctx.target,
		Module:      ctx.targetIdentity.module,
		Project:     project,
		Packs:       []string{},
		Actions:     actions,
		Catalog:     catalog,
		LayoutRoot:  ctx.source.Root(),
	}); err != nil {
		return err
	}

	// Metadata is written last, after the skeleton and docs are in place: kit
	// is the sole writer of kratos-kit.toml, and a failed run leaves no registry.
	if err := meta.WriteFile(meta.ProjectRoot(ctx.target), meta.Record{
		Schema:  meta.Schema,
		Project: project,
	}); err != nil {
		return fmt.Errorf("write project metadata: %v", err)
	}

	printLegacySummary(stdout, newSummary{
		layout:    ctx.source,
		target:    ctx.target,
		identity:  ctx.targetIdentity,
		copied:    len(entries),
		rewritten: rewritten,
		emptyDirs: emptyDirs,
	})
	return nil
}

// createEmptyDirs ensures the layout's placeholder directories exist and
// returns those left empty.
func createEmptyDirs(target string) ([]string, error) {
	requiredDirs := []string{"api", "app", "deploy/compose/services"}
	var emptyDirs []string
	for _, rel := range requiredDirs {
		abs := filepath.Join(target, filepath.FromSlash(rel))
		if err := os.MkdirAll(abs, 0o755); err != nil {
			return nil, fmt.Errorf("create directory %s: %v", rel, err)
		}
		entries, err := os.ReadDir(abs)
		if err != nil {
			return nil, fmt.Errorf("read directory %s: %v", rel, err)
		}
		if len(entries) == 0 {
			emptyDirs = append(emptyDirs, rel)
		}
	}
	return emptyDirs, nil
}

// newProjectRecord builds the metadata project entry for a freshly generated
// project: name from the target identity, layout fields shared with project
// init (local layouts stored relative to the project root, git URLs with
// their resolved ref and commit).
func newProjectRecord(target string, source *layout.Source, name string) (meta.Project, error) {
	project, err := layout.Record(target, source)
	if err != nil {
		return meta.Project{}, err
	}
	project.Name = name
	return project, nil
}

// newSummary is the successful outcome of a legacy project new run, rendered
// to stdout.
type newSummary struct {
	layout    *layout.Source
	target    string
	identity  projectIdentity
	copied    int
	rewritten int
	emptyDirs []string
}

func printLegacySummary(w io.Writer, summary newSummary) {
	_, _ = fmt.Fprintf(w, "Layout: %s\n", summary.layout.Describe())
	_, _ = fmt.Fprintf(w, "Target: %s\n", summary.target)
	_, _ = fmt.Fprintf(w, "Name: %s\n", summary.identity.name)
	_, _ = fmt.Fprintf(w, "Env prefix: %s\n", summary.identity.envPrefix)
	_, _ = fmt.Fprintf(w, "Copied: %d files\n", summary.copied)
	_, _ = fmt.Fprintf(w, "Rewritten: %d files\n", summary.rewritten)
	_, _ = fmt.Fprintf(w, "Empty directories: %s\n", strings.Join(summary.emptyDirs, ", "))
	_, _ = fmt.Fprintf(w, "Next steps:\n")
	_, _ = fmt.Fprintf(w, "  cd %s\n", summary.target)
	_, _ = fmt.Fprintf(w, "  make setup\n")
	_, _ = fmt.Fprintf(w, "  make gen\n")
}
