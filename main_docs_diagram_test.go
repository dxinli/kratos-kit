package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/testtree"
)

func mermaidBlock(t *testing.T, architecture string) string {
	t.Helper()
	_, rest, ok := strings.Cut(architecture, "```mermaid\n")
	if !ok {
		t.Fatalf("architecture has no mermaid block:\n%s", architecture)
	}
	block, _, ok := strings.Cut(rest, "\n```")
	if !ok {
		t.Fatalf("architecture mermaid block is not closed:\n%s", architecture)
	}
	return block
}

func createProjectWithBlueprint(t *testing.T, base, name, preset, blueprint string, files map[string]string) string {
	t.Helper()
	target := filepath.Join(base, name)
	if blueprint != "" {
		writeMainFixture(t, target, "blueprint.toml", blueprint)
	}
	for rel, content := range files {
		writeMainFixture(t, target, rel, content)
	}
	t.Chdir(base)
	var stdout, stderr bytes.Buffer
	args := []string{"project", "new", target, "--module", "github.com/example/" + name, "--name", name, "--preset", preset, "--json"}
	code := executeWith(args, &stdout, &stderr, Deps{ToolRunner: &fakeToolRunner{writeArtifacts: true}, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("project new %s exit = %d; stderr:\n%s\nstdout:\n%s", name, code, stderr.String(), stdout.String())
	}
	return target
}

func TestArchitectureMermaidDiagramDefaultTopology(t *testing.T) {
	base := t.TempDir()
	target := createDocProject(t, base, false)
	architecture := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md"))
	got := mermaidBlock(t, architecture)
	want := `flowchart LR
  subgraph frontends[前端]
    fe_staff_web["staff-web<br/>react / web"]
  end
  subgraph interfaces[接入层 interface]
    if_staff["staff<br/>:8080"]
  end
  subgraph services[领域服务 service / admin]
    svc_fulfillment["fulfillment<br/>service :9004"]
    svc_ops["ops<br/>admin :9001"]
  end
  subgraph infra[数据组件与外部系统]
    ext_erp["erp<br/>http"]
    comp_postgres[("postgres")]
    comp_redis[("redis")]
    comp_rocketmq[("rocketmq")]
  end
  fe_staff_web -->|"依赖"| if_staff
  if_staff -.->|"组件"| comp_redis
  if_staff -->|"依赖"| svc_fulfillment
  if_staff -->|"依赖"| svc_ops
  svc_fulfillment -.->|"组件"| comp_postgres
  svc_fulfillment -.->|"组件"| comp_rocketmq
  svc_fulfillment -->|"依赖"| ext_erp
  svc_ops -.->|"组件"| comp_postgres
  %% TODO: fulfillment 调用关系未在 blueprint 声明
  %% TODO: ops 调用关系未在 blueprint 声明`
	if got != want {
		t.Errorf("mermaid diagram mismatch:\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}

	// Deterministic repeat render is byte-identical.
	t.Chdir(target)
	before := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md"))
	mustRunDocsRender(t, "--force", "--json")
	mustRunDocsRender(t, "--force", "--json")
	if after := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md")); after != before {
		t.Errorf("repeated render changed architecture.md")
	}
}

func TestArchitectureMermaidEmptyGroupsAndExplicitEmptyDepends(t *testing.T) {
	base := t.TempDir()
	blueprint := `schema = 1
preset = "minimal"

[[app]]
name = "catalog"
layer = "service"
port = 9003
components = []
depends_on = []
`
	target := createProjectWithBlueprint(t, base, "empty", "minimal", blueprint, nil)
	architecture := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md"))
	got := mermaidBlock(t, architecture)
	want := `flowchart LR
  subgraph services[领域服务 service / admin]
    svc_catalog["catalog<br/>service :9003"]
  end`
	if got != want {
		t.Errorf("mermaid diagram mismatch:\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
	if strings.Contains(got, "subgraph frontends") || strings.Contains(got, "subgraph interfaces") || strings.Contains(got, "subgraph infra") {
		t.Errorf("empty groups were not omitted:\n%s", got)
	}
	if strings.Contains(got, "%% TODO:") {
		t.Errorf("explicit empty depends_on emitted TODO comment:\n%s", got)
	}
	if !strings.Contains(architecture, "| `catalog` | service | `app/service/catalog` | 9003 | gRPC | 无 | TODO: 职责未在 blueprint 声明 | 无 |") {
		t.Errorf("app table does not render explicit no-deps as 无:\n%s", architecture)
	}
}

func TestArchitectureMermaidMinimalProjectHasNoGroups(t *testing.T) {
	base := t.TempDir()
	target := createMinimalProject(t, base)
	architecture := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md"))
	if got := mermaidBlock(t, architecture); got != "flowchart LR" {
		t.Errorf("minimal mermaid = %q, want flowchart LR", got)
	}
}

func TestArchitectureMermaidNoBlueprintEmitsTodoComments(t *testing.T) {
	base := t.TempDir()
	target := createDocProject(t, base, false)
	if err := os.Remove(filepath.Join(target, "blueprint.toml")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(target)
	mustRunDocsRender(t, "--force", "--json")
	architecture := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md"))
	got := mermaidBlock(t, architecture)
	for _, want := range []string{
		`if_staff["staff<br/>:8080"]`,
		`svc_fulfillment["fulfillment<br/>service :9004"]`,
		`svc_ops["ops<br/>admin :9001"]`,
		`comp_postgres[("postgres")]`,
		`if_staff -.->|"组件"| comp_redis`,
		`svc_ops -.->|"组件"| comp_postgres`,
		`%% TODO: fulfillment 调用关系未在 blueprint 声明`,
		`%% TODO: ops 调用关系未在 blueprint 声明`,
		`%% TODO: staff 调用关系未在 blueprint 声明`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no-blueprint diagram missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "fe_") || strings.Contains(got, "ext_") || strings.Contains(got, "subgraph frontends") {
		t.Errorf("no-blueprint diagram contains undeclared frontend/external nodes:\n%s", got)
	}
	// TODO comments come after every edge, sorted by object name.
	lastEdge := strings.LastIndex(got, "-->|")
	lastDash := strings.LastIndex(got, "-.->|")
	edgeEnd := max(lastEdge, lastDash)
	firstTodo := strings.Index(got, "%% TODO:")
	if firstTodo < edgeEnd {
		t.Errorf("TODO comment appears before edges:\n%s", got)
	}
	fulfillmentTodo := strings.Index(got, "%% TODO: fulfillment")
	opsTodo := strings.Index(got, "%% TODO: ops")
	staffTodo := strings.Index(got, "%% TODO: staff")
	if fulfillmentTodo < 0 || opsTodo < 0 || staffTodo < 0 || fulfillmentTodo >= opsTodo || opsTodo >= staffTodo {
		t.Errorf("TODO comments are not sorted by object name:\n%s", got)
	}
}

func TestArchitectureMermaidFrontendDependencyDeclarationStates(t *testing.T) {
	t.Run("undeclared frontend dependency", func(t *testing.T) {
		base := t.TempDir()
		blueprint := `schema = 1
preset = "default"

[[app]]
name = "staff"
layer = "interface"
port = 8080
components = []
depends_on = []
responsibility = "接入"

[[frontend]]
name = "web"
framework = "react"
kind = "web"
responsibility = "运营"
`
		target := createProjectWithBlueprint(t, base, "fundecl", "default", blueprint, nil)
		architecture := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md"))
		got := mermaidBlock(t, architecture)
		if !strings.Contains(got, `fe_web["web<br/>react / web"]`) {
			t.Errorf("diagram misses frontend node:\n%s", got)
		}
		if strings.Contains(got, "fe_web -->") {
			t.Errorf("undeclared frontend dependency drew an edge:\n%s", got)
		}
		if !strings.Contains(got, "%% TODO: web 调用关系未在 blueprint 声明") {
			t.Errorf("diagram misses frontend TODO comment:\n%s", got)
		}
		for _, want := range []string{"TODO: 前端依赖未在 blueprint 声明", "TODO: 未关联 ADR"} {
			if !strings.Contains(architecture, want) {
				t.Errorf("architecture missing %q:\n%s", want, architecture)
			}
		}
	})

	t.Run("explicit empty frontend dependency", func(t *testing.T) {
		base := t.TempDir()
		blueprint := `schema = 1
preset = "default"

[[app]]
name = "staff"
layer = "interface"
port = 8080
components = []
depends_on = []
responsibility = "接入"

[[frontend]]
name = "web"
framework = "react"
kind = "web"
depends_on = []
responsibility = "运营"
`
		target := createProjectWithBlueprint(t, base, "fempty", "default", blueprint, nil)
		architecture := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md"))
		got := mermaidBlock(t, architecture)
		if strings.Contains(got, "fe_web -->") || strings.Contains(got, "%% TODO: web") {
			t.Errorf("explicit empty frontend depends_on emitted edge or TODO:\n%s", got)
		}
		if !strings.Contains(architecture, "| `web` | react | web | 无 | 运营 | TODO: 未关联 ADR | 无 |") {
			t.Errorf("frontend table does not show 无 for explicit empty deps:\n%s", architecture)
		}
	})
}

func TestArchitectureFrontendContractConsumptionView(t *testing.T) {
	base := t.TempDir()
	target := createDocProject(t, base, false)
	architecture := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md"))
	for _, want := range []string{
		"| 前端 | 框架 | 类型 | 依赖接口应用 | 职责 | ADR | 契约消费 |",
		"| `staff-web` | react | web | staff | 运营后台 | TODO: 未关联 ADR | `staff-web` → `staff` → `api/staff/v1/*.proto` |",
	} {
		if !strings.Contains(architecture, want) {
			t.Errorf("architecture missing frontend contract consumption %q:\n%s", want, architecture)
		}
	}
	// Frontends are declaration-only: no frontend project files are generated.
	for _, rel := range []string{"clients/staff-web", "frontend/staff-web", "web/staff-web"} {
		if _, err := os.Stat(filepath.Join(target, filepath.FromSlash(rel))); err == nil {
			t.Errorf("frontend declaration generated %s", rel)
		}
	}
}

func TestArchitectureADRAssociationWithFrontmatter(t *testing.T) {
	base := t.TempDir()
	blueprint := strings.Replace(sampleBlueprint, `responsibility = "运营后台"
`, `responsibility = "运营后台"
adrs = ["0002"]
`, 1)
	files := map[string]string{
		"docs/adr/0001-arch.md": `---
id: "0001"
title: "履约架构"
status: accepted
scope: ["fulfillment"]
supersedes: []
---

# ADR 0001
`,
		"docs/adr/0002-ui.md": `---
id: "0002"
title: "前端架构"
status: proposed
scope: ["frontend"]
---

# ADR 0002
`,
	}
	target := createProjectWithBlueprint(t, base, "xianke", "default", blueprint, files)
	architecture := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md"))
	for _, want := range []string{
		"[ADR 0001 履约架构 (accepted)](../adr/0001-arch.md)",
		"[ADR 0002 前端架构 (proposed)](../adr/0002-ui.md)",
		"| 0001 | 履约架构 | accepted | [docs/adr/0001-arch.md](../adr/0001-arch.md) |",
		"| 0002 | 前端架构 | proposed | [docs/adr/0002-ui.md](../adr/0002-ui.md) |",
	} {
		if !strings.Contains(architecture, want) {
			t.Errorf("architecture missing ADR association %q:\n%s", want, architecture)
		}
	}
}

func TestArchitectureADRRenderingToleratesFreeFormMissingAndInvalidFrontmatter(t *testing.T) {
	t.Run("free-form linked without metadata", func(t *testing.T) {
		base := t.TempDir()
		target := createDocProject(t, base, false)
		architecture := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md"))
		if !strings.Contains(architecture, "[ADR 0001](../adr/0001-arch.md)") {
			t.Errorf("free-form ADR was not linked without title/status:\n%s", architecture)
		}
		if strings.Contains(architecture, "ADR 0001 (") || strings.Contains(architecture, "ADR 0001 -") {
			t.Errorf("free-form ADR rendered invented metadata:\n%s", architecture)
		}
	})

	t.Run("removed ADR reference renders TODO without broken link", func(t *testing.T) {
		base := t.TempDir()
		target := createDocProject(t, base, false)
		if err := os.Remove(filepath.Join(target, "docs/adr/0001-arch.md")); err != nil {
			t.Fatal(err)
		}
		writeMainFixture(t, target, "blueprint.toml", strings.Replace(sampleBlueprint, "adrs = [\"0001\"]\n", "", 1))
		t.Chdir(target)
		mustRunDocsRender(t, "--force", "--json")
		architecture := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md"))
		if strings.Contains(architecture, "0001-arch.md") {
			t.Errorf("missing ADR rendered a broken link:\n%s", architecture)
		}
		fulfillmentRow := ""
		for line := range strings.SplitSeq(architecture, "\n") {
			if strings.HasPrefix(line, "| `fulfillment` |") {
				fulfillmentRow = line
				break
			}
		}
		if !strings.Contains(fulfillmentRow, "TODO: 未关联 ADR") {
			t.Errorf("missing ADR row lacks TODO marker: %q", fulfillmentRow)
		}
	})

	t.Run("invalid frontmatter does not fail rendering", func(t *testing.T) {
		base := t.TempDir()
		target := createDocProject(t, base, false)
		writeMainFixture(t, target, "docs/adr/0001-arch.md", "---\nid: \"0001\"\ntitle: \"broken\nstatus: nope\nscope: []\n---\n")
		t.Chdir(target)
		mustRunDocsRender(t, "--force", "--json")
		architecture := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md"))
		if !strings.Contains(architecture, "[ADR 0001](../adr/0001-arch.md)") {
			t.Errorf("invalid frontmatter ADR was not linked as an existing file:\n%s", architecture)
		}
	})
}

func TestArchitectureNodeIDCollisionsAndLabelEscaping(t *testing.T) {
	base := t.TempDir()
	target := createMinimalProject(t, base)
	writeMainFixture(t, target, "kratos-kit.toml", `schema = 1

[project]
name = "bare"
layout = "builtin"
preset = "minimal"

[[app]]
name = "staff-web"
layer = "interface"
port = 8080
image = "example/staff-web"

[[app]]
name = "staff_web"
layer = "interface"
port = 8081
image = "example/staff_web"

[[app]]
name = "a\"b<c>\\d"
layer = "interface"
port = 8082
image = "example/weird"
`)
	t.Chdir(target)
	mustRunDocsRender(t, "--force", "--json")
	architecture := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md"))
	got := mermaidBlock(t, architecture)
	for _, want := range []string{
		`if_staff_web["staff-web<br/>:8080"]`,
		`if_staff_web_2["staff_web<br/>:8081"]`,
		`if_a_b_c__d["a#quot;b#lt;c#gt;#92;d<br/>:8082"]`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("diagram missing collision/escaping node %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, `"a"b<c>\d`) {
		t.Errorf("diagram contains unescaped label:\n%s", got)
	}
	// Nodes within a subgraph are sorted by object name.
	weird := strings.Index(got, "a#quot;")
	web := strings.Index(got, "if_staff_web[")
	web2 := strings.Index(got, "if_staff_web_2[")
	if weird < 0 || web < 0 || web2 < 0 || weird >= web || web >= web2 {
		t.Errorf("interface nodes not sorted by name:\n%s", got)
	}
}

func TestDocsRenderArchitectureGolden(t *testing.T) {
	repoRoot, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	base := t.TempDir()
	blueprint := strings.Replace(sampleBlueprint, `responsibility = "运营后台"
`, `responsibility = "运营后台"
adrs = ["0002"]
`, 1)
	files := map[string]string{
		"docs/adr/0001-arch.md": `---
id: "0001"
title: "履约架构"
status: accepted
scope: ["fulfillment"]
supersedes: []
---

# ADR 0001
`,
		"docs/adr/0002-ui.md": `---
id: "0002"
title: "前端架构"
status: proposed
scope: ["frontend"]
---

# ADR 0002
`,
	}
	target := createProjectWithBlueprint(t, base, "xianke", "default", blueprint, files)
	architecture := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md"))
	isolated := t.TempDir()
	writeMainFixture(t, isolated, "docs/spec/architecture.md", architecture)
	got := testtree.Render(t, isolated, "go test . -run TestDocsRenderArchitectureGolden -update")
	testtree.Compare(t, filepath.Join(repoRoot, "testdata", "golden", "docs-render-architecture.txt"), got)
}

func TestArchitectureADRReferenceSlugMatchesExactFile(t *testing.T) {
	base := t.TempDir()
	target := createDocProject(t, base, false)
	writeMainFixture(t, target, "docs/adr/0001-arch-extra.md", "# extra file sorted before exact match\n")
	writeMainFixture(t, target, "blueprint.toml", strings.Replace(sampleBlueprint, `adrs = ["0001"]`, `adrs = ["0001-arch"]`, 1))
	t.Chdir(target)
	mustRunDocsRender(t, "--force", "--json")
	architecture := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md"))
	if !strings.Contains(architecture, "(../adr/0001-arch.md)") {
		t.Errorf("slug reference did not resolve to the exact ADR file:\n%s", architecture)
	}
	if strings.Contains(architecture, "0001-arch-extra.md") {
		t.Errorf("slug reference matched a longer slug file:\n%s", architecture)
	}
}
