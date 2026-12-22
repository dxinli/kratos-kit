package docs_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/docs"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/preset"
)

func architectureFile(t *testing.T, files []docs.RenderedFile) string {
	t.Helper()
	for _, file := range files {
		if file.Path == "docs/spec/architecture.md" {
			return string(file.Content)
		}
	}
	t.Fatal("architecture.md was not rendered")
	return ""
}

func presetWithTemplate(template string) *preset.Result {
	result := &preset.Result{}
	result.DocTemplate = "arch.tmpl"
	result.DocTemplateContent = []byte(template)
	return result
}

func TestRenderUsesPresetDocTemplateContent(t *testing.T) {
	root := t.TempDir()
	files, err := docs.Render(docs.Input{
		ProjectRoot: root,
		Module:      "example.com/demo",
		Project:     meta.Project{Name: "demo"},
		Preset:      presetWithTemplate("# Custom {{.ProjectName}} module={{.Module}} packs={{join .Packs \",\"}}\n"),
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	arch := architectureFile(t, files)
	for _, want := range []string{"# Custom demo", "module=example.com/demo", "packs="} {
		if !strings.Contains(arch, want) {
			t.Errorf("architecture missing %q:\n%s", want, arch)
		}
	}
}

func TestRenderRejectsUndocumentedTemplateModelFields(t *testing.T) {
	for _, template := range []string{
		"{{.Name}}\n",
		"{{.Project.Name}}\n",
		"{{.HasBlueprint}}\n",
		"{{.Apps}}\n",
		"{{.Externals}}\n",
		"{{.Ownership}}\n",
		"{{.ADRs}}\n",
		"{{.CodingRules}}\n",
		"{{.EngineeringRules}}\n",
		"{{.ADRRules}}\n",
		"{{.ADRReadme}}\n",
		"{{.ADRTemplate}}\n",
	} {
		t.Run(strings.TrimSpace(template), func(t *testing.T) {
			_, err := docs.Render(docs.Input{
				ProjectRoot: t.TempDir(),
				Module:      "example.com/demo",
				Project:     meta.Project{Name: "demo"},
				Preset:      presetWithTemplate(template),
			})
			var renderErr *docs.RenderError
			if !errors.As(err, &renderErr) || renderErr.Code != "invalid_doc_template" {
				t.Fatalf("Render error = %T %v, want invalid_doc_template", err, err)
			}
		})
	}
}

func TestRenderAllowsDocumentedTemplateModelFields(t *testing.T) {
	root := t.TempDir()
	template := "{{.ProjectName}} {{.Module}} {{.Blueprint}} {{len .Applications}} {{len .Frontends}} {{len .ExternalSystems}} {{len .DataOwnership}} {{len .ConfigSections}} {{len .Components}} {{len .Packs}} {{len .Policies}} {{len .ADRReferences}} {{len .Topology}} {{.ArchitectureDiagram}}\n"
	files, err := docs.Render(docs.Input{
		ProjectRoot: root,
		Module:      "example.com/demo",
		Project:     meta.Project{Name: "demo"},
		Preset:      presetWithTemplate(template),
	})
	if err != nil {
		t.Fatalf("Render documented fields: %v", err)
	}
	if arch := architectureFile(t, files); !strings.Contains(arch, "demo example.com/demo false") {
		t.Errorf("architecture content = %q", arch)
	}
}
