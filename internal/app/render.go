package app

import (
	"errors"
	"fmt"
	"go/format"
	"io/fs"
	"path"
	"sort"
	"strings"
	"text/template"

	"github.com/dxinli/kratos-kit/internal/naming"
)

// templateData is the value passed to every template path and content.
type templateData struct {
	Name        string
	PascalName  string
	ProtoPkg    string
	EnvPrefix   string
	Module      string
	Layer       string
	IsService   bool
	IsInterface bool
	HTTPPort    int
	GRPCPort    int
	ImagePrefix string
}

// newTemplateData derives the template variables for one application.
func newTemplateData(name, module, layer, imagePrefix string, grpcPort, httpPort int) templateData {
	return templateData{
		Name:        name,
		PascalName:  naming.PascalName(name),
		ProtoPkg:    naming.ProtoPkg(name),
		EnvPrefix:   naming.EnvPrefixFromName(name),
		Module:      module,
		Layer:       layer,
		IsService:   layer == layerService,
		IsInterface: layer == layerInterface,
		HTTPPort:    httpPort,
		GRPCPort:    grpcPort,
		ImagePrefix: imagePrefix,
	}
}

// port returns the transport port exposed by the layer.
func (d templateData) port() int {
	if d.IsService {
		return d.GRPCPort
	}
	return d.HTTPPort
}

// outputFile is one rendered source file, with a project-relative slash path.
type outputFile struct {
	path string
	data []byte
	mode fs.FileMode
}

// outputPlan is a complete in-memory rendering. Nothing is written until every
// path and content has rendered and every Go file has been formatted.
type outputPlan struct {
	files     []outputFile
	emptyDirs []string
}

// buildPlan renders the whole application source tree from fsys, which is rooted
// at the template contract (app/, api/, compose/).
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

	files := make([]outputFile, 0, len(appFiles)+len(apiFiles)+1)
	files = append(files, appFiles...)
	files = append(files, apiFiles...)
	files = append(files, compose)
	sort.Slice(files, func(i, j int) bool { return files[i].path < files[j].path })

	plan := &outputPlan{files: files}
	if data.IsService {
		plan.emptyDirs = []string{path.Join("app", data.Layer, data.Name, "migrations")}
	}
	return plan, nil
}

// renderApp overlays the layer tree on top of the base tree. Both are keyed by
// their output-relative path, so the layer wins for a shared path.
func renderApp(fsys fs.FS, data templateData) ([]outputFile, error) {
	overlay := make(map[string]outputFile)
	for _, root := range []string{"app/base", path.Join("app", data.Layer)} {
		files, err := renderTree(fsys, root, func(rel string) string {
			return path.Join("app", data.Layer, data.Name, rel)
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
	sort.Slice(files, func(i, j int) bool { return files[i].path < files[j].path })
	return files, nil
}

// renderCompose renders the layer's Compose fragment under a name-specific
// output path.
func renderCompose(fsys fs.FS, data templateData) (outputFile, error) {
	src := path.Join("compose", data.Layer+".yml.tmpl")
	raw, err := fs.ReadFile(fsys, src)
	if err != nil {
		return outputFile{}, fmt.Errorf("read template %s: %v", src, err)
	}
	content, err := renderTemplate(src, string(raw), data)
	if err != nil {
		return outputFile{}, err
	}
	outPath, err := renderTemplate(src+" path", path.Join("deploy", "compose", "services", "{{.Name}}.yml"), data)
	if err != nil {
		return outputFile{}, err
	}
	return outputFile{path: outPath, data: []byte(content), mode: 0o644}, nil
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
		renderedRel, err := renderTemplate("path "+entryPath, rel, data)
		if err != nil {
			return err
		}
		renderedRel = strings.TrimSuffix(renderedRel, ".tmpl")

		raw, err := fs.ReadFile(fsys, entryPath)
		if err != nil {
			return fmt.Errorf("read template %s: %v", entryPath, err)
		}
		content, err := renderTemplate("content "+entryPath, string(raw), data)
		if err != nil {
			return err
		}
		out := []byte(content)
		if strings.HasSuffix(renderedRel, ".go") {
			out, err = format.Source(out)
			if err != nil {
				return fmt.Errorf("gofmt %s: %v", entryPath, err)
			}
		}
		files = append(files, outputFile{path: target(renderedRel), data: out, mode: 0o644})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

// renderTemplate executes one path or content template.
func renderTemplate(name, text string, data templateData) (string, error) {
	tmpl, err := template.New(name).Option("missingkey=error").Parse(text)
	if err != nil {
		return "", fmt.Errorf("parse template %s: %v", name, err)
	}
	var b strings.Builder
	if err := tmpl.Execute(&b, data); err != nil {
		return "", fmt.Errorf("render template %s: %v", name, err)
	}
	return b.String(), nil
}

// generate renders the plan and writes it. On any write error the partial tree
// is rolled back before returning. On success the writer is returned so a later
// failure (for example a compile-artifact runner) can roll the whole run back.
func generate(fsys fs.FS, projectRoot string, data templateData) (*outputPlan, *workspaceWriter, error) {
	plan, err := buildPlan(fsys, data)
	if err != nil {
		return nil, nil, err
	}
	writer := newWorkspaceWriter(projectRoot)
	if err := writer.writePlan(plan); err != nil {
		writer.rollback()
		return nil, nil, err
	}
	return plan, writer, nil
}
