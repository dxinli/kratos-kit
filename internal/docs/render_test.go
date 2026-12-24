package docs_test

import (
	"errors"
	"os"
	"path/filepath"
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

func renderFile(t *testing.T, files []docs.RenderedFile, path string) string {
	t.Helper()
	for _, file := range files {
		if file.Path == path {
			return string(file.Content)
		}
	}
	t.Fatalf("%s was not rendered", path)
	return ""
}

func TestRenderAgentsStaticSourceAndLegacyMarkerFallback(t *testing.T) {
	layoutDir := t.TempDir()
	legacy := "# Legacy agents\n- core coding\n<!-- kratos-kit:rule-packs-index -->\n<!-- kratos-kit:rule-pack-routes -->\n"
	if err := os.WriteFile(filepath.Join(layoutDir, "AGENTS.md"), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := docs.Render(docs.Input{
		ProjectRoot: t.TempDir(),
		Module:      "example.com/demo",
		Project:     meta.Project{Name: "demo"},
		LayoutRoot:  layoutDir,
	})
	if err != nil {
		t.Fatalf("Render legacy layout: %v", err)
	}
	agents := renderFile(t, files, "AGENTS.md")
	for _, forbidden := range []string{"kratos-kit:", "<!-- kratos-kit:", "service-data", "messaging", "interface-client", "api-policies", "Legacy agents"} {
		if strings.Contains(agents, forbidden) {
			t.Errorf("legacy layout AGENTS.md contains %q:\n%s", forbidden, agents)
		}
	}
	if !strings.Contains(agents, "docs/agents/rules/README.md") {
		t.Errorf("legacy layout AGENTS.md lacks static rules index pointer:\n%s", agents)
	}
	rulesIndex := renderFile(t, files, "docs/agents/rules/README.md")
	if !strings.Contains(rulesIndex, "当前没有激活的能力规则包。") {
		t.Errorf("empty rules index lacks fixed empty-state text:\n%s", rulesIndex)
	}

	// A static external layout AGENTS.md that already points at the rules
	// index is preserved instead of being replaced by the embedded template.
	static := "# Custom agents\n- rules index: docs/agents/rules/README.md\n"
	if err := os.WriteFile(filepath.Join(layoutDir, "AGENTS.md"), []byte(static), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err = docs.Render(docs.Input{
		ProjectRoot: t.TempDir(),
		Module:      "example.com/demo",
		Project:     meta.Project{Name: "demo"},
		LayoutRoot:  layoutDir,
	})
	if err != nil {
		t.Fatalf("Render static layout: %v", err)
	}
	if agents := renderFile(t, files, "AGENTS.md"); !strings.Contains(agents, "# Custom agents") {
		t.Errorf("static external AGENTS.md was not preserved:\n%s", agents)
	}
}

func TestRenderGlossaryUsesLayoutSource(t *testing.T) {
	layoutDir := t.TempDir()
	source := "# 自定义术语\n\n## 领域服务\n\n项目自有定义。\n"
	if err := os.WriteFile(filepath.Join(layoutDir, "GLOSSARY.md"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := docs.Render(docs.Input{
		ProjectRoot: t.TempDir(),
		Module:      "example.com/demo",
		Project:     meta.Project{Name: "demo"},
		LayoutRoot:  layoutDir,
	})
	if err != nil {
		t.Fatalf("Render custom glossary: %v", err)
	}
	glossary := renderFile(t, files, "GLOSSARY.md")
	if !strings.Contains(glossary, "项目自有定义。") {
		t.Errorf("GLOSSARY.md did not use the layout source:\n%s", glossary)
	}
	if strings.Contains(glossary, "## preset（预设）") {
		t.Errorf("GLOSSARY.md leaked the embedded fallback instead of the layout source:\n%s", glossary)
	}
}
