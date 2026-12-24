package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/docs"
	"github.com/dxinli/kratos-kit/internal/rulepack"
)

// TestFinalGeneratedProjectConsistencyAndAbsence is the final acceptance guard
// for generated consumer projects: managed outputs carry ownership headers,
// AGENTS.md routes exactly the static core rules and links the rules index,
// docs/agents/rules/README.md indexes the active packs with the task map,
// GLOSSARY carries the consumer terms, the architecture references real
// ADRs/frontends/TODOs, and no producer input (preset source, templates, slot
// markers, conditional rules, inactive packs, kit-division prose) leaks.
func TestFinalGeneratedProjectConsistencyAndAbsence(t *testing.T) {
	activePacks := []string{"service-data", "messaging", "interface-client", "api-policies"}
	t.Run("default project", func(t *testing.T) {
		base := t.TempDir()
		target := createDocProject(t, base, false)
		managed := docs.ManagedPaths(activePacks)
		assertOwnedManagedDocs(t, target, managed)

		assertNoGeneratedProducerInputs(t, target)
		forbidden := []string{
			"kratos-kit:", "<!-- kratos-kit:", "模板与 kratos-kit 的分工", "模板、应用骨架与组件的分工",
			"尚未生成", "由 kratos-kit 发布版本", "若安装", "如果安装", "只有安装", "只有使用",
			"preset.toml", "/presets/", "builtin", "{{policy:", "internal/preset", "internal/rulepack",
			"preset = \"default\"", "preset = \"minimal\"",
		}
		assertNoDocLeaks(t, target, managed, forbidden...)
		assertActivePacksRendered(t, target, activePacks)
		assertDevFragments(t, target, []string{
			"postgres.env", "postgres.sh", "postgres.yml",
			"redis.yml", "rocketmq.yml", "sqlc.sh",
		})
		assertAgentsCoreRoutes(t, target)
		if got := referencedPacks(readMainFile(t, filepath.Join(target, "AGENTS.md"))); len(got) != 0 {
			t.Errorf("AGENTS.md references packs %v, want none", got)
		}
		if got := referencedPacks(readMainFile(t, filepath.Join(target, "docs/agents/rules/README.md"))); !reflect.DeepEqual(got, activePacks) {
			t.Errorf("rules README references packs %v, want %v", got, activePacks)
		}

		glossary := readMainFile(t, filepath.Join(target, "GLOSSARY.md"))
		for _, heading := range []string{
			"## preset（预设）", "## blueprint（蓝图）", "## 核心规则", "## 能力规则包",
			"## 生效规则包", "## 受管文档", "## 项目元数据", "## 装配缝",
			"## 业务拒绝", "## 传输失败",
		} {
			if !strings.Contains(glossary, heading) {
				t.Errorf("rendered GLOSSARY.md lacks %q", heading)
			}
		}
		for _, heading := range []string{"## 项目模板", "## 激活规则包", "## 消费者文档"} {
			if strings.Contains(glossary, heading) {
				t.Errorf("rendered GLOSSARY.md contains kit-side term %q", heading)
			}
		}

		architecture := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md"))
		for _, want := range []string{
			"```mermaid\nflowchart LR",
			"fe_staff_web[\"staff-web<br/>react / web\"]",
			"[ADR 0001](../adr/0001-arch.md)",
			"TODO: 数据所有权未在 blueprint 声明",
			"TODO: 调用关系未在 blueprint 声明",
			"%% TODO: fulfillment 调用关系未在 blueprint 声明",
		} {
			if !strings.Contains(architecture, want) {
				t.Errorf("rendered architecture.md lacks %q", want)
			}
		}

		// Generated project-management cross-references must point at the
		// current architecture section layout (the diagram shifted sections).
		pm := readMainFile(t, filepath.Join(target, "docs/spec/project-management.md"))
		for _, want := range []string{
			"layer` 的含义与 `admin` 行为见 [`GLOSSARY.md`](../../GLOSSARY.md) 与 [`architecture.md`](./architecture.md) §3",
			"运行时配置结构与校验见 [`architecture.md`](./architecture.md) §8 与 §12",
			"生成物由 `make gen`（proto/配置 → 组件生成器 → wire）",
			"生成流程见 [`architecture.md`](./architecture.md) §12",
		} {
			if !strings.Contains(pm, want) {
				t.Errorf("rendered project-management.md lacks %q:\n%s", want, pm)
			}
		}
	})

	t.Run("partial activation", func(t *testing.T) {
		blueprint := `schema = 1
preset = "minimal"

[[app]]
name = "svc"
layer = "service"
port = 9001
components = ["postgres"]

[[app]]
name = "gate"
layer = "interface"
port = 8080
components = []
`
		target := createProjectWithBlueprint(t, t.TempDir(), "partial", "minimal", blueprint, nil)
		active := []string{"service-data", "interface-client"}
		managed := docs.ManagedPaths(active)
		assertOwnedManagedDocs(t, target, managed)
		assertNoGeneratedProducerInputs(t, target)
		assertActivePacksRendered(t, target, active)
		assertDevFragments(t, target, []string{"postgres.env", "postgres.sh", "postgres.yml"})
		assertAgentsCoreRoutes(t, target)
		if got := referencedPacks(readMainFile(t, filepath.Join(target, "AGENTS.md"))); len(got) != 0 {
			t.Errorf("AGENTS.md references packs %v, want none", got)
		}
		if got := referencedPacks(readMainFile(t, filepath.Join(target, "docs/agents/rules/README.md"))); !reflect.DeepEqual(got, active) {
			t.Errorf("rules README references packs %v, want %v", got, active)
		}
		assertNoDocLeaks(t, target, managed,
			"messaging", "api-policies", "RocketMQ", "outbox", "POLICY-", "MQ-", "{{policy:",
			"kratos-kit:", "模板与 kratos-kit 的分工", "尚未生成",
		)
	})
}

func assertNoGeneratedProducerInputs(t *testing.T, root string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		base := filepath.Base(rel)
		for _, forbidden := range []string{
			"preset.toml", "internal/preset", "internal/rulepack", "internal/component/catalog",
			"presets/", "docs/architecture.md.tmpl",
		} {
			if base == forbidden || strings.Contains(rel, forbidden) {
				t.Errorf("generated project contains producer input path %s (matched %q)", rel, forbidden)
			}
		}
		if strings.HasSuffix(base, ".tmpl") {
			t.Errorf("generated project contains template source %s", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk generated project: %v", err)
	}
}

// assertDevFragments asserts that deploy/compose/dev contains exactly the
// dev contributions of the installed components.
func assertDevFragments(t *testing.T, root string, want []string) {
	t.Helper()
	dir := filepath.Join(root, "deploy", "compose", "dev")
	entries, err := os.ReadDir(dir)
	if len(want) == 0 {
		if err != nil && !os.IsNotExist(err) {
			t.Errorf("read dev fragments dir: %v", err)
		}
		if len(entries) != 0 {
			t.Errorf("project has dev fragments %v without installed components", entries)
		}
		return
	}
	if err != nil {
		t.Fatalf("read dev fragments dir: %v", err)
	}
	got := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			got = append(got, entry.Name())
		}
	}
	slices.Sort(got)
	want = slices.Clone(want)
	slices.Sort(want)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("dev fragments = %v, want %v", got, want)
	}
}

func assertAgentsCoreRoutes(t *testing.T, root string) {
	t.Helper()
	agents := readMainFile(t, filepath.Join(root, "AGENTS.md"))
	for _, want := range []string{
		"@docs/agents/rules/coding.md",
		"@docs/agents/rules/engineering.md",
		"@docs/agents/rules/adr.md",
		"| 应用/组件/协议/配置/测试/错误模型/命名/依赖方向 | 核心 `coding.md` |",
		"| 构建/工具链/CI/环境/协作 | 核心 `engineering.md` |",
		"| 决策记录、ADR 触发与格式 | 核心 `adr.md` |",
		"docs/agents/rules/README.md",
	} {
		if !strings.Contains(agents, want) {
			t.Errorf("AGENTS.md lacks core routing %q", want)
		}
	}
}

func referencedPacks(text string) []string {
	out := []string{}
	for _, pack := range rulepack.All() {
		if strings.Contains(text, docs.PackPath(pack)) || strings.Contains(text, "packs/"+pack+".md") || strings.Contains(text, "`"+pack+"`") {
			out = append(out, pack)
		}
	}
	return out
}

var markdownLinkRE = regexp.MustCompile(`\[[^\]]*\]\(([^)]+)\)`)

// TestFinalSpecsAndDocsConsistency checks the kit-side documentation contract:
// relative links resolve, every implementation spec is listed in the domain
// router, documented commands/flags exist in the root command tree, managed
// outputs are documented, the migration guide is linked, and stale
// ticket-numbered intermediate notes are gone.
func TestFinalSpecsAndDocsConsistency(t *testing.T) {
	t.Run("relative links resolve", func(t *testing.T) {
		files := []string{"CLAUDE.md", "GLOSSARY.md"}
		for _, root := range []string{"docs", ".claude/rules", "layout"} {
			err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if !d.IsDir() && strings.HasSuffix(path, ".md") {
					files = append(files, filepath.ToSlash(path))
				}
				return nil
			})
			if err != nil {
				t.Fatalf("walk %s: %v", root, err)
			}
		}
		for _, file := range files {
			data, err := os.ReadFile(filepath.FromSlash(file))
			if err != nil {
				t.Fatalf("read %s: %v", file, err)
			}
			for _, match := range markdownLinkRE.FindAllStringSubmatch(string(data), -1) {
				link := strings.TrimSpace(match[1])
				if link == "" || strings.HasPrefix(link, "http://") || strings.HasPrefix(link, "https://") ||
					strings.HasPrefix(link, "mailto:") || strings.HasPrefix(link, "#") {
					continue
				}
				target, _, _ := strings.Cut(link, "#")
				if target == "" {
					continue
				}
				// layout/AGENTS.md is a template source: the metadata link is
				// resolved in the generated project, not in layout/ itself.
				if file == "layout/AGENTS.md" && target == "./kratos-kit.toml" {
					continue
				}
				resolved := filepath.Clean(filepath.Join(filepath.Dir(filepath.FromSlash(file)), filepath.FromSlash(target)))
				if _, err := os.Stat(resolved); err != nil {
					t.Errorf("%s has unresolved relative link %q (resolved %s): %v", file, link, resolved, err)
				}
			}
		}
	})

	t.Run("domain docs list all specs", func(t *testing.T) {
		data, err := os.ReadFile(filepath.Join("docs", "agents", "domain.md"))
		if err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(filepath.Join("docs", "spec"))
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
				continue
			}
			count++
			if !strings.Contains(string(data), entry.Name()) {
				t.Errorf("docs/agents/domain.md does not list spec %s", entry.Name())
			}
		}
		if count == 0 {
			t.Fatal("no specs found under docs/spec")
		}
	})

	t.Run("documented commands and flags exist", func(t *testing.T) {
		data, err := os.ReadFile(filepath.Join("docs", "REQUIREMENTS.md"))
		if err != nil {
			t.Fatal(err)
		}
		root := newRootCmd(NewDeps())
		flagRE := regexp.MustCompile(`--[a-z0-9][a-z0-9-]*`)
		for _, line := range requirementCommands(t, string(data)) {
			fields := strings.Fields(strings.TrimPrefix(line, "kratos-kit "))
			var path []string
			for _, field := range fields {
				if strings.HasPrefix(field, "-") || strings.HasPrefix(field, "<") ||
					strings.HasPrefix(field, "[") || strings.HasPrefix(field, "(") {
					break
				}
				path = append(path, field)
			}
			if len(path) == 0 {
				t.Fatalf("documented command has no command path: %q", line)
			}
			cmd := root
			for _, name := range path {
				cmd = findSubcommand(cmd, name)
				if cmd == nil {
					t.Errorf("documented command path %q (from %q) is missing from the root command tree", strings.Join(path, " "), line)
					break
				}
			}
			if cmd == nil || cmd == root {
				continue
			}
			for _, flag := range flagRE.FindAllString(line, -1) {
				name := strings.TrimPrefix(flag, "--")
				if cmd.Flags().Lookup(name) == nil && cmd.PersistentFlags().Lookup(name) == nil {
					t.Errorf("documented flag %s for %q is not defined on %s", flag, line, cmd.CommandPath())
				}
			}
		}
	})

	t.Run("managed outputs and rule packs are documented", func(t *testing.T) {
		renderSpec, err := os.ReadFile(filepath.Join("docs", "spec", "docs-render.md"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range docs.ManagedPaths(nil) {
			if !strings.Contains(string(renderSpec), path) {
				t.Errorf("docs/spec/docs-render.md does not document managed path %s", path)
			}
		}
		ruleSpec, err := os.ReadFile(filepath.Join("docs", "spec", "rule-packs.md"))
		if err != nil {
			t.Fatal(err)
		}
		for _, pack := range rulepack.All() {
			if !strings.Contains(string(ruleSpec), pack) {
				t.Errorf("docs/spec/rule-packs.md does not document capability pack %s", pack)
			}
		}
	})

	t.Run("migration guide exists and is linked", func(t *testing.T) {
		info, err := os.Stat(filepath.Join("docs", "migration.md"))
		if err != nil {
			t.Fatalf("docs/migration.md missing: %v", err)
		}
		if info.Size() == 0 {
			t.Fatal("docs/migration.md is empty")
		}
		for _, file := range []string{
			"CLAUDE.md",
			filepath.Join("docs", "REQUIREMENTS.md"),
			filepath.Join("docs", "spec", "metadata.md"),
			filepath.Join("docs", "spec", "docs-render.md"),
		} {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), "migration.md") {
				t.Errorf("%s does not link docs/migration.md", file)
			}
		}
	})

	t.Run("no stale ticket-numbered notes", func(t *testing.T) {
		entries, err := os.ReadDir(filepath.Join("docs", "spec"))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
				continue
			}
			data, err := os.ReadFile(filepath.Join("docs", "spec", entry.Name()))
			if err != nil {
				t.Fatal(err)
			}
			text := string(data)
			for _, stale := range []string{"实现澄清（#", "（#74 完成）", "#72 §", "#73 已按"} {
				if strings.Contains(text, stale) {
					t.Errorf("docs/spec/%s contains stale intermediate note %q", entry.Name(), stale)
				}
			}
		}
	})
}

// requirementCommands returns the joined command lines from the syntax block
// in docs/REQUIREMENTS.md.
func requirementCommands(t *testing.T, requirements string) []string {
	t.Helper()
	_, rest, ok := strings.Cut(requirements, "## 3. 命令语法")
	if !ok {
		t.Fatal("docs/REQUIREMENTS.md lacks the command syntax section")
	}
	_, block, ok := strings.Cut(rest, "```text\n")
	if !ok {
		t.Fatal("docs/REQUIREMENTS.md lacks the syntax code block")
	}
	block, _, ok = strings.Cut(block, "\n```")
	if !ok {
		t.Fatal("docs/REQUIREMENTS.md syntax code block is not closed")
	}
	var commands []string
	var current string
	flush := func() {
		if current != "" {
			commands = append(commands, current)
			current = ""
		}
	}
	for raw := range strings.SplitSeq(block, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "kratos-kit ") {
			flush()
			current = line
			continue
		}
		if current != "" {
			current += " " + line
		}
	}
	flush()
	if len(commands) == 0 {
		t.Fatal("no commands found in docs/REQUIREMENTS.md syntax block")
	}
	return commands
}

// TestFinalLegacyAndOldMetadataCompatibility pins the opt-in migration
// contract: an old project created with an external layout and schema=1
// metadata (no preset) keeps working with existing commands, docs stay
// untouched unless docs render is explicitly run, an explicit --preset opts
// in and records the source, consumer docs remain intact, and --resume stays
// compatible with preset projects.
func TestFinalLegacyAndOldMetadataCompatibility(t *testing.T) {
	base := t.TempDir()
	layout := newOrchestrationLayout(t, filepath.Join(base, "layout"))
	target := filepath.Join(base, "oldproj")

	var outBuf, errBuf bytes.Buffer
	code := executeWith([]string{
		"project", "new", target,
		"--layout", layout,
		"--module", "github.com/example/oldproj",
	}, &outBuf, &errBuf, Deps{ToolRunner: &fakeToolRunner{}, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("legacy project new exit = %d; stderr:\n%s", code, errBuf.String())
	}
	if !strings.Contains(outBuf.String(), "Layout: local") {
		t.Errorf("legacy summary = %q, want original layout summary fields", outBuf.String())
	}
	rec, err := metaLoad(target)
	if err != nil {
		t.Fatalf("load legacy metadata: %v", err)
	}
	if rec.Project.Layout != "../layout" || rec.Project.Preset != "" {
		t.Errorf("legacy metadata project = %+v, want external layout without preset", rec.Project)
	}
	legacyManaged := docs.ManagedPaths(nil)
	assertOwnedManagedDocs(t, target, legacyManaged)
	if strings.Contains(readMainFile(t, filepath.Join(target, "AGENTS.md")), "kratos-kit:") {
		t.Errorf("legacy AGENTS.md kept template slot markers")
	}
	if _, err := os.Stat(filepath.Join(target, "docs", "agents", "rules", "packs")); !os.IsNotExist(err) {
		t.Errorf("legacy project has rule pack directory: %v", err)
	}

	// Consumer custom docs and free-form ADR must survive every old command.
	writeMainFixture(t, target, "docs/spec/data-model.md", "# consumer data model\n")
	writeMainFixture(t, target, "docs/adr/9999-free.md", "# free-form ADR without frontmatter\n")
	t.Chdir(target)

	stdout, stderr, code := runRootAt(t, nil, "app", "list", "--check", "--json")
	if code != 0 {
		t.Fatalf("old project app list --check exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr, stdout)
	}
	before := docsFingerprint(t, target)

	if _, stderr, code := runRootAt(t, &fakeToolRunner{writeArtifacts: true},
		"app", "new", "oldsvc", "--service", "--grpc-port", "9005", "--image-prefix", "oldproj"); code != 0 {
		t.Fatalf("old project app new exit = %d; stderr:\n%s", code, stderr)
	}
	if docsFingerprint(t, target) != before {
		t.Errorf("app new modified old project docs")
	}
	if rec, err := metaLoad(target); err != nil || rec.Project.Preset != "" {
		t.Errorf("app new changed old metadata preset: %+v %v", rec.Project, err)
	}

	stdout, stderr, code = runRootAt(t, nil, "docs", "check", "--adr", "--json")
	if code != 0 {
		t.Fatalf("old project docs check exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, `"checked": 0`) || !strings.Contains(stdout, `"errors": []`) {
		t.Errorf("old project docs check output = %s, want free-form ADR skipped", stdout)
	}
	if docsFingerprint(t, target) != before {
		t.Errorf("docs check modified old project docs")
	}

	// Without explicit --preset, docs render is a no-op failure with guidance.
	stdout, _, code = runRootAt(t, nil, "docs", "render", "--dry-run", "--json")
	if code == 0 {
		t.Fatalf("old project docs render without preset exited 0:\n%s", stdout)
	}
	failure := decodeDocsRenderError(t, stdout)
	if failure.Error.Code != "invalid_preset" || !strings.Contains(failure.Error.Message, "docs render --preset") {
		t.Errorf("old project docs render failure = %+v", failure.Error)
	}
	if docsFingerprint(t, target) != before {
		t.Errorf("failed old project docs render modified docs")
	}

	// Explicit opt-in records the preset source and adds only active outputs.
	// Existing managed docs are skipped by default, so the old AGENTS.md and
	// rules index are preserved until the consumer explicitly requests --force.
	agentsBefore := readMainFile(t, filepath.Join(target, "AGENTS.md"))
	rulesIndexBefore := readMainFile(t, filepath.Join(target, "docs/agents/rules/README.md"))
	out := decodeDocsRender(t, mustRunDocsRender(t, "--preset", "default", "--json"))
	if !reflect.DeepEqual(out.Packs, []string{"api-policies"}) {
		t.Errorf("opt-in packs = %v, want [api-policies]", out.Packs)
	}
	rec, err = metaLoad(target)
	if err != nil {
		t.Fatalf("load opt-in metadata: %v", err)
	}
	if rec.Project.Preset != "default" || rec.Project.PresetRef != "" || rec.Project.PresetCommit != "" {
		t.Errorf("opt-in metadata project = %+v, want builtin default preset", rec.Project)
	}
	packPath := filepath.Join(target, filepath.FromSlash(docs.PackPath("api-policies")))
	packData, err := os.ReadFile(packPath)
	if err != nil {
		t.Fatalf("opt-in render did not create api-policies pack: %v", err)
	}
	if !docs.HasOwnershipHeader(packData) {
		t.Errorf("opt-in pack lacks ownership header")
	}
	projecttestMustFile(t, target, "docs/spec/data-model.md", "# consumer data model\n")
	projecttestMustFile(t, target, "docs/adr/9999-free.md", "# free-form ADR without frontmatter\n")
	if got := readMainFile(t, filepath.Join(target, "AGENTS.md")); got != agentsBefore {
		t.Errorf("default opt-in overwrote existing AGENTS.md")
	}
	if got := readMainFile(t, filepath.Join(target, "docs/agents/rules/README.md")); got != rulesIndexBefore {
		t.Errorf("default opt-in overwrote existing rules README")
	}
	if !strings.Contains(readMainFile(t, filepath.Join(target, "docs/agents/rules/README.md")), "`packs/api-policies.md`") {
		decodeDocsRender(t, mustRunDocsRender(t, "--force", "--json"))
		if !strings.Contains(readMainFile(t, filepath.Join(target, "docs/agents/rules/README.md")), "`packs/api-policies.md`") {
			t.Errorf("--force render did not route api-policies in rules README")
		}
		projecttestMustFile(t, target, "docs/spec/data-model.md", "# consumer data model\n")
		projecttestMustFile(t, target, "docs/adr/9999-free.md", "# free-form ADR without frontmatter\n")
	}

	// Conflicting explicit preset fails without changing metadata or docs.
	metaBefore := readMainFile(t, filepath.Join(target, "kratos-kit.toml"))
	docsBefore := docsFingerprint(t, target)
	stdout, _, code = runRootAt(t, nil, "docs", "render", "--preset", "minimal", "--json")
	if code == 0 {
		t.Fatalf("conflicting preset render exited 0:\n%s", stdout)
	}
	failure = decodeDocsRenderError(t, stdout)
	if failure.Error.Code != "invalid_preset" {
		t.Errorf("conflict error.code = %q, want invalid_preset", failure.Error.Code)
	}
	if readMainFile(t, filepath.Join(target, "kratos-kit.toml")) != metaBefore || docsFingerprint(t, target) != docsBefore {
		t.Errorf("conflicting preset changed old project state")
	}

	// --resume remains a no-op on a completed preset project with no apps.
	baseMinimal := t.TempDir()
	minimalTarget := createMinimalProject(t, baseMinimal)
	beforeResume := snapshotTree(t, minimalTarget)
	stdout, stderr, code = runRootAt(t, &fakeToolRunner{writeArtifacts: true},
		"project", "new", minimalTarget,
		"--module", "github.com/example/bare",
		"--name", "bare",
		"--preset", "minimal",
		"--resume", "--json",
	)
	if code != 0 {
		t.Fatalf("minimal resume exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr, stdout)
	}
	resumed := decodeProjectNew(t, stdout)
	statuses := stepStatuses(resumed)
	if statuses["skeleton"] != "satisfied" || statuses["docs:render"] != "satisfied" {
		t.Errorf("minimal resume statuses = %v, want satisfied skeleton and docs", statuses)
	}
	if after := snapshotTree(t, minimalTarget); after != beforeResume {
		t.Errorf("minimal resume modified the completed project")
	}
}
