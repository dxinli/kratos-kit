package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/docs"
	"github.com/dxinli/kratos-kit/internal/rulepack"
)

type docsRenderResultJSON struct {
	OK        bool                 `json:"ok"`
	Project   docsRenderProject    `json:"project"`
	Preset    *blueprintPresetJSON `json:"preset"`
	Packs     []string             `json:"packs"`
	Blueprint string               `json:"blueprint"`
	Files     []projectNewDocJSON  `json:"files"`
	Stale     []string             `json:"stale"`
	Warnings  []string             `json:"warnings"`
}

type docsRenderProject struct {
	Dir  string `json:"dir"`
	Name string `json:"name"`
}

type docsRenderFailureJSON struct {
	OK    bool `json:"ok"`
	Error struct {
		Code    string               `json:"code"`
		Message string               `json:"message"`
		Details []blueprintErrorJSON `json:"details"`
	} `json:"error"`
}

func runDocsRenderAt(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	return runMainAt(t, &fakeToolRunner{}, nil, append([]string{"docs", "render"}, args...)...)
}

func mustRunDocsRender(t *testing.T, args ...string) string {
	t.Helper()
	stdout, stderr, code := runDocsRenderAt(t, args...)
	if code != 0 {
		t.Fatalf("docs render %s exit code = %d, want 0; stderr:\n%s\nstdout:\n%s", strings.Join(args, " "), code, stderr, stdout)
	}
	return stdout
}

func decodeDocsRender(t *testing.T, stdout string) docsRenderResultJSON {
	t.Helper()
	var out docsRenderResultJSON
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("docs render --json is not valid JSON: %v\n%s", err, stdout)
	}
	if !out.OK {
		t.Fatalf("docs render ok = false:\n%s", stdout)
	}
	return out
}

func decodeDocsRenderError(t *testing.T, stdout string) docsRenderFailureJSON {
	t.Helper()
	var out docsRenderFailureJSON
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("docs render --json failure is not valid JSON: %v\n%s", err, stdout)
	}
	if out.OK {
		t.Fatalf("failure JSON has ok=true:\n%s", stdout)
	}
	return out
}

// createDocProject builds a complete default-preset project from the sample
// blueprint through the root seam with a fake tool runner.
func createDocProject(t *testing.T, base string, seedConsumerADRReadme bool) string {
	t.Helper()
	target := filepath.Join(base, "xianke")
	writeMainFixture(t, target, "blueprint.toml", sampleBlueprint)
	writeMainFixture(t, target, "docs/adr/0001-arch.md", "# ADR 0001\n")
	if seedConsumerADRReadme {
		writeMainFixture(t, target, "docs/adr/README.md", "# consumer adr readme\n")
	}
	t.Chdir(base)
	var stdout, stderr bytes.Buffer
	code := executeWith([]string{
		"project", "new", target,
		"--module", "github.com/example/xianke",
		"--name", "xianke",
		"--preset", "default",
		"--json",
	}, &stdout, &stderr, Deps{ToolRunner: &fakeToolRunner{writeArtifacts: true}, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("create project exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}
	return target
}

func createMinimalProject(t *testing.T, base string) string {
	t.Helper()
	target := filepath.Join(base, "bare")
	t.Chdir(base)
	var stdout, stderr bytes.Buffer
	code := executeWith([]string{
		"project", "new", target,
		"--module", "github.com/example/bare",
		"--name", "bare",
		"--preset", "minimal",
		"--json",
	}, &stdout, &stderr, Deps{ToolRunner: &fakeToolRunner{writeArtifacts: true}, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("create minimal project exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}
	return target
}

func createLegacyProject(t *testing.T, base string) string {
	t.Helper()
	target := filepath.Join(base, "legacy")
	t.Chdir(base)
	var stdout, stderr bytes.Buffer
	code := executeWith([]string{
		"project", "new", target,
		"--module", "github.com/example/legacy",
	}, &stdout, &stderr, Deps{ToolRunner: &fakeToolRunner{}, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("legacy project new exit = %d; stderr:\n%s", code, stderr.String())
	}
	return target
}

// docsFingerprint hashes the docs tree plus the root managed docs, so tests
// can assert documentation was not touched.
func docsFingerprint(t *testing.T, root string) string {
	t.Helper()
	var entries []string
	record := func(path string) {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatalf("rel %s: %v", path, err)
		}
		rel = filepath.ToSlash(rel)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat %s: %v", rel, err)
		}
		if info.IsDir() {
			entries = append(entries, "D "+rel)
			return
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		sum := sha256.Sum256(data)
		entries = append(entries, "F "+rel+" "+hex.EncodeToString(sum[:]))
	}
	_ = filepath.WalkDir(filepath.Join(root, "docs"), func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		record(path)
		return nil
	})
	for _, rel := range []string{"AGENTS.md", "CLAUDE.md", "GLOSSARY.md", "README.md"} {
		path := filepath.Join(root, rel)
		if _, err := os.Stat(path); err == nil {
			record(path)
		}
	}
	slices.Sort(entries)
	sum := sha256.Sum256([]byte(strings.Join(entries, "\n")))
	return hex.EncodeToString(sum[:])
}

func assertOwnedManagedDocs(t *testing.T, root string, paths []string) {
	t.Helper()
	for _, rel := range paths {
		path := filepath.Join(root, filepath.FromSlash(rel))
		data, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("managed doc %s missing: %v", rel, err)
			continue
		}
		line, rest, _ := strings.Cut(string(data), "\n")
		if line != docs.OwnershipHeader {
			t.Errorf("%s first line = %q, want ownership header", rel, line)
		}
		if !strings.HasSuffix(string(data), "\n") {
			t.Errorf("%s does not end with a newline", rel)
		}
		if strings.Contains(string(data), "\r") {
			t.Errorf("%s contains CR bytes", rel)
		}
		_ = rest
	}
}

func assertNoDocLeaks(t *testing.T, root string, paths []string, forbidden ...string) {
	t.Helper()
	for _, rel := range paths {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Errorf("read %s: %v", rel, err)
			continue
		}
		content := string(data)
		for _, needle := range forbidden {
			if strings.Contains(content, needle) {
				t.Errorf("%s leaks forbidden content %q", rel, needle)
			}
		}
	}
}

const (
	docHeader = "<!-- kratos-kit 生成文档：创建后归项目所有，可自由编辑；仅显式 `kratos-kit docs render --force` 会重新渲染。 -->"
)

func TestDocsRenderRegistersCommandAndHelp(t *testing.T) {
	root := newRootCmd(NewDeps())
	found := false
	for _, cmd := range root.Commands() {
		if cmd.Name() == "docs" {
			found = true
			helpFound := false
			for _, child := range cmd.Commands() {
				if child.Name() == "render" {
					helpFound = true
				}
			}
			if !helpFound {
				t.Errorf("docs does not register render")
			}
		}
	}
	if !found {
		t.Fatalf("root command does not register docs")
	}
	var stdout, stderr bytes.Buffer
	if code := executeWith([]string{"docs", "render", "--help"}, &stdout, &stderr, NewDeps()); code != 0 {
		t.Fatalf("docs render --help exit = %d; stderr:\n%s", code, stderr.String())
	}
	for _, flag := range []string{"--blueprint", "--preset", "--preset-ref", "--force", "--dry-run", "--json"} {
		if !strings.Contains(stdout.String(), flag) {
			t.Errorf("docs render help lacks %s:\n%s", flag, stdout.String())
		}
	}
}

func TestDocsRenderAbsentMetadataFails(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	stdout, _, code := runDocsRenderAt(t, "--json")
	if code == 0 {
		t.Fatalf("docs render without metadata exited 0:\n%s", stdout)
	}
	failure := decodeDocsRenderError(t, stdout)
	if failure.Error.Code != "metadata_missing" {
		t.Errorf("error.code = %q, want metadata_missing", failure.Error.Code)
	}
}

func TestProjectNewOrchestratedDocsConcreteAndClean(t *testing.T) {
	base := t.TempDir()
	target := createDocProject(t, base, true)

	managed := docs.ManagedPaths([]string{"service-data", "messaging", "interface-client", "api-policies"})
	// The pre-seeded consumer docs/adr/README.md is preserved, so it is not
	// overwritten with the ownership header.
	assertOwnedManagedDocs(t, target, managedPathsExcept(managed, "docs/adr/README.md"))
	projecttestMustFile(t, target, "docs/adr/README.md", "# consumer adr readme\n")
	projecttestMustFile(t, target, "docs/adr/0001-arch.md", "# ADR 0001\n")

	architecture := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md"))
	for _, want := range []string{
		"`fulfillment`", "`ops`", "`staff`",
		"app/service/fulfillment", "app/admin/ops", "app/interface/staff",
		"9004", "9001", "8080",
		"`postgres`", "`sqlc`", "`rocketmq`", "`redis`", "`grpc-client`",
		"`data.database`", "`data.rocketmq`", "`data.redis`", "`clients`", "`server.grpc`", "`server.http`",
		"履约与库存扣减", "TODO: 职责未在 blueprint 声明", "TODO: 调用关系未在 blueprint 声明",
		"`staff-web`", "react", "运营后台", "`erp`", "ERP 订单接口",
		"`fulfillment.stores`", "门店主数据", "[ADR 0001](../adr/0001-arch.md)",
		"`service-data`, `messaging`, `interface-client`, `api-policies`",
		"TODO: 未关联 ADR",
	} {
		if !strings.Contains(architecture, want) {
			t.Errorf("architecture.md missing %q", want)
		}
	}
	// TODO markers for missing relations/responsibility/data ownership/ADR.
	if strings.Count(architecture, "TODO: 数据所有权未在 blueprint 声明") == 0 {
		t.Errorf("architecture.md lacks data ownership TODO for apps without ownership")
	}
	projectManagement := readMainFile(t, filepath.Join(target, "docs/spec/project-management.md"))
	for _, want := range []string{"`fulfillment`", "`ops`", "`staff`", "实际应用", "kratos-kit docs render"} {
		if !strings.Contains(projectManagement, want) {
			t.Errorf("project-management.md missing %q", want)
		}
	}
	agents := readMainFile(t, filepath.Join(target, "AGENTS.md"))
	for _, want := range []string{
		"@docs/agents/rules/coding.md", "@docs/agents/rules/engineering.md", "@docs/agents/rules/adr.md",
		"docs/agents/rules/README.md", "kratos-kit.toml", "TOOL-07", "GLOSSARY.md", "docs/adr/",
		"docs/spec/README.md", "任务 → 规则路由", "`.agents/skills/init-project/SKILL.md`", "kratos-kit --help",
	} {
		if !strings.Contains(agents, want) {
			t.Errorf("AGENTS.md missing %q", want)
		}
	}
	activePacks := []string{"service-data", "messaging", "interface-client", "api-policies"}
	rulesIndex := readMainFile(t, filepath.Join(target, "docs/agents/rules/README.md"))
	for _, pack := range activePacks {
		if !strings.Contains(rulesIndex, "`"+pack+"`") {
			t.Errorf("rules README missing active pack %s", pack)
		}
		if !strings.Contains(rulesIndex, "[`packs/"+pack+".md`](./packs/"+pack+".md)") {
			t.Errorf("rules README missing active pack link %s", pack)
		}
	}
	if strings.Contains(agents, "kratos-kit:") {
		t.Errorf("AGENTS.md still contains a slot marker:\n%s", agents)
	}
	readme := readMainFile(t, filepath.Join(target, "README.md"))
	for _, want := range []string{"# xianke", "github.com/example/xianke", "`fulfillment`", "`staff`", "AGENTS.md"} {
		if !strings.Contains(readme, want) {
			t.Errorf("README.md missing %q", want)
		}
	}
	clarification := readMainFile(t, filepath.Join(target, "CLAUDE.md"))
	if !strings.Contains(clarification, "AGENTS.md") {
		t.Errorf("CLAUDE.md does not point at AGENTS.md")
	}

	// Absence assertions across every rendered doc.
	forbidden := []string{
		"kratos-kit:", "<!-- kratos-kit:", "模板与 kratos-kit 的分工", "尚未生成的部分", "由 kratos-kit 发布版本",
		"若安装", "如果安装", "按需", "只有安装",
		"API-auth-", "API-idem-", "API-page-", "API-lim-", "API-open-", "API-cb-", "API-gen-",
		"builtin", "preset.toml", "/presets/", "2026-",
	}
	assertNoDocLeaks(t, target, managed, forbidden...)
	assertActivePacksRendered(t, target, activePacks)
	apiPolicies := readMainFile(t, filepath.Join(target, docs.PackPath("api-policies")))
	if !strings.Contains(apiPolicies, "默认 10、上限 100") {
		t.Errorf("api-policies pack did not apply blueprint policy override:\n%s", apiPolicies)
	}
	coreCoding := readMainFile(t, filepath.Join(target, "docs/agents/rules/coding.md"))
	for _, forbiddenCore := range []string{"DATA-", "MQ-", "IFACE-", "POLICY-", "sqlc", "postgres", "rocketmq", "grpc-client", "outbox"} {
		if strings.Contains(coreCoding, forbiddenCore) {
			t.Errorf("core coding.md contains capability-only text %q", forbiddenCore)
		}
	}

	// Deterministic repeat render: --force twice is byte-identical and does
	// not touch consumer docs or metadata.
	writeMainFixture(t, target, "docs/spec/data-model.md", "# consumer data model\n")
	writeMainFixture(t, target, "docs/adr/0002-custom.md", "# free-form custom ADR\n")
	metaBefore := readMainFile(t, filepath.Join(target, "kratos-kit.toml"))
	t.Chdir(target)
	mustRunDocsRender(t, "--force", "--json")
	afterFirst := snapshotTree(t, target)
	mustRunDocsRender(t, "--force", "--json")
	afterSecond := snapshotTree(t, target)
	if afterFirst != afterSecond {
		t.Errorf("repeated docs render --force is not deterministic")
	}
	projecttestMustFile(t, target, "docs/spec/data-model.md", "# consumer data model\n")
	projecttestMustFile(t, target, "docs/adr/0002-custom.md", "# free-form custom ADR\n")
	if got := readMainFile(t, filepath.Join(target, "kratos-kit.toml")); got != metaBefore {
		t.Errorf("docs render --force changed metadata:\n%s", got)
	}
	if docsFingerprint(t, target) == "" {
		t.Fatalf("empty docs fingerprint")
	}
}

func managedPathsExcept(paths []string, exclude ...string) []string {
	ex := map[string]bool{}
	for _, p := range exclude {
		ex[p] = true
	}
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if !ex[p] {
			out = append(out, p)
		}
	}
	return out
}

func TestDocsRenderSkipExistingForceAndJSONShapes(t *testing.T) {
	base := t.TempDir()
	target := createDocProject(t, base, false)
	t.Chdir(target)

	allManaged := docs.ManagedPaths([]string{"service-data", "messaging", "interface-client", "api-policies"})
	assertOwnedManagedDocs(t, target, allManaged)

	// Edit a managed doc and add a consumer doc.
	originalArch := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md"))
	writeMainFixture(t, target, "docs/spec/architecture.md", originalArch+"\nCUSTOM EDIT\n")
	writeMainFixture(t, target, "docs/spec/data-model.md", "# custom model\n")

	// Default render skips every existing managed doc and preserves edits.
	stdout := mustRunDocsRender(t, "--json")
	out := decodeDocsRender(t, stdout)
	if out.Project.Dir != target || out.Project.Name != "xianke" {
		t.Errorf("project = %+v", out.Project)
	}
	if out.Preset == nil || out.Preset.Name != "default" || out.Preset.Source.Kind != "builtin" || out.Preset.Source.Value != "default" {
		t.Errorf("preset = %+v", out.Preset)
	}
	if !reflect.DeepEqual(out.Packs, []string{"service-data", "messaging", "interface-client", "api-policies"}) {
		t.Errorf("packs = %v", out.Packs)
	}
	if out.Blueprint != "blueprint.toml" {
		t.Errorf("blueprint = %q, want blueprint.toml", out.Blueprint)
	}
	if len(out.Files) != len(allManaged) {
		t.Fatalf("files count = %d, want %d", len(out.Files), len(allManaged))
	}
	for i, file := range out.Files {
		if file.Path != allManaged[i] || file.Action != "skip-existing" {
			t.Errorf("files[%d] = %+v, want path %s skip-existing", i, file, allManaged[i])
		}
	}
	if out.Stale == nil || len(out.Stale) != 0 || out.Warnings == nil || len(out.Warnings) != 0 {
		t.Errorf("stale = %#v warnings = %#v, want empty arrays", out.Stale, out.Warnings)
	}
	if got := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md")); got != originalArch+"\nCUSTOM EDIT\n" {
		t.Errorf("default render overwrote edited architecture.md")
	}

	// Missing managed file is created, existing edited file still skipped.
	if err := os.Remove(filepath.Join(target, "CLAUDE.md")); err != nil {
		t.Fatalf("remove CLAUDE.md: %v", err)
	}
	writeMainFixture(t, target, "AGENTS.md", "consumer edited agents\n")
	out = decodeDocsRender(t, mustRunDocsRender(t, "--json"))
	actions := map[string]string{}
	for _, file := range out.Files {
		actions[file.Path] = file.Action
	}
	if actions["CLAUDE.md"] != "create" || actions["AGENTS.md"] != "skip-existing" {
		t.Errorf("actions = %v, want CLAUDE create and AGENTS skip-existing", actions)
	}
	if got := readMainFile(t, filepath.Join(target, "AGENTS.md")); got != "consumer edited agents\n" {
		t.Errorf("AGENTS.md edit lost without --force")
	}
	if got := readMainFile(t, filepath.Join(target, "CLAUDE.md")); !strings.HasPrefix(got, docHeader+"\n") {
		t.Errorf("recreated CLAUDE.md lacks ownership header: %q", got)
	}

	// --force overwrites managed outputs and leaves consumer docs intact.
	out = decodeDocsRender(t, mustRunDocsRender(t, "--force", "--json"))
	for _, file := range out.Files {
		if file.Action != "overwrite" {
			t.Errorf("force action for %s = %q, want overwrite", file.Path, file.Action)
		}
	}
	if got := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md")); got != originalArch {
		t.Errorf("--force did not restore architecture.md")
	}
	if got := readMainFile(t, filepath.Join(target, "AGENTS.md")); !strings.HasPrefix(got, docHeader+"\n") {
		t.Errorf("--force did not overwrite edited AGENTS.md")
	}
	projecttestMustFile(t, target, "docs/spec/data-model.md", "# custom model\n")
	projecttestMustFile(t, target, "docs/adr/0001-arch.md", "# ADR 0001\n")

	// Human output lists actions, active packs and paths.
	human := mustRunDocsRender(t)
	for _, want := range []string{"Packs:", "service-data", "ACTION", "skip-existing", "AGENTS.md", "docs/spec/architecture.md"} {
		if !strings.Contains(human, want) {
			t.Errorf("human docs render output missing %q:\n%s", want, human)
		}
	}
}

func TestDocsRenderDryRunWritesNothingAndPlanReflectsForce(t *testing.T) {
	base := t.TempDir()
	target := createDocProject(t, base, false)
	t.Chdir(target)
	if err := os.Remove(filepath.Join(target, "CLAUDE.md")); err != nil {
		t.Fatalf("remove CLAUDE.md: %v", err)
	}
	writeMainFixture(t, target, "docs/spec/custom.md", "# custom\n")
	before := snapshotTree(t, target)

	out := decodeDocsRender(t, mustRunDocsRender(t, "--dry-run", "--json"))
	actions := map[string]string{}
	for _, file := range out.Files {
		actions[file.Path] = file.Action
	}
	if actions["CLAUDE.md"] != "create" || actions["AGENTS.md"] != "skip-existing" {
		t.Errorf("dry-run actions = %v", actions)
	}
	if after := snapshotTree(t, target); after != before {
		t.Errorf("--dry-run modified the project tree")
	}

	out = decodeDocsRender(t, mustRunDocsRender(t, "--dry-run", "--force", "--json"))
	for _, file := range out.Files {
		want := "overwrite"
		if file.Path == "CLAUDE.md" {
			want = "create"
		}
		if file.Action != want {
			t.Errorf("dry-run --force action for %s = %q, want %q", file.Path, file.Action, want)
		}
	}
	if after := snapshotTree(t, target); after != before {
		t.Errorf("--dry-run --force modified the project tree")
	}
	if _, err := os.Stat(filepath.Join(target, "CLAUDE.md")); !os.IsNotExist(err) {
		t.Errorf("--dry-run created CLAUDE.md")
	}
}

func TestDocsRenderPresetResolutionOptInAndConflict(t *testing.T) {
	base := t.TempDir()
	target := createLegacyProject(t, base)
	t.Chdir(target)

	before := snapshotTree(t, target)
	stdout, _, code := runDocsRenderAt(t, "--json")
	if code == 0 {
		t.Fatalf("docs render without preset exited 0:\n%s", stdout)
	}
	failure := decodeDocsRenderError(t, stdout)
	if failure.Error.Code != "invalid_preset" {
		t.Errorf("error.code = %q, want invalid_preset", failure.Error.Code)
	}
	for _, want := range []string{"project new --preset", "docs render --preset"} {
		if !strings.Contains(failure.Error.Message, want) {
			t.Errorf("error.message = %q, want %q", failure.Error.Message, want)
		}
	}
	if after := snapshotTree(t, target); after != before {
		t.Errorf("failed docs render modified the tree")
	}

	// Dry-run opt-in renders and prints the plan but writes no metadata.
	decodeDocsRender(t, mustRunDocsRender(t, "--preset", "default", "--dry-run", "--json"))
	rec, err := metaLoad(target)
	if err != nil {
		t.Fatalf("load metadata: %v", err)
	}
	if rec.Project.Preset != "" {
		t.Errorf("dry-run opt-in wrote metadata preset %q", rec.Project.Preset)
	}

	// Successful opt-in persists the preset source and renders the default
	// preset policies/packs.
	out := decodeDocsRender(t, mustRunDocsRender(t, "--preset", "default", "--json"))
	if out.Preset.Name != "default" || out.Preset.Source.Kind != "builtin" || out.Preset.Source.Value != "default" {
		t.Errorf("preset = %+v", out.Preset)
	}
	if !reflect.DeepEqual(out.Packs, []string{"api-policies"}) {
		t.Errorf("packs = %v, want [api-policies] (metadata has no apps)", out.Packs)
	}
	rec, err = metaLoad(target)
	if err != nil {
		t.Fatalf("load metadata after opt-in: %v", err)
	}
	if rec.Project.Preset != "default" || rec.Project.PresetRef != "" || rec.Project.PresetCommit != "" {
		t.Errorf("metadata preset fields = %+v", rec.Project)
	}

	// Conflicting explicit preset fails without touching docs/metadata.
	metaBefore := readMainFile(t, filepath.Join(target, "kratos-kit.toml"))
	docsBefore := docsFingerprint(t, target)
	stdout, _, code = runDocsRenderAt(t, "--preset", "minimal", "--json")
	if code == 0 {
		t.Fatalf("conflicting preset exit 0:\n%s", stdout)
	}
	failure = decodeDocsRenderError(t, stdout)
	if failure.Error.Code != "invalid_preset" || !strings.Contains(failure.Error.Message, "conflict") {
		t.Errorf("conflict failure = %+v", failure.Error)
	}
	if readMainFile(t, filepath.Join(target, "kratos-kit.toml")) != metaBefore {
		t.Errorf("conflicting preset changed metadata")
	}
	if docsFingerprint(t, target) != docsBefore {
		t.Errorf("conflicting preset changed docs")
	}

	// Same source accepted explicitly; metadata and docs stay stable.
	decodeDocsRender(t, mustRunDocsRender(t, "--preset", "default", "--json"))
	if readMainFile(t, filepath.Join(target, "kratos-kit.toml")) != metaBefore {
		t.Errorf("same-source explicit preset changed metadata")
	}
	// Metadata preset used when --preset is omitted.
	decodeDocsRender(t, mustRunDocsRender(t, "--json"))
}

func TestDocsRenderOptInMetadataWriteRollback(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission-based metadata write failure does not apply to root")
	}
	base := t.TempDir()
	target := createLegacyProject(t, base)
	t.Chdir(target)
	metaBefore := readMainFile(t, filepath.Join(target, "kratos-kit.toml"))
	docsBefore := docsFingerprint(t, target)
	if err := os.Chmod(target, 0o555); err != nil {
		t.Fatalf("chmod target: %v", err)
	}
	defer func() { _ = os.Chmod(target, 0o755) }()

	stdout, _, code := runDocsRenderAt(t, "--preset", "minimal", "--json")
	_ = os.Chmod(target, 0o755)
	if code == 0 {
		t.Fatalf("docs render succeeded despite read-only project root:\n%s", stdout)
	}
	failure := decodeDocsRenderError(t, stdout)
	if failure.Error.Code != "metadata_write_failed" {
		t.Errorf("error.code = %q, want metadata_write_failed; message: %s", failure.Error.Code, failure.Error.Message)
	}
	if got := readMainFile(t, filepath.Join(target, "kratos-kit.toml")); got != metaBefore {
		t.Errorf("failed opt-in changed metadata:\n%s", got)
	}
	if docsFingerprint(t, target) != docsBefore {
		t.Errorf("failed opt-in changed docs")
	}
}

func TestDocsRenderStalePackHandling(t *testing.T) {
	base := t.TempDir()
	target := createMinimalProject(t, base)
	t.Chdir(target)

	staleOwned := docs.OwnershipHeader + "\n\n# fake stale pack\n"
	writeMainFixture(t, target, "docs/agents/rules/packs/service-data.md", staleOwned)
	writeMainFixture(t, target, "docs/agents/rules/packs/messaging.md", "# consumer pack file\n")
	writeMainFixture(t, target, "docs/agents/rules/packs/custom-pack.md", docs.OwnershipHeader+"\n\n# unknown pack\n")

	out := decodeDocsRender(t, mustRunDocsRender(t, "--json"))
	wantStale := []string{"docs/agents/rules/packs/messaging.md", "docs/agents/rules/packs/service-data.md"}
	if !reflect.DeepEqual(out.Stale, wantStale) {
		t.Errorf("stale = %v, want %v", out.Stale, wantStale)
	}
	if len(out.Warnings) != 2 {
		t.Errorf("warnings = %v, want two stale warnings", out.Warnings)
	}
	for _, rel := range append(wantStale, "docs/agents/rules/packs/custom-pack.md") {
		if _, err := os.Stat(filepath.Join(target, filepath.FromSlash(rel))); err != nil {
			t.Errorf("default render removed %s: %v", rel, err)
		}
	}

	human := mustRunDocsRender(t)
	if !strings.Contains(human, "stale") || !strings.Contains(human, "docs/agents/rules/packs/service-data.md") {
		t.Errorf("human output lacks stale action:\n%s", human)
	}

	out = decodeDocsRender(t, mustRunDocsRender(t, "--force", "--json"))
	if !reflect.DeepEqual(out.Stale, wantStale) {
		t.Errorf("force stale = %v, want %v", out.Stale, wantStale)
	}
	if _, err := os.Stat(filepath.Join(target, "docs/agents/rules/packs/service-data.md")); !os.IsNotExist(err) {
		t.Errorf("--force did not delete kit-owned stale pack file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "docs/agents/rules/packs/messaging.md")); err != nil {
		t.Errorf("--force deleted unowned pack file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "docs/agents/rules/packs/custom-pack.md")); err != nil {
		t.Errorf("--force deleted unknown pack file: %v", err)
	}
	foundWarning := false
	for _, warning := range out.Warnings {
		if strings.Contains(warning, "messaging.md") && strings.Contains(warning, "not kit-owned") {
			foundWarning = true
		}
	}
	if !foundWarning {
		t.Errorf("force warnings = %v, want unowned stale warning", out.Warnings)
	}
}

func TestDocsRenderBlueprintMismatchAndMissing(t *testing.T) {
	t.Run("blueprint app not in metadata", func(t *testing.T) {
		base := t.TempDir()
		target := createMinimalProject(t, base)
		writeMainFixture(t, target, "blueprint.toml", `schema = 1
preset = "minimal"

[[app]]
name = "demo"
layer = "service"
port = 9001
components = []
`)
		t.Chdir(target)
		before := snapshotTree(t, target)
		stdout, _, code := runDocsRenderAt(t, "--json")
		if code == 0 {
			t.Fatalf("mismatched blueprint exited 0:\n%s", stdout)
		}
		failure := decodeDocsRenderError(t, stdout)
		if failure.Error.Code != "invalid_blueprint" {
			t.Errorf("error.code = %q, want invalid_blueprint", failure.Error.Code)
		}
		if len(failure.Error.Details) == 0 || !strings.Contains(failure.Error.Details[0].Message, "not registered") {
			t.Errorf("details = %+v, want not registered detail", failure.Error.Details)
		}
		if after := snapshotTree(t, target); after != before {
			t.Errorf("failed render modified the tree")
		}
	})

	t.Run("blueprint port mismatch", func(t *testing.T) {
		base := t.TempDir()
		target := createDocProject(t, base, false)
		writeMainFixture(t, target, "blueprint.toml", strings.Replace(sampleBlueprint, "port = 9004", "port = 9999", 1))
		t.Chdir(target)
		before := snapshotTree(t, target)
		stdout, _, code := runDocsRenderAt(t, "--json")
		if code == 0 {
			t.Fatalf("port-mismatched blueprint exited 0:\n%s", stdout)
		}
		failure := decodeDocsRenderError(t, stdout)
		if failure.Error.Code != "invalid_blueprint" {
			t.Errorf("error.code = %q, want invalid_blueprint", failure.Error.Code)
		}
		found := false
		for _, detail := range failure.Error.Details {
			if detail.Path == "app:fulfillment" && strings.Contains(detail.Message, "port 9999") {
				found = true
			}
		}
		if !found {
			t.Errorf("details = %+v, want app:fulfillment port mismatch", failure.Error.Details)
		}
		if after := snapshotTree(t, target); after != before {
			t.Errorf("failed render modified the tree")
		}
	})

	t.Run("explicit missing blueprint", func(t *testing.T) {
		base := t.TempDir()
		target := createMinimalProject(t, base)
		t.Chdir(target)
		stdout, _, code := runDocsRenderAt(t, "--blueprint", "missing.toml", "--json")
		if code == 0 {
			t.Fatalf("missing blueprint exited 0:\n%s", stdout)
		}
		failure := decodeDocsRenderError(t, stdout)
		if failure.Error.Code != "blueprint_not_found" {
			t.Errorf("error.code = %q, want blueprint_not_found", failure.Error.Code)
		}
	})
}

func writeCustomPreset(t *testing.T, dir, template string) {
	t.Helper()
	writeMainFixture(t, dir, "preset.toml", `schema = 1
name = "company"
description = "Company preset"
doc_template = "docs/architecture.md.tmpl"
extra_packs = ["api-policies"]

[policies]
"api.page.default_size" = 20
"api.page.max_size" = 100
"api.export.sync_max_rows" = 50000
"api.idempotency.ttl" = "24h"
"api.batch.max_items" = 200
"api.upload.temp_ttl" = "24h"

[profiles.service]
port = 9000
components = []

[profiles.admin]
port = 9000
components = []

[profiles.interface]
port = 8080
components = []
`)
	writeMainFixture(t, dir, "docs/architecture.md.tmpl", template)
}

func TestDocsRenderCustomPresetDocTemplate(t *testing.T) {
	base := t.TempDir()
	presetDir := filepath.Join(base, "presets", "company")
	writeCustomPreset(t, presetDir, `# Custom Architecture for {{.ProjectName}}
module={{.Module}}
blueprint={{.Blueprint}}
{{range .Applications}}- app={{.Name}} layer={{.Layer}} port={{.Port}} components={{join .Components ","}} resp={{.Responsibility}} deps={{.DependsOnText}} adrs={{.ADRText}}
{{end}}packs={{join .Packs ","}}
`)
	target := filepath.Join(base, "xianke")
	blueprint := `schema = 1

[[app]]
name = "catalog"
layer = "service"
port = 9003
components = []
responsibility = "商品目录"
`
	writeMainFixture(t, base, "blueprint.toml", blueprint)
	t.Chdir(base)
	var stdout, stderr bytes.Buffer
	code := executeWith([]string{
		"project", "new", target,
		"--module", "github.com/example/xianke",
		"--name", "xianke",
		"--preset", presetDir,
		"--blueprint", "blueprint.toml",
		"--json",
	}, &stdout, &stderr, Deps{ToolRunner: &fakeToolRunner{writeArtifacts: true}, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("custom preset project new exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}
	architecture := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md"))
	if !strings.HasPrefix(architecture, docHeader+"\n") {
		t.Errorf("custom architecture lacks ownership header:\n%s", architecture)
	}
	for _, want := range []string{
		"# Custom Architecture for xianke",
		"module=github.com/example/xianke",
		"blueprint=true",
		"- app=catalog layer=service port=9003 components= resp=商品目录 deps=TODO: 调用关系未在 blueprint 声明 adrs=TODO: 未关联 ADR",
		"packs=api-policies",
	} {
		if !strings.Contains(architecture, want) {
			t.Errorf("custom architecture missing %q:\n%s", want, architecture)
		}
	}
	// The preset name and source path never leak into rendered documents.
	assertNoDocLeaks(t, target, docs.ManagedPaths([]string{"api-policies"}), "company", "preset.toml", filepath.ToSlash(presetDir))

	// Metadata records the external preset path relative to the project root.
	rec, err := metaLoad(target)
	if err != nil {
		t.Fatalf("load metadata: %v", err)
	}
	if rec.Project.Preset != "../presets/company" {
		t.Errorf("metadata preset = %q, want ../presets/company", rec.Project.Preset)
	}
	// Render again without --preset: metadata source resolves relative root.
	t.Chdir(target)
	mustRunDocsRender(t, "--force", "--json")

	// A broken doc_template fails before writing docs or metadata.
	beforeDocs := docsFingerprint(t, target)
	beforeMeta := readMainFile(t, filepath.Join(target, "kratos-kit.toml"))
	writeCustomPreset(t, presetDir, `{{.MissingKey}}\n`)
	stdout.Reset()
	stderr.Reset()
	code = executeWith([]string{"docs", "render", "--force", "--json"}, &stdout, &stderr, Deps{ToolRunner: &fakeToolRunner{}, Catalog: &component.EmbeddedCatalog{}})
	if code == 0 {
		t.Fatalf("broken doc_template exited 0:\n%s", stdout.String())
	}
	failure := decodeDocsRenderError(t, stdout.String())
	if failure.Error.Code != "invalid_doc_template" {
		t.Errorf("error.code = %q, want invalid_doc_template", failure.Error.Code)
	}
	if docsFingerprint(t, target) != beforeDocs {
		t.Errorf("broken doc_template modified docs")
	}
	if readMainFile(t, filepath.Join(target, "kratos-kit.toml")) != beforeMeta {
		t.Errorf("broken doc_template modified metadata")
	}

	// Malformed template syntax also fails with invalid_doc_template.
	writeCustomPreset(t, presetDir, `{{`)
	stdout.Reset()
	stderr.Reset()
	code = executeWith([]string{"docs", "render", "--force", "--dry-run", "--json"}, &stdout, &stderr, Deps{ToolRunner: &fakeToolRunner{}, Catalog: &component.EmbeddedCatalog{}})
	if code == 0 {
		t.Fatalf("malformed doc_template exited 0:\n%s", stdout.String())
	}
	failure = decodeDocsRenderError(t, stdout.String())
	if failure.Error.Code != "invalid_doc_template" {
		t.Errorf("malformed error.code = %q, want invalid_doc_template", failure.Error.Code)
	}
}

func TestDocsRenderMinimalProjectHasNoInactivePackContent(t *testing.T) {
	base := t.TempDir()
	target := createMinimalProject(t, base)
	managed := docs.ManagedPaths(nil)
	assertOwnedManagedDocs(t, target, managed)
	architecture := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md"))
	for _, want := range []string{
		"TODO: 数据所有权未在 blueprint 声明",
		"TODO: 未关联 ADR",
		"TODO: 前端依赖未在 blueprint 声明",
		"无（仅核心规则）",
	} {
		if !strings.Contains(architecture, want) {
			t.Errorf("minimal architecture missing %q", want)
		}
	}
	assertNoDocLeaks(t, target, managed,
		"service-data", "messaging", "interface-client", "api-policies",
		"sqlc", "postgres", "PostgreSQL", "redis", "RocketMQ", "rocketmq", "grpc-client", "client-contract", "outbox",
		"kratos-kit:", "docs/agents/rules/packs/", "API-auth-", "API-idem-", "API-page-", "API-lim-", "API-open-",
		"DATA-", "MQ-", "IFACE-", "POLICY-", "若安装", "如果安装", "按需",
		"Node", "pnpm", "package.json", "OpenAPI", "组件目录", "客户端契约组件",
	)
	if _, err := os.Stat(filepath.Join(target, "docs/agents/rules/packs")); !os.IsNotExist(err) {
		t.Errorf("minimal project has pack directory: %v", err)
	}
	assertActivePacksRendered(t, target, nil)
	assertDevFragments(t, target, nil)
}

func TestLegacyProjectNewRendersInitialDocs(t *testing.T) {
	base := t.TempDir()
	target := createLegacyProject(t, base)
	managed := docs.ManagedPaths(nil)
	assertOwnedManagedDocs(t, target, managed)
	architecture := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md"))
	for _, want := range []string{
		"# 架构设计", "当前未登记应用", "TODO: 数据所有权未在 blueprint 声明", "TODO: 未关联 ADR",
		"无（仅核心规则）", "app/service/<svc>",
	} {
		if !strings.Contains(architecture, want) {
			t.Errorf("legacy architecture missing %q", want)
		}
	}
	rec, err := metaLoad(target)
	if err != nil {
		t.Fatalf("load metadata: %v", err)
	}
	if rec.Project.Preset != "" {
		t.Errorf("legacy metadata recorded preset %q", rec.Project.Preset)
	}
	assertNoDocLeaks(t, target, managed,
		"kratos-kit:", "模板与 kratos-kit 的分工", "尚未生成的部分", "由 kratos-kit 发布版本",
		"service-data", "messaging", "interface-client", "api-policies",
		"sqlc", "postgres", "redis", "rocketmq", "grpc-client", "client-contract", "outbox",
		"docs/agents/rules/packs/", "DATA-", "MQ-", "IFACE-", "POLICY-",
	)
	assertActivePacksRendered(t, target, nil)
	assertDevFragments(t, target, nil)
}

func TestProjectNewResumeRendersFinishedDocsAfterSkeleton(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "xianke")
	writeMainFixture(t, target, "blueprint.toml", sampleBlueprint)
	writeMainFixture(t, target, "docs/adr/0001-arch.md", "# ADR 0001\n")
	t.Chdir(base)
	args := []string{
		"project", "new", target,
		"--module", "github.com/example/xianke",
		"--name", "xianke",
		"--preset", "default",
		"--json",
	}
	var stdout, stderr bytes.Buffer
	code := executeWith(args, &stdout, &stderr, Deps{ToolRunner: &fakeToolRunner{failStep: "wire", writeArtifacts: true}, Catalog: &component.EmbeddedCatalog{}})
	if code == 0 {
		t.Fatalf("failing project new exited 0:\n%s", stdout.String())
	}
	// Skeleton layout copies exist, but they are not finished docs.
	allManaged := docs.ManagedPaths([]string{"service-data", "messaging", "interface-client", "api-policies"})
	assertNoOwnershipHeaders(t, target, docs.ManagedPaths(nil))
	for _, pack := range []string{"service-data", "messaging", "interface-client", "api-policies"} {
		if _, err := os.Stat(filepath.Join(target, docs.PackPath(pack))); !os.IsNotExist(err) {
			t.Errorf("skeleton unexpectedly contains pack file %s: %v", pack, err)
		}
	}

	stdout.Reset()
	stderr.Reset()
	dryArgs := append(append([]string{}, args...), "--resume", "--dry-run")
	code = executeWith(dryArgs, &stdout, &stderr, Deps{ToolRunner: &fakeToolRunner{}, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("resume dry-run exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}
	plan := decodeProjectNew(t, stdout.String())
	if statuses := stepStatuses(plan); statuses["docs:render"] != "pending" {
		t.Errorf("resume dry-run docs:render status = %q, want pending (skeleton copies are not finished)", statuses["docs:render"])
	}
	actions := map[string]string{}
	for _, action := range plan.Docs {
		actions[action.Path] = action.Action
	}
	for _, rel := range allManaged {
		if actions[rel] != "create" {
			t.Errorf("resume dry-run action for %s = %q, want create to replace skeleton layout copy", rel, actions[rel])
		}
	}

	stdout.Reset()
	stderr.Reset()
	resumeArgs := append(append([]string{}, args...), "--resume")
	code = executeWith(resumeArgs, &stdout, &stderr, Deps{ToolRunner: &fakeToolRunner{writeArtifacts: true}, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("resume exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}
	assertOwnedManagedDocs(t, target, allManaged)
	projecttestMustFile(t, target, "docs/adr/0001-arch.md", "# ADR 0001\n")

	// A second resume now sees finished docs and skips them.
	before := snapshotTree(t, target)
	stdout.Reset()
	stderr.Reset()
	code = executeWith(resumeArgs, &stdout, &stderr, Deps{ToolRunner: &fakeToolRunner{writeArtifacts: true}, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("second resume exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}
	second := decodeProjectNew(t, stdout.String())
	if statuses := stepStatuses(second); statuses["docs:render"] != "satisfied" {
		t.Errorf("second resume docs:render status = %q, want satisfied", statuses["docs:render"])
	}
	if after := snapshotTree(t, target); after != before {
		t.Errorf("second resume modified the tree")
	}
}

func assertNoOwnershipHeaders(t *testing.T, root string, paths []string) {
	t.Helper()
	for _, rel := range paths {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			t.Fatalf("read %s: %v", rel, err)
		}
		line, _, _ := strings.Cut(string(data), "\n")
		if line == docs.OwnershipHeader {
			t.Errorf("%s unexpectedly has ownership header before initial docs render", rel)
		}
	}
}

// assertActivePacksRendered asserts the project carries exactly the active
// capability pack files, each with the ownership header, that AGENTS.md stays
// a static core-rules router pointing at the rules index, and that the rules
// README indexes exactly the active packs without mentioning inactive ones.
func assertActivePacksRendered(t *testing.T, root string, active []string) {
	t.Helper()
	activeSet := map[string]bool{}
	for _, pack := range active {
		activeSet[pack] = true
		path := filepath.Join(root, filepath.FromSlash(docs.PackPath(pack)))
		data, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("active pack %s missing: %v", pack, err)
			continue
		}
		if !docs.HasOwnershipHeader(data) {
			t.Errorf("active pack %s lacks ownership header", pack)
		}
		if strings.Contains(string(data), "{{policy:") {
			t.Errorf("active pack %s still contains a policy placeholder", pack)
		}
	}
	packDir := filepath.Join(root, "docs", "agents", "rules", "packs")
	entries, err := os.ReadDir(packDir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("read pack dir: %v", err)
	}
	if len(active) == 0 && len(entries) != 0 {
		t.Errorf("inactive project has pack files: %v", entries)
	}
	if len(active) > 0 && len(entries) != len(active) {
		t.Errorf("pack files = %d, want %d", len(entries), len(active))
	}
	for _, entry := range entries {
		name := strings.TrimSuffix(entry.Name(), ".md")
		if !activeSet[name] {
			t.Errorf("inactive pack file present: %s", entry.Name())
		}
	}
	agents := readMainFile(t, filepath.Join(root, "AGENTS.md"))
	if strings.Contains(agents, "kratos-kit:") {
		t.Errorf("AGENTS.md contains a slot marker")
	}
	if !strings.Contains(agents, "docs/agents/rules/README.md") {
		t.Errorf("AGENTS.md does not point at the rules index")
	}
	for _, pack := range []string{"service-data", "messaging", "interface-client", "api-policies"} {
		mentioned := strings.Contains(agents, docs.PackPath(pack)) || strings.Contains(agents, "`"+pack+"`")
		if mentioned {
			t.Errorf("AGENTS.md mentions capability pack %s", pack)
		}
	}
	rulesIndexData, err := os.ReadFile(filepath.Join(root, "docs", "agents", "rules", "README.md"))
	if err != nil {
		t.Fatalf("read rules README: %v", err)
	}
	if !docs.HasOwnershipHeader(rulesIndexData) {
		t.Errorf("rules README lacks ownership header")
	}
	rulesIndex := string(rulesIndexData)
	if strings.Contains(rulesIndex, "kratos-kit:") {
		t.Errorf("rules README contains a slot marker")
	}
	for _, pack := range []string{"service-data", "messaging", "interface-client", "api-policies"} {
		mentioned := strings.Contains(rulesIndex, docs.PackPath(pack)) || strings.Contains(rulesIndex, "`"+pack+"`")
		if activeSet[pack] && !mentioned {
			t.Errorf("rules README does not route active pack %s", pack)
		}
		if !activeSet[pack] && mentioned {
			t.Errorf("rules README mentions inactive pack %s", pack)
		}
	}
	if len(active) == 0 {
		if !strings.Contains(rulesIndex, "当前没有激活的能力规则包。") {
			t.Errorf("rules README lacks the empty-state wording:\n%s", rulesIndex)
		}
	}
	for _, pack := range active {
		meta, ok := rulepack.Meta(pack)
		if !ok {
			t.Fatalf("unknown active pack %s", pack)
		}
		want := "| " + meta.Task + " | `" + pack + "` | [`packs/" + pack + ".md`](./packs/" + pack + ".md) |"
		if !strings.Contains(rulesIndex, want) {
			t.Errorf("rules README missing routing row for %s (want %q)", pack, want)
		}
	}
}

func TestDocsRenderPartialActivationRoutesOnlyActivePacks(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "partial")
	writeMainFixture(t, target, "blueprint.toml", `schema = 1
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
`)
	t.Chdir(base)
	var stdout, stderr bytes.Buffer
	code := executeWith([]string{
		"project", "new", target,
		"--module", "github.com/example/partial",
		"--name", "partial",
		"--preset", "minimal",
		"--json",
	}, &stdout, &stderr, Deps{ToolRunner: &fakeToolRunner{writeArtifacts: true}, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("partial project new exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}
	out := decodeProjectNew(t, stdout.String())
	wantPacks := []string{"service-data", "interface-client"}
	if !reflect.DeepEqual(out.Packs, wantPacks) {
		t.Fatalf("packs = %v, want %v", out.Packs, wantPacks)
	}
	managed := docs.ManagedPaths(wantPacks)
	assertOwnedManagedDocs(t, target, managed)
	assertActivePacksRendered(t, target, wantPacks)
	assertNoDocLeaks(t, target, managed,
		"messaging", "api-policies", "RocketMQ", "outbox", "POLICY-", "MQ-",
		"api.page.default_size", "idempotency_key", "幂等快照", "X-Request-Id", "{{policy:", "kratos-kit:",
	)
	agents := readMainFile(t, filepath.Join(target, "AGENTS.md"))
	for _, pack := range []string{"service-data", "messaging", "interface-client", "api-policies"} {
		if strings.Contains(agents, "`"+pack+"`") || strings.Contains(agents, docs.PackPath(pack)) {
			t.Errorf("AGENTS.md mentions capability pack %s:\n%s", pack, agents)
		}
	}
	rulesIndex := readMainFile(t, filepath.Join(target, "docs/agents/rules/README.md"))
	if strings.Contains(rulesIndex, "api-policies") || strings.Contains(rulesIndex, "messaging") {
		t.Errorf("rules README mentions inactive packs:\n%s", rulesIndex)
	}
	if strings.Contains(rulesIndex, "POLICY-") || strings.Contains(rulesIndex, "MQ-") {
		t.Errorf("rules README leaks inactive pack rules:\n%s", rulesIndex)
	}
	architecture := readMainFile(t, filepath.Join(target, "docs/spec/architecture.md"))
	if !strings.Contains(architecture, "`service-data`, `interface-client`") {
		t.Errorf("architecture packs list missing active packs:\n%s", architecture)
	}
}

func TestDocsRenderPolicyOverrideAndMissingKey(t *testing.T) {
	t.Run("blueprint override reaches rendered pack", func(t *testing.T) {
		base := t.TempDir()
		target := createDocProject(t, base, false)
		t.Chdir(target)
		blueprint := readMainFile(t, filepath.Join(target, "blueprint.toml"))
		prefix, _, found := strings.Cut(blueprint, "[policies]")
		if !found {
			t.Fatalf("sample blueprint has no [policies] table:\n%s", blueprint)
		}
		prefix = strings.TrimRight(prefix, "\n")
		rebuild := prefix + `
[policies]
"api.page.default_size" = 7
"api.batch.max_items" = 25
"api.idempotency.ttl" = "1h"
`
		writeMainFixture(t, target, "blueprint.toml", rebuild)
		mustRunDocsRender(t, "--force", "--json")
		apiPolicies := readMainFile(t, filepath.Join(target, docs.PackPath("api-policies")))
		for _, want := range []string{"默认 7、上限 100", "不超过 25", "持久化 1h"} {
			if !strings.Contains(apiPolicies, want) {
				t.Errorf("rendered api-policies missing %q:\n%s", want, apiPolicies)
			}
		}
		if strings.Contains(apiPolicies, "{{") {
			t.Errorf("rendered api-policies contains placeholders")
		}
	})

	t.Run("missing policy key fails render without writes", func(t *testing.T) {
		base := t.TempDir()
		target := createLegacyProject(t, base)
		presetDir := filepath.Join(base, "missing-policy")
		writeMainFixture(t, presetDir, "preset.toml", `schema = 1
name = "missing-policy"
description = "Missing policy key"
extra_packs = ["api-policies"]

[policies]
"api.page.default_size" = 10
`)
		t.Chdir(target)
		before := snapshotTree(t, target)
		stdout, _, code := runDocsRenderAt(t, "--preset", presetDir, "--json")
		if code == 0 {
			t.Fatalf("render with missing policy key succeeded:\n%s", stdout)
		}
		failure := decodeDocsRenderError(t, stdout)
		if failure.Error.Code != "render_failed" {
			t.Errorf("error.code = %q, want render_failed", failure.Error.Code)
		}
		if !strings.Contains(failure.Error.Message, "api.page.max_size") {
			t.Errorf("error.message = %q, want missing key named", failure.Error.Message)
		}
		if after := snapshotTree(t, target); after != before {
			t.Errorf("failed render modified the tree")
		}
		if _, err := os.Stat(filepath.Join(target, "docs/agents/rules/packs/api-policies.md")); !os.IsNotExist(err) {
			t.Errorf("failed render wrote a pack file: %v", err)
		}
		if strings.Contains(readMainFile(t, filepath.Join(target, "AGENTS.md")), "{{policy:") {
			t.Errorf("failed render leaked a placeholder into AGENTS.md")
		}
	})
}

func TestRenderedRuleBudgets(t *testing.T) {
	base := t.TempDir()
	target := createDocProject(t, base, false)
	read := func(rel string) int {
		info, err := os.Stat(filepath.Join(target, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("stat %s: %v", rel, err)
		}
		return int(info.Size())
	}
	budgets := map[string]int{
		"AGENTS.md":                                   12 * 1024,
		"docs/agents/rules/README.md":                 4 * 1024,
		"docs/agents/rules/coding.md":                 12 * 1024,
		"docs/agents/rules/engineering.md":            8 * 1024,
		"docs/agents/rules/adr.md":                    4 * 1024,
		"docs/agents/rules/packs/service-data.md":     8 * 1024,
		"docs/agents/rules/packs/messaging.md":        8 * 1024,
		"docs/agents/rules/packs/interface-client.md": 8 * 1024,
		"docs/agents/rules/packs/api-policies.md":     8 * 1024,
	}
	coreTotal := 0
	for rel, budget := range budgets {
		size := read(rel)
		if size > budget {
			t.Errorf("%s is %d bytes, want <= %d", rel, size, budget)
		}
		if strings.HasPrefix(rel, "docs/agents/rules/") && !strings.Contains(rel, "/packs/") && rel != "docs/agents/rules/README.md" {
			coreTotal += size
		}
	}
	if coreTotal > 24*1024 {
		t.Errorf("rendered core rules total %d bytes, want <= 24576", coreTotal)
	}
	activeTotal := coreTotal
	for _, pack := range []string{"service-data", "messaging", "interface-client", "api-policies"} {
		activeTotal += read(docs.PackPath(pack))
	}
	if activeTotal > 48*1024 {
		t.Errorf("rendered active rules total %d bytes, want <= 49152", activeTotal)
	}
}
