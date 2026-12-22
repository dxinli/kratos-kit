package new

import (
	"bytes"
	"errors"
	"fmt"
	"go/format"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/dxinli/kratos-kit/internal/apppath"
	"github.com/dxinli/kratos-kit/internal/naming"
	"github.com/dxinli/kratos-kit/internal/render"
)

// appIdentity is the naming identity shared by templates and the runner seam.
type appIdentity struct {
	Module     string
	Name       string
	PascalName string
	ProtoPkg   string
	EnvPrefix  string
	Layer      string
}

// templateData is the value passed to every template path and content.
type templateData struct {
	appIdentity
	HTTPPort    int
	GRPCPort    int
	ImagePrefix string
	GoVersion   string // major.minor from the project's go.mod
	paths       apppath.AppPaths
}

// newTemplateData derives the template variables for one application.
func newTemplateData(name, module string, l layer, imagePrefix string, grpcPort, httpPort int, goVersion string) templateData {
	identity := appIdentity{
		Module:     module,
		Name:       name,
		PascalName: naming.PascalName(name),
		ProtoPkg:   naming.ProtoPkg(name),
		EnvPrefix:  naming.EnvPrefixFromName(name),
		Layer:      string(l),
	}
	return templateData{
		appIdentity: identity,
		HTTPPort:    httpPort,
		GRPCPort:    grpcPort,
		ImagePrefix: imagePrefix,
		GoVersion:   goVersion,
		paths:       apppath.NewAppPaths(l, name),
	}
}

// IsService, IsAdmin and IsInterface expose the layer to templates without
// storing derived state that could drift from Layer. Admin renders the
// service shape, so IsService is true for both domain layers.
func (d templateData) IsService() bool   { return d.paths.IsDomain() }
func (d templateData) IsAdmin() bool     { return d.paths.IsAdmin() }
func (d templateData) IsInterface() bool { return d.paths.IsInterface() }

// port returns the transport port exposed by the layer.
func (d templateData) port() int {
	return d.paths.Port(d.GRPCPort, d.HTTPPort)
}

// outputFile is one rendered source file, with a project-relative slash path.
type outputFile struct {
	path string
	data []byte
}

// outputPlan is a complete in-memory rendering. Nothing is written until every
// path and content has rendered and every Go file has been formatted.
type outputPlan struct {
	files []outputFile
}

// buildPlan renders the whole application source tree from fsys, which is rooted
// at the template contract (app/, api/, compose/, docker/).
func buildPlan(fsys fs.FS, data templateData) (*outputPlan, error) {
	appFiles, err := renderApp(fsys, data)
	if err != nil {
		return nil, err
	}
	apiFiles, err := renderTree(fsys, "api", func(rel string) string {
		return path.Join("api", rel)
	}, data)
	if err != nil {
		return nil, err
	}
	compose, err := renderCompose(fsys, data)
	if err != nil {
		return nil, err
	}
	docker, err := renderDocker(fsys, data)
	if err != nil {
		return nil, err
	}

	files := make([]outputFile, 0, len(appFiles)+len(apiFiles)+2)
	files = append(files, appFiles...)
	files = append(files, apiFiles...)
	files = append(files, compose)
	files = append(files, docker)
	slices.SortFunc(files, func(a, b outputFile) int { return strings.Compare(a.path, b.path) })

	return &outputPlan{files: files}, nil
}

// renderApp overlays the layer tree on top of the base tree. Both are keyed by
// their output-relative path, so the layer wins for a shared path. Admin
// renders from the service tree; only the output paths carry the admin layer.
func renderApp(fsys fs.FS, data templateData) ([]outputFile, error) {
	overlay := make(map[string]outputFile)
	for _, root := range []string{"app/base", path.Join("app", data.paths.TemplateLayer())} {
		files, err := renderTree(fsys, root, func(rel string) string {
			return path.Join(data.paths.AppDir(), rel)
		}, data)
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			overlay[file.path] = file
		}
	}
	files := make([]outputFile, 0, len(overlay))
	for _, file := range overlay {
		files = append(files, file)
	}
	slices.SortFunc(files, func(a, b outputFile) int { return strings.Compare(a.path, b.path) })
	return files, nil
}

// renderCompose renders the layer's Compose fragment under a name-specific
// output path.
func renderCompose(fsys fs.FS, data templateData) (outputFile, error) {
	src := data.paths.ComposeTemplate()
	raw, err := fs.ReadFile(fsys, src)
	if err != nil {
		return outputFile{}, fmt.Errorf("read template %s: %v", src, err)
	}
	content, err := render.Text(src, string(raw), data)
	if err != nil {
		return outputFile{}, err
	}
	return outputFile{path: data.paths.ComposeFile(), data: []byte(content)}, nil
}

// renderDocker renders the layer's Dockerfile under its name-specific output
// path. The Compose fragment's build: points here, so both files render from
// the same template data.
func renderDocker(fsys fs.FS, data templateData) (outputFile, error) {
	src := data.paths.DockerTemplate()
	raw, err := fs.ReadFile(fsys, src)
	if err != nil {
		return outputFile{}, fmt.Errorf("read template %s: %v", src, err)
	}
	content, err := render.Text(src, string(raw), data)
	if err != nil {
		return outputFile{}, err
	}
	return outputFile{path: data.paths.DockerFile(), data: []byte(content)}, nil
}

// renderTree renders every file below root. The template path and contents are
// both rendered with missingkey=error; a .tmpl suffix is stripped and every .go
// output is gofmt-ed before it enters the plan.
func renderTree(fsys fs.FS, root string, target func(rel string) string, data templateData) ([]outputFile, error) {
	if _, err := fs.Stat(fsys, root); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("missing template root %s", root)
		}
		return nil, err
	}

	var files []outputFile
	err := fs.WalkDir(fsys, root, func(entryPath string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel := strings.TrimPrefix(entryPath, root+"/")
		renderedRel := rel
		if strings.Contains(rel, "{{") {
			renderedRel, err = render.Text("path "+entryPath, rel, data)
			if err != nil {
				return err
			}
		}
		renderedRel = strings.TrimSuffix(renderedRel, ".tmpl")

		raw, err := fs.ReadFile(fsys, entryPath)
		if err != nil {
			return fmt.Errorf("read template %s: %v", entryPath, err)
		}
		out := raw
		if bytes.Contains(raw, []byte("{{")) {
			content, err := render.Text("content "+entryPath, string(raw), data)
			if err != nil {
				return err
			}
			out = []byte(content)
		}
		if strings.HasSuffix(renderedRel, ".go") {
			out, err = format.Source(out)
			if err != nil {
				return fmt.Errorf("gofmt %s: %v", entryPath, err)
			}
		}
		files = append(files, outputFile{path: target(renderedRel), data: out})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

// generate renders the plan and writes it. On any write error the partial tree
// is rolled back before returning. On success the writer is returned so a later
// failure (for example a compile-artifact runner) can roll the whole run back.
func generate(fsys fs.FS, projectRoot string, data templateData) (*workspaceWriter, error) {
	plan, err := buildPlan(fsys, data)
	if err != nil {
		return nil, err
	}
	writer := newWorkspaceWriter(projectRoot)
	if err := writer.writePlan(plan); err != nil {
		writer.rollback()
		return nil, err
	}
	return writer, nil
}
