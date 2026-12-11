package app

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/component/install"
	"github.com/dxinli/kratos-kit/internal/gomod"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/tool"
)

// componentListOptions carries the read flags of app component list.
type componentListOptions struct {
	jsonOutput bool
}

// newComponentCommand returns the kratos-kit app component command group.
func newComponentCommand(runner tool.ToolRunner, catalog component.Catalog) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "component",
		Short: "Manage application components",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(newComponentListCommand(catalog))
	cmd.AddCommand(newComponentAddCommand(runner, catalog))
	return cmd
}

// newComponentListCommand returns the kratos-kit app component list command.
func newComponentListCommand(catalog component.Catalog) *cobra.Command {
	var opts componentListOptions
	cmd := &cobra.Command{
		Use:   "list [<app>]",
		Short: "List available components or an app's installed components",
		Long: `List the component catalog's available components (name, category,
layers, requires, generator, description), or — with an app name — the
components installed into that app (name, source, status).

--json prints the same fields as a stable JSON array.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Runtime errors are single-line; only usage errors print usage.
			cmd.SilenceUsage = true
			cmd.Root().SilenceUsage = true
			return runComponentList(opts, catalog, args, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	cmd.Flags().BoolVar(&opts.jsonOutput, "json", false, "print the components as a JSON array")
	return cmd
}

// jsonAvailableComp is the stable --json element shape of an available
// component: catalog metadata, always with every field present.
type jsonAvailableComp struct {
	Name        string   `json:"name"`
	Category    string   `json:"category"`
	Layers      []string `json:"layers"`
	Requires    []string `json:"requires"`
	Generator   string   `json:"generator"`
	Description string   `json:"description"`
}

// jsonInstalledComp is the stable --json element shape of an installed
// component: what the app's metadata records.
type jsonInstalledComp struct {
	Name      string `json:"name"`
	Source    string `json:"source"`
	Status    string `json:"status"`
	Generator string `json:"generator"`
}

// runComponentList lists available components when no app is named, and the
// app's installed components when one is. Both read the catalog and — for
// the app form — the project metadata.
func runComponentList(opts componentListOptions, catalog component.Catalog, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return listAvailable(opts, catalog, stdout)
	}
	return listInstalled(opts, catalog, args[0], stdout, stderr)
}

// listAvailable lists the components the catalog provides, sorted by name.
func listAvailable(opts componentListOptions, catalog component.Catalog, stdout io.Writer) error {
	if catalog == nil {
		return fmt.Errorf("component catalog is unavailable")
	}
	names := catalog.Components()
	comps := make([]jsonAvailableComp, 0, len(names))
	for _, name := range names {
		m, err := catalog.Manifest(name)
		if err != nil {
			return fmt.Errorf("load component %q: %w", name, err)
		}
		comps = append(comps, jsonAvailableComp{
			Name:        m.Name,
			Category:    m.Category,
			Layers:      m.Layers,
			Requires:    m.Requires,
			Generator:   m.Generator,
			Description: m.Description,
		})
	}

	if opts.jsonOutput {
		return printAvailableJSON(comps, stdout)
	}
	printAvailableTable(comps, stdout)
	return nil
}

// printAvailableTable renders the NAME/CATEGORY/LAYERS/REQUIRES/GENERATOR
// table. The generator column is present only when at least one component
// declares one, so a catalog without generators stays narrow.
func printAvailableTable(comps []jsonAvailableComp, w io.Writer) {
	hasGenerator := false
	for _, c := range comps {
		if c.Generator != "" {
			hasGenerator = true
			break
		}
	}
	header := "NAME\tCATEGORY\tLAYERS\tREQUIRES\t"
	if hasGenerator {
		header += "GENERATOR\t"
	}
	header += "DESCRIPTION"
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, header)
	for _, c := range comps {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n",
			c.Name, c.Category, strings.Join(c.Layers, ", "), joinOrEmpty(c.Requires, ", "),
			generatorCell(hasGenerator, c.Generator), c.Description)
	}
	_ = tw.Flush()
}

// generatorCell renders the generator column: the value, or a dash when the
// column exists but this component declares none.
func generatorCell(column bool, generator string) string {
	if !column {
		return ""
	}
	if generator == "" {
		return "-"
	}
	return generator
}

// printAvailableJSON renders the stable --json array of available components.
func printAvailableJSON(comps []jsonAvailableComp, w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(comps); err != nil {
		return fmt.Errorf("encode component list: %w", err)
	}
	return nil
}

// listInstalled lists the components recorded for one app, and errors when
// the app or any of its recorded components is unknown to the catalog.
func listInstalled(opts componentListOptions, catalog component.Catalog, appName string, stdout, stderr io.Writer) error {
	if catalog == nil {
		return fmt.Errorf("component catalog is unavailable")
	}
	root, err := gomod.FindProjectRoot(".")
	if err != nil {
		return err
	}
	rec, err := meta.Load(meta.ProjectRoot(root))
	if err != nil {
		// meta.Load already hints at project init for a missing registry.
		return err
	}
	app := rec.AppByName(appName)
	if app == nil {
		return fmt.Errorf("app %q is not registered in %s; run `kratos-kit app list` to see registered apps", appName, meta.FileName)
	}

	// A recorded component unknown to the catalog is an error here (and in
	// --check): the registry describes a component kit does not know.
	comps := make([]jsonInstalledComp, 0, len(app.Components))
	for _, c := range app.Components {
		manifest, err := catalog.Manifest(c.Name)
		if err != nil {
			return fmt.Errorf("app %q records component %q which is unknown to the component catalog", appName, c.Name)
		}
		comps = append(comps, jsonInstalledComp{Name: c.Name, Source: c.Source, Status: "installed", Generator: manifest.Generator})
	}

	if opts.jsonOutput {
		return printInstalledJSON(comps, stdout)
	}
	printInstalledTable(comps, stdout)
	return nil
}

// printInstalledTable renders the NAME/SOURCE/STATUS/BACKEND table. BACKEND
// names the generator a component supplies (sqlc = data), so the data backend
// is visible without reading the catalog separately.
func printInstalledTable(comps []jsonInstalledComp, w io.Writer) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tSOURCE\tSTATUS\tBACKEND")
	for _, c := range comps {
		backend := c.Generator
		if backend == "" {
			backend = "-"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", c.Name, c.Source, c.Status, backend)
	}
	_ = tw.Flush()
}

// printInstalledJSON renders the stable --json array of installed components.
func printInstalledJSON(comps []jsonInstalledComp, w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(comps); err != nil {
		return fmt.Errorf("encode component list: %w", err)
	}
	return nil
}

// joinOrEmpty joins the non-empty elements of a list, or returns "-" when
// the list has none, so a column never renders empty.
func joinOrEmpty(list []string, sep string) string {
	if len(list) == 0 {
		return "-"
	}
	return strings.Join(list, sep)
}

// componentAddOptions carries the write flags of app component add.
type componentAddOptions struct {
	adopt  bool
	dryRun bool
	check  bool
}

// newComponentAddCommand returns the kratos-kit app component add command.
func newComponentAddCommand(runner tool.ToolRunner, catalog component.Catalog) *cobra.Command {
	var opts componentAddOptions
	cmd := &cobra.Command{
		Use:   "add <app> <component>...",
		Short: "Install components into an application",
		Long: `Install one or more components into the named application: the
component's owned files, the shared conf.proto import and fields, config.yaml
data, the data.go / wire.go assembly seams and the go.mod entries.

Requires edges are resolved and installed automatically (sqlc brings
postgres). A component already complete in the app is a no-op, so repeated
installs are idempotent.

--adopt registers component files that already exist without rewriting
them; --dry-run prints the plan without writing; --check verifies the
installed state without writing.`,
		Args: cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Runtime errors are single-line; only usage errors print usage.
			cmd.SilenceUsage = true
			cmd.Root().SilenceUsage = true
			return runComponentAdd(cmd, args[0], args[1:], opts, runner, catalog)
		},
	}
	cmd.Flags().BoolVar(&opts.adopt, "adopt", false, "register existing component files and fill assembly seams without rewriting them")
	cmd.Flags().BoolVar(&opts.dryRun, "dry-run", false, "print what would be written without writing")
	cmd.Flags().BoolVar(&opts.check, "check", false, "verify the installed state without writing; exit non-zero on drift")
	return cmd
}

// runComponentAdd installs the named components into the named app through the
// install engine, which renders, snapshots, writes, regenerates compile
// artifacts and writes metadata last, rolling the whole run back on failure.
func runComponentAdd(cmd *cobra.Command, appName string, names []string, opts componentAddOptions, runner tool.ToolRunner, catalog component.Catalog) error {
	root, err := gomod.FindProjectRoot(".")
	if err != nil {
		return err
	}
	rec, err := meta.Load(meta.ProjectRoot(root))
	if err != nil {
		// meta.Load already hints at project init for a missing registry.
		return err
	}
	app := rec.AppByName(appName)
	if app == nil {
		return fmt.Errorf("app %q is not registered in %s; run `kratos-kit app list` to see registered apps", appName, meta.FileName)
	}
	return install.Run(install.Options{
		ProjectRoot: root,
		App:         *app,
		Names:       names,
		Catalog:     catalog,
		Runner:      runner,
		Stdout:      cmd.OutOrStdout(),
		Err:         cmd.ErrOrStderr(),
		Adopt:       opts.adopt,
		DryRun:      opts.dryRun,
		Check:       opts.check,
	})
}
