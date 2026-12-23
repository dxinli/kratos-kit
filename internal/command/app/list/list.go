package list

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/apppath"
	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/component/install"
	"github.com/dxinli/kratos-kit/internal/gomod"
	"github.com/dxinli/kratos-kit/internal/meta"
)

// listOptions carries the read flags of app list. --json switches the output
// shape; --check stays read-only and validates the registry against the
// file system instead of printing apps.
type listOptions struct {
	jsonOutput bool
	check      bool
}

// NewCommand returns the app list command with the component catalog
// injected so --check can validate recorded components.
func NewCommand(catalog component.Catalog) *cobra.Command {
	var opts listOptions
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List registered applications",
		Long: `List the applications recorded in kratos-kit.toml with their layer,
port, installed components and path.

--json prints the same record as a stable JSON array. --check stays
read-only and exits non-zero when the registry and the file system
disagree structurally: a registered app directory is missing, an app
directory is unregistered, a recorded component is missing its files or
assembly seams, or a recorded component is unknown to the component
catalog. Port and image values are not compared.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			// Runtime errors are single-line; only usage errors print usage.
			cmd.SilenceUsage = true
			cmd.Root().SilenceUsage = true
			return runList(opts, catalog, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	cmd.Flags().BoolVar(&opts.jsonOutput, "json", false, "print the registry as a JSON array")
	cmd.Flags().BoolVar(&opts.check, "check", false, "validate registry and file system consistency; exit non-zero on drift")
	return cmd
}

// jsonApp is the stable --json element shape: one app with its components.
type jsonApp struct {
	Name       string     `json:"name"`
	Layer      string     `json:"layer"`
	Port       int        `json:"port"`
	Image      string     `json:"image"`
	Components []jsonComp `json:"components"`
	Path       string     `json:"path"`
}

type jsonComp struct {
	Name   string `json:"name"`
	Source string `json:"source"`
}

// runList prints the registered apps, or validates them with --check.
func runList(opts listOptions, catalog component.Catalog, stdout, stderr io.Writer) error {
	root, err := gomod.FindProjectRoot(".")
	if err != nil {
		return err
	}
	rec, err := meta.Load(meta.ProjectRoot(root))
	if err != nil {
		// meta.Load already hints at project init for a missing registry.
		return err
	}

	if opts.check {
		if opts.jsonOutput {
			return checkRegistryJSON(rec, root, catalog, stdout)
		}
		return checkRegistry(rec, root, catalog, stderr)
	}

	if opts.jsonOutput {
		return printJSONApps(rec, stdout)
	}
	printApps(rec, stdout)
	return nil
}

// printApps renders the NAME/LAYER/PORT/COMPONENTS/PATH table.
func printApps(rec meta.Record, w io.Writer) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "NAME\tLAYER\tPORT\tCOMPONENTS\tPATH")
	for _, app := range rec.Apps {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%d\t%s\t%s\n",
			app.Name, app.Layer, app.Port, componentsLabel(app.Components), appPath(app))
	}
	_ = tw.Flush()
}

// componentsLabel lists component names, or "-" when the app has none.
func componentsLabel(comps []meta.Component) string {
	if len(comps) == 0 {
		return "-"
	}
	if len(comps) == 1 {
		return comps[0].Name
	}
	var b strings.Builder
	for i, c := range comps {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(c.Name)
	}
	return b.String()
}

// appPath is the app directory recorded in the registry, app/<layer>/<name>.
func appPath(app meta.App) string {
	return apppath.NewAppPaths(apppath.Layer(app.Layer), app.Name).AppDir()
}

// printJSONApps renders the stable --json array, always including an empty
// components array so the shape does not depend on installations.
func printJSONApps(rec meta.Record, w io.Writer) error {
	apps := make([]jsonApp, 0, len(rec.Apps))
	for _, app := range rec.Apps {
		comps := make([]jsonComp, 0, len(app.Components))
		for _, c := range app.Components {
			comps = append(comps, jsonComp{Name: c.Name, Source: c.Source})
		}
		apps = append(apps, jsonApp{
			Name:       app.Name,
			Layer:      app.Layer,
			Port:       app.Port,
			Image:      app.Image,
			Components: comps,
			Path:       appPath(app),
		})
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(apps); err != nil {
		return fmt.Errorf("encode app list: %v", err)
	}
	return nil
}

// drift is one registry/file-system inconsistency found by --check.
type drift struct {
	app  string // app the drift belongs to, or "" for project-level
	note string
}

func (d drift) String() string {
	if d.app == "" {
		return d.note
	}
	return fmt.Sprintf("app %q: %s", d.app, d.note)
}

// checkResultJSON is the stable --check --json result object.
type checkResultJSON struct {
	OK     bool        `json:"ok"`
	Root   string      `json:"root"`
	Drifts []driftJSON `json:"drifts"`
	Error  *checkError `json:"error,omitempty"`
}

type driftJSON struct {
	App     string `json:"app,omitempty"`
	Message string `json:"message"`
}

type checkError struct {
	Code    string        `json:"code"`
	Message string        `json:"message"`
	Details []checkDetail `json:"details,omitempty"`
}

type checkDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// checkRegistry validates the registry against the file system and the
// component catalog. It collects every drift and reports them all, so one
// run explains the whole state instead of one error at a time.
func checkRegistry(rec meta.Record, root string, catalog component.Catalog, stderr io.Writer) error {
	drifts := collectDrifts(rec, root, catalog)
	if len(drifts) > 0 {
		_, _ = fmt.Fprintf(stderr, "%s: registry and file system disagree:\n", meta.FileName)
		for _, d := range drifts {
			_, _ = fmt.Fprintf(stderr, "  drift: %s\n", d.String())
		}
		return fmt.Errorf("%d registry drift(s)", len(drifts))
	}
	_, _ = fmt.Fprintf(stderr, "%s: registry and file system agree\n", meta.FileName)
	return nil
}

// checkRegistryJSON writes the stable check result object. Failures include
// the unified error object and still exit non-zero.
func checkRegistryJSON(rec meta.Record, root string, catalog component.Catalog, stdout io.Writer) error {
	drifts := collectDrifts(rec, root, catalog)
	out := checkResultJSON{OK: len(drifts) == 0, Root: root, Drifts: make([]driftJSON, 0, len(drifts))}
	for _, d := range drifts {
		out.Drifts = append(out.Drifts, driftJSON{App: d.app, Message: d.note})
	}
	if len(drifts) > 0 {
		details := make([]checkDetail, 0, len(drifts))
		for _, d := range drifts {
			details = append(details, checkDetail{Code: "registry_drift", Message: d.String()})
		}
		out.Error = &checkError{
			Code:    "registry_drift",
			Message: fmt.Sprintf("%d registry drift(s)", len(drifts)),
			Details: details,
		}
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		return fmt.Errorf("encode app list check: %w", err)
	}
	if out.Error != nil {
		return fmt.Errorf("%s", out.Error.Message)
	}
	return nil
}

// collectDrifts validates the registry against the file system and the
// component catalog, returning every drift in stable sorted order.
func collectDrifts(rec meta.Record, root string, catalog component.Catalog) []drift {
	var drifts []drift

	// A nil catalog (a zero-value Deps) knows no component, so every
	// recorded component drifts as unknown instead of panicking.
	known := func(name string) bool {
		if catalog == nil {
			return false
		}
		ok, err := catalog.Known(name)
		return err == nil && ok
	}

	// A recorded app whose directory is gone, or whose recorded components
	// are missing their files or assembly seams, drifts.
	for _, app := range rec.Apps {
		appDir := appPath(app)
		dir := filepath.Join(root, filepath.FromSlash(appDir))
		if _, err := os.Stat(dir); err != nil {
			drifts = append(drifts, drift{app: app.Name, note: fmt.Sprintf("directory %s is missing", appDir)})
			continue
		}
		// A pre-component (v1) app has no kratos-kit markers in its shared
		// conf.proto. --adopt registered its existing install, so the
		// component-model file and seam checks do not apply to it; its app
		// directory and component names are still checked.
		legacy := false
		if data, err := os.ReadFile(filepath.Join(dir, "internal", "conf", "conf.proto")); err == nil {
			legacy = !strings.Contains(string(data), "kratos-kit:")
		}
		for _, c := range app.Components {
			if !known(c.Name) {
				drifts = append(drifts, drift{app: app.Name, note: fmt.Sprintf("component %q is unknown to the component catalog", c.Name)})
				continue
			}
			if legacy {
				continue
			}
			manifest, err := catalog.Manifest(c.Name)
			if err != nil {
				drifts = append(drifts, drift{app: app.Name, note: fmt.Sprintf("component %q manifest is unavailable: %v", c.Name, err)})
				continue
			}
			missing, err := missingComponentFiles(root, dir, app, manifest, catalog)
			if err != nil {
				drifts = append(drifts, drift{app: app.Name, note: fmt.Sprintf("component %q seam check failed: %v", c.Name, err)})
				continue
			}
			if len(missing) > 0 {
				drifts = append(drifts, drift{app: app.Name, note: fmt.Sprintf("component %q is missing files or assembly seams: %s", c.Name, strings.Join(missing, ", "))})
			}
		}
		// The opposite direction: component files on disk that the registry
		// does not record. Files are evidence of an install, but registering
		// them stays an explicit --adopt decision, so --check only reports
		// the drift and the recovery command.
		for _, name := range unregisteredComponents(dir, app, catalog) {
			drifts = append(drifts, drift{app: app.Name, note: fmt.Sprintf(
				"component %q has files under %s but is not recorded in %s; run `kratos-kit app component add %s %s --adopt` to register it",
				name, appDir, meta.FileName, app.Name, name)})
		}
	}

	// A directory under a layer that the registry does not describe is
	// drift even when its name is registered under the other layer: the
	// path must agree, not just the name.
	for _, layer := range apppath.Layers() {
		dir := filepath.Join(root, "app", layer)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			app := rec.AppByName(entry.Name())
			if app == nil || app.Layer != layer {
				drifts = append(drifts, drift{app: entry.Name(), note: fmt.Sprintf("directory app/%s/%s exists but is not registered in %s", layer, entry.Name(), meta.FileName)})
			}
		}
	}

	sort.SliceStable(drifts, func(i, j int) bool { return drifts[i].String() < drifts[j].String() })
	return drifts
}

// missingComponentFiles lists the files and assembly seams a recorded
// component should have installed but the file system lacks. The expected set
// comes from the component manifest, so --check follows the component's own
// declaration instead of a hardcoded file list. Seam fragments are rendered
// and compared, so a deleted middleware or field line is drift even while the
// shared marker line survives.
func missingComponentFiles(root, dir string, app meta.App, manifest component.Manifest, catalog component.Catalog) ([]string, error) {
	var missing []string
	for _, file := range manifest.Files {
		path := filepath.ToSlash(filepath.Join(dir, file.Dst))
		if _, err := os.Stat(path); err != nil {
			missing = append(missing, path)
		}
	}
	for _, file := range manifest.ProtoFiles {
		path := filepath.ToSlash(filepath.Join(dir, file.Dst))
		if _, err := os.Stat(path); err != nil {
			missing = append(missing, path)
		}
	}
	for _, rel := range install.ProjectPaths(manifest) {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			missing = append(missing, rel)
		}
	}
	seams, err := install.MissingSeams(root, app, manifest, catalog)
	if err != nil {
		return nil, err
	}
	missing = append(missing, seams...)
	return missing, nil
}

// unregisteredComponents lists the catalog components whose owned files exist
// under the app directory but which the app record does not list. A deleted
// [[app.component]] entry leaves the files in place, so the install still
// builds while gen data refuses it as missing; --check reports that state and
// leaves registering it to an explicit --adopt.
func unregisteredComponents(dir string, app meta.App, catalog component.Catalog) []string {
	if catalog == nil {
		return nil
	}
	var names []string
	for _, name := range catalog.Components() {
		if appHasComponent(app.Components, name) {
			continue
		}
		manifest, err := catalog.Manifest(name)
		if err != nil {
			continue
		}
		if componentFilesPresent(dir, manifest) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// componentFilesPresent reports whether any file the manifest owns exists.
// Any owned file is enough to demand the explicit adopt review; it does not
// claim the install is complete (missingComponentFiles checks that side).
func componentFilesPresent(dir string, manifest component.Manifest) bool {
	for _, file := range manifest.Files {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(file.Dst))); err == nil {
			return true
		}
	}
	for _, file := range manifest.ProtoFiles {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(file.Dst))); err == nil {
			return true
		}
	}
	return false
}

// appHasComponent reports whether the app record lists name.
func appHasComponent(comps []meta.Component, name string) bool {
	for _, c := range comps {
		if c.Name == name {
			return true
		}
	}
	return false
}
