// Package render implements kratos-kit docs render.
package render

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/blueprint"
	"github.com/dxinli/kratos-kit/internal/command/docs/internal/docscmd"
	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/docs"
	"github.com/dxinli/kratos-kit/internal/gitsource"
	"github.com/dxinli/kratos-kit/internal/gomod"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/preset"
	"github.com/dxinli/kratos-kit/internal/snapshot"
)

type options struct {
	blueprint  string
	preset     string
	presetRef  string
	force      bool
	dryRun     bool
	jsonOutput bool
}

// NewCommand returns the kratos-kit docs render command with the component
// catalog injected.
func NewCommand(catalog component.Catalog) *cobra.Command {
	var opts options
	cmd := &cobra.Command{
		Use:   "render",
		Short: "Render finished consumer documentation",
		Long: `Render the managed consumer documentation for the project that contains
the current directory (nearest kratos-kit.toml upward). Structure facts come
from kratos-kit.toml and go.mod; the optional consumer-owned blueprint
(supplied with --blueprint or discovered as <project root>/blueprint.toml)
provides relations, responsibilities, frontends, external systems, data
ownership, ADR references and policy overrides. A preset supplies policy
defaults and an optional architecture doc_template.

Preset resolution: use the metadata preset source, or opt in explicitly with
--preset <ref> when metadata has no preset (persisted to metadata only after a
successful render). Conflicting --preset and metadata sources fail.
--preset-ref pins a git URL preset only.

Write semantics: existing files are skipped by default (never modified or
deleted). --force overwrites managed outputs and removes kit-owned stale
pack files. Non-managed files, consumer custom docs and ADR bodies are never
touched. --dry-run validates and renders in memory and prints the plan
without writing files or metadata. --json prints the stable result object or
the unified {"ok":false,"error":{...}} failure object and exits non-zero.`,
		Example: `  kratos-kit docs render --dry-run
  kratos-kit docs render --json
  kratos-kit docs render --preset ./presets/company --force
  kratos-kit docs render --blueprint blueprint.toml --json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			// Runtime errors are single-line; only usage errors print usage.
			cmd.SilenceUsage = true
			cmd.Root().SilenceUsage = true
			stdout := cmd.OutOrStdout()
			err := runRender(opts, catalog, stdout)
			if err != nil && opts.jsonOutput {
				if werr := docscmd.WriteFailure(stdout, err); werr != nil {
					return werr
				}
			}
			return err
		},
	}
	cmd.Flags().StringVar(&opts.blueprint, "blueprint", "", "consumer-owned blueprint file (default: <project root>/blueprint.toml when present)")
	cmd.Flags().StringVar(&opts.preset, "preset", "", "opt in or confirm a preset reference: builtin name, local directory or git URL")
	cmd.Flags().StringVar(&opts.presetRef, "preset-ref", "", "git ref for a git URL preset")
	cmd.Flags().BoolVar(&opts.force, "force", false, "overwrite existing managed documents and remove kit-owned stale pack files")
	cmd.Flags().BoolVar(&opts.dryRun, "dry-run", false, "validate, render in memory and print the plan without writing anything")
	cmd.Flags().BoolVar(&opts.jsonOutput, "json", false, "print the plan/result as JSON")
	return cmd
}

type actionJSON struct {
	Path   string `json:"path"`
	Action string `json:"action"`
}

type projectJSON struct {
	Dir  string `json:"dir"`
	Name string `json:"name"`
}

type presetJSON struct {
	Name   string        `json:"name"`
	Source preset.Source `json:"source"`
}

type resultJSON struct {
	OK        bool         `json:"ok"`
	Project   projectJSON  `json:"project"`
	Preset    presetJSON   `json:"preset"`
	Packs     []string     `json:"packs"`
	Blueprint string       `json:"blueprint"`
	Files     []actionJSON `json:"files"`
	Stale     []string     `json:"stale"`
	Warnings  []string     `json:"warnings"`
}

func runRender(opts options, catalog component.Catalog, stdout io.Writer) error {
	cwd, err := os.Getwd()
	if err != nil {
		return docscmd.Fail("invalid_input", "resolve working directory: %v", err)
	}
	root := findProjectRootUp(cwd)
	if root == "" {
		return docscmd.Fail("metadata_missing", "project metadata %s not found in %s or any parent directory; run inside a kratos-kit project or create one with `kratos-kit project new`", meta.FileName, cwd)
	}
	rec, err := meta.Load(meta.ProjectRoot(root))
	if err != nil {
		if errors.Is(err, meta.ErrMetadataMissing) {
			return docscmd.Fail("metadata_missing", "read project metadata: %v", err)
		}
		return docscmd.Fail("metadata_invalid", "read project metadata: %v", err)
	}
	module, err := gomod.Module(root)
	if err != nil {
		return docscmd.Fail("invalid_project", "read project module: %v", err)
	}
	if opts.presetRef != "" {
		if opts.preset == "" {
			return docscmd.Fail("invalid_preset", "--preset-ref requires --preset")
		}
		if !gitsource.LooksLikeURL(opts.preset) {
			return docscmd.Fail("invalid_preset", "--preset-ref is only valid for git URL presets; %q is not a git URL", opts.preset)
		}
	}

	presetResult, optIn, err := resolvePreset(root, rec.Project, opts, catalog)
	if err != nil {
		return err
	}
	defer func() { _ = presetResult.Close() }()

	bpResult, bpPath, err := resolveBlueprint(root, rec, presetResult, opts, catalog)
	if err != nil {
		return err
	}
	if bpResult != nil {
		defer func() { _ = bpResult.Close() }()
	}
	relations := docs.Relations{}
	if bpResult != nil {
		relations = bpResult.DocsRelations()
	}

	packs, err := docs.DerivePacks(rec.Apps, presetResult, catalog)
	if err != nil {
		return docscmd.Fail("invalid_input", "derive active rule packs: %v", err)
	}

	layoutRoot := layoutSourceRoot(root, rec.Project.Layout)
	rendered, err := docs.Render(docs.Input{
		ProjectRoot: root,
		Module:      module,
		Project:     rec.Project,
		Apps:        rec.Apps,
		Packs:       packs,
		Preset:      presetResult,
		Relations:   relations,
		ADRDir:      filepath.Join(root, "docs", "adr"),
		Catalog:     catalog,
		LayoutRoot:  layoutRoot,
	})
	if err != nil {
		return err
	}

	stale, err := docs.StalePackFiles(root, packs)
	if err != nil {
		return docscmd.Fail("invalid_input", "scan stale rule pack files: %v", err)
	}
	if stale == nil {
		stale = []string{}
	}
	warnings := []string{}
	if bpResult != nil {
		warnings = append(warnings, bpResult.Warnings...)
	}
	var removes []string
	for _, rel := range stale {
		owned := false
		if data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
			owned = docs.HasOwnershipHeader(data)
		}
		switch {
		case opts.force && owned:
			removes = append(removes, rel)
		case opts.force && !owned:
			warnings = append(warnings, fmt.Sprintf("stale rule pack file %s is not kit-owned; left untouched", rel))
		default:
			warnings = append(warnings, fmt.Sprintf("stale rule pack file %s is no longer active; use --force to remove kit-owned files", rel))
		}
	}

	files := make([]actionJSON, 0, len(rendered))
	var writes []docs.FileWrite
	for _, file := range rendered {
		action := "create"
		if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(file.Path))); err == nil && !info.IsDir() {
			if opts.force {
				action = "overwrite"
			} else {
				action = "skip-existing"
			}
		}
		files = append(files, actionJSON{Path: file.Path, Action: action})
		if action == "create" || action == "overwrite" {
			writes = append(writes, docs.FileWrite(file))
		}
	}

	if !opts.dryRun {
		var outer *snapshot.Snapshot
		if optIn {
			outer = snapshot.Take(root, []string{"docs"}, append(docs.ManagedPaths(packs), meta.FileName))
		}
		if err := docs.WriteFiles(root, writes, removes); err != nil {
			return docscmd.Fail("render_failed", "write rendered documents: %v", err)
		}
		if optIn {
			updated := rec
			applyPresetSource(&updated.Project, root, presetResult.Source)
			if err := meta.WriteFile(meta.ProjectRoot(root), updated); err != nil {
				if restoreErr := outer.Restore(); restoreErr != nil {
					return docscmd.Fail("metadata_write_failed", "write preset source to metadata: %v (rollback failed: %v)", err, restoreErr)
				}
				return docscmd.Fail("metadata_write_failed", "write preset source to metadata: %v", err)
			}
		}
	}

	result := resultJSON{
		OK:        true,
		Project:   projectJSON{Dir: root, Name: rec.Project.Name},
		Preset:    presetJSON{Name: presetResult.Name, Source: presetResult.Source},
		Packs:     packs,
		Blueprint: bpPath,
		Files:     files,
		Stale:     stale,
		Warnings:  warnings,
	}
	if opts.jsonOutput {
		return docscmd.Encode(stdout, result)
	}
	printHuman(stdout, result, opts.dryRun)
	return nil
}

func resolvePreset(root string, project meta.Project, opts options, catalog component.Catalog) (*preset.Result, bool, error) {
	metaHasPreset := project.Preset != ""
	switch {
	case metaHasPreset && opts.preset == "":
		ref, pin := metadataPresetRef(root, project)
		result, err := preset.Resolve(ref, pin, catalog)
		if err != nil {
			return nil, false, err
		}
		return result, false, nil
	case metaHasPreset:
		metaRef, metaPin := metadataPresetRef(root, project)
		metaResult, err := preset.Resolve(metaRef, metaPin, catalog)
		if err != nil {
			return nil, false, err
		}
		cliResult, err := preset.Resolve(opts.preset, opts.presetRef, catalog)
		if err != nil {
			_ = metaResult.Close()
			return nil, false, err
		}
		if !docscmd.SameSource(metaResult.Source, cliResult.Source) {
			_ = metaResult.Close()
			_ = cliResult.Close()
			return nil, false, docscmd.Fail("invalid_preset", "preset %q resolves to %s, which conflicts with metadata preset source %s", opts.preset, cliResult.Source.Describe(), metaResult.Source.Describe())
		}
		_ = metaResult.Close()
		return cliResult, false, nil
	case opts.preset == "":
		return nil, false, docscmd.Fail("invalid_preset", "project metadata has no preset; create the project with `kratos-kit project new --preset <ref>` or opt in with `kratos-kit docs render --preset <ref>`")
	default:
		result, err := preset.Resolve(opts.preset, opts.presetRef, catalog)
		if err != nil {
			return nil, false, err
		}
		return result, true, nil
	}
}

func metadataPresetRef(root string, project meta.Project) (string, string) {
	ref := project.Preset
	if gitsource.LooksLikeURL(ref) {
		return ref, project.PresetRef
	}
	if isBuiltinPresetRef(ref) {
		return ref, ""
	}
	if filepath.IsAbs(ref) {
		return filepath.Clean(ref), ""
	}
	return filepath.Clean(filepath.Join(root, filepath.FromSlash(ref))), ""
}

func isBuiltinPresetRef(ref string) bool {
	return ref == "default" || ref == "minimal"
}

func resolveBlueprint(root string, rec meta.Record, presetResult *preset.Result, opts options, catalog component.Catalog) (*blueprint.Result, string, error) {
	path := ""
	display := ""
	if opts.blueprint != "" {
		path = opts.blueprint
		display = filepath.ToSlash(opts.blueprint)
	} else {
		auto := filepath.Join(root, "blueprint.toml")
		if info, err := os.Stat(auto); err == nil && !info.IsDir() {
			path = auto
			display = "blueprint.toml"
		}
	}
	if path == "" {
		return nil, "", nil
	}
	var bpPreset, bpPresetRef string
	if rec.Project.Preset != "" {
		bpPreset, bpPresetRef = metadataPresetRef(root, rec.Project)
	} else {
		bpPreset, bpPresetRef = opts.preset, opts.presetRef
	}
	bp, err := blueprint.Validate(blueprint.Options{
		Path:       path,
		Preset:     bpPreset,
		PresetRef:  bpPresetRef,
		ADRDir:     filepath.Join(root, "docs", "adr"),
		ProjectDir: root,
		Catalog:    catalog,
	})
	if err != nil {
		return nil, "", err
	}
	if bp.Preset != nil && !docscmd.SameSource(bp.Preset.Source, presetResult.Source) {
		_ = bp.Close()
		return nil, "", docscmd.Fail("invalid_preset", "blueprint preset %s conflicts with project preset source %s", bp.Preset.Source.Describe(), presetResult.Source.Describe())
	}
	var mismatches []docscmd.Detail
	for _, app := range bp.Apps {
		metaApp := rec.AppByName(app.Name)
		if metaApp == nil {
			mismatches = append(mismatches, docscmd.Detail{
				Path:    "app:" + app.Name,
				Code:    "metadata_mismatch",
				Message: fmt.Sprintf("blueprint app %q is not registered in %s", app.Name, meta.FileName),
			})
			continue
		}
		if metaApp.Layer != app.Layer || metaApp.Port != app.Port {
			mismatches = append(mismatches, docscmd.Detail{
				Path:    "app:" + app.Name,
				Code:    "metadata_mismatch",
				Message: fmt.Sprintf("blueprint app %q declares layer %s port %d but metadata records layer %s port %d", app.Name, app.Layer, app.Port, metaApp.Layer, metaApp.Port),
			})
		}
	}
	if len(mismatches) > 0 {
		slices.SortStableFunc(mismatches, func(a, b docscmd.Detail) int { return strings.Compare(a.Path, b.Path) })
		_ = bp.Close()
		return nil, "", &docscmd.Error{
			Code:    "invalid_blueprint",
			Message: "blueprint does not match registered project metadata",
			Details: mismatches,
		}
	}
	return bp, display, nil
}

func layoutSourceRoot(root, recorded string) string {
	if recorded == "" || recorded == "builtin" || gitsource.LooksLikeURL(recorded) {
		return ""
	}
	path := recorded
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, filepath.FromSlash(recorded))
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return ""
	}
	return filepath.Clean(path)
}

func applyPresetSource(project *meta.Project, root string, source preset.Source) {
	project.Preset = ""
	project.PresetRef = ""
	project.PresetCommit = ""
	switch source.Kind {
	case "builtin":
		project.Preset = source.Value
	case "path":
		if rel, err := filepath.Rel(root, source.Value); err == nil {
			presetPath := filepath.ToSlash(rel)
			if presetPath == "default" || presetPath == "minimal" {
				presetPath = "./" + presetPath
			}
			project.Preset = presetPath
		} else {
			project.Preset = filepath.ToSlash(source.Value)
		}
	case "git":
		project.Preset = source.Value
		project.PresetRef = source.Ref
		project.PresetCommit = source.Commit
	}
}

func findProjectRootUp(start string) string {
	dir, err := filepath.Abs(start)
	if err != nil {
		return ""
	}
	for {
		info, err := os.Stat(filepath.Join(dir, meta.FileName))
		if err == nil && !info.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func printHuman(w io.Writer, result resultJSON, dryRun bool) {
	if len(result.Packs) > 0 {
		_, _ = fmt.Fprintf(w, "Packs: %s\n", strings.Join(result.Packs, ", "))
	} else {
		_, _ = fmt.Fprintln(w, "Packs: -")
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ACTION\tPATH")
	for _, file := range result.Files {
		_, _ = fmt.Fprintf(tw, "%s\t%s\n", file.Action, file.Path)
	}
	for _, rel := range result.Stale {
		_, _ = fmt.Fprintf(tw, "stale\t%s\n", rel)
	}
	_ = tw.Flush()
	for _, warning := range result.Warnings {
		_, _ = fmt.Fprintf(w, "warning: %s\n", warning)
	}
	if dryRun {
		_, _ = fmt.Fprintln(w, "Dry run: no files were written.")
	}
}
