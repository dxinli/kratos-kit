package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/component"
)

// runBlueprint executes the root command with the embedded component catalog.
func runBlueprint(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := executeWith(args, &stdout, &stderr, Deps{Catalog: &component.EmbeddedCatalog{}})
	return stdout.String(), stderr.String(), code
}

// mustRunBlueprint executes the root command and fails the test unless it exits 0.
func mustRunBlueprint(t *testing.T, args ...string) string {
	t.Helper()
	stdout, stderr, code := runBlueprint(t, args...)
	if code != 0 {
		t.Fatalf("kratos-kit %s exit code = %d, want 0; stderr:\n%s", strings.Join(args, " "), code, stderr)
	}
	return stdout
}

type blueprintErrorJSON struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type blueprintFailureJSON struct {
	OK     bool                 `json:"ok"`
	Path   string               `json:"path"`
	Errors []blueprintErrorJSON `json:"errors"`
}

type blueprintPresetJSON struct {
	Name   string           `json:"name"`
	Source presetSourceJSON `json:"source"`
}

type blueprintAppJSON struct {
	Name       string   `json:"name"`
	Layer      string   `json:"layer"`
	Port       int      `json:"port"`
	Components []string `json:"components"`
}

type blueprintValidateJSON struct {
	OK              bool                `json:"ok"`
	Path            string              `json:"path"`
	Preset          blueprintPresetJSON `json:"preset"`
	Packs           []string            `json:"packs"`
	Apps            []blueprintAppJSON  `json:"apps"`
	Frontends       int                 `json:"frontends"`
	ExternalSystems int                 `json:"external_systems"`
	Warnings        []string            `json:"warnings"`
}

type blueprintProjectJSON struct {
	Dir    string `json:"dir"`
	Exists bool   `json:"exists"`
}

type blueprintStepJSON struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	App        string   `json:"app"`
	Layer      string   `json:"layer"`
	Port       int      `json:"port"`
	Components []string `json:"components"`
	Files      []string `json:"files"`
	Status     string   `json:"status"`
}

type blueprintPlanJSON struct {
	OK        bool                 `json:"ok"`
	Blueprint string               `json:"blueprint"`
	Preset    blueprintPresetJSON  `json:"preset"`
	Project   blueprintProjectJSON `json:"project"`
	Packs     []string             `json:"packs"`
	Steps     []blueprintStepJSON  `json:"steps"`
	Warnings  []string             `json:"warnings"`
}

func decodeBlueprintValidate(t *testing.T, stdout string) blueprintValidateJSON {
	t.Helper()
	var out blueprintValidateJSON
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("blueprint validate --json is not valid JSON: %v\n%s", err, stdout)
	}
	return out
}

func decodeBlueprintPlan(t *testing.T, stdout string) blueprintPlanJSON {
	t.Helper()
	var out blueprintPlanJSON
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("blueprint plan --json is not valid JSON: %v\n%s", err, stdout)
	}
	return out
}

func decodeBlueprintFailure(t *testing.T, stdout string) blueprintFailureJSON {
	t.Helper()
	var out blueprintFailureJSON
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("blueprint --json failure is not valid JSON: %v\n%s", err, stdout)
	}
	if out.OK {
		t.Fatalf("failure JSON has ok=true:\n%s", stdout)
	}
	return out
}

func writeBlueprint(t *testing.T, dir, content string) string {
	t.Helper()
	path := filepath.Join(dir, "blueprint.toml")
	writeMainFixture(t, dir, "blueprint.toml", content)
	return path
}

func writeADR(t *testing.T, dir, name string) {
	t.Helper()
	writeMainFixture(t, filepath.Join(dir, "docs", "adr"), name, "# ADR\n")
}

func TestBlueprintHelpAndFlags(t *testing.T) {
	group := mustRunBlueprint(t, "blueprint", "--help")
	for _, want := range []string{"validate", "plan"} {
		if !strings.Contains(group, want) {
			t.Errorf("blueprint --help missing %q:\n%s", want, group)
		}
	}
	validateHelp := mustRunBlueprint(t, "blueprint", "validate", "--help")
	for _, want := range []string{"--preset", "--preset-ref", "--adr-dir", "--json", "blueprint_not_found"} {
		if !strings.Contains(validateHelp, want) {
			t.Errorf("blueprint validate --help missing %q:\n%s", want, validateHelp)
		}
	}
	planHelp := mustRunBlueprint(t, "blueprint", "plan", "--help")
	for _, want := range []string{"--preset", "--preset-ref", "--adr-dir", "--project", "--json", "pending", "satisfied"} {
		if !strings.Contains(planHelp, want) {
			t.Errorf("blueprint plan --help missing %q:\n%s", want, planHelp)
		}
	}
	// The group command with no subcommand prints help and succeeds.
	if out := mustRunBlueprint(t, "blueprint"); !strings.Contains(out, "Usage:") {
		t.Errorf("bare blueprint command did not print help:\n%s", out)
	}
}

func TestBlueprintValidateSuccessHumanAndJSON(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	writeBlueprint(t, cwd, `schema = 1
preset = "default"

[[app]]
name = "fulfillment"
layer = "service"
port = 9004
components = ["postgres", "sqlc", "rocketmq"]
responsibility = "履约与库存扣减"
data_ownership = ["fulfillment.stores"]
adrs = ["0001"]

[[app]]
name = "staff"
layer = "interface"
port = 8080
components = ["redis", "grpc-client", "logging"]
depends_on = ["fulfillment"]

[[frontend]]
name = "staff-web"
framework = "react"
kind = "web"
depends_on = ["staff"]
responsibility = "运营后台"

[[external_system]]
name = "erp"
kind = "http"
description = "ERP 订单接口"

[[data_ownership]]
subject = "fulfillment.stores"
owner = "fulfillment"
description = "门店主数据"

[policies]
"api.page.default_size" = 10
`)
	writeADR(t, cwd, "0001-fulfillment.md")
	before := snapshotTree(t, cwd)

	out := decodeBlueprintValidate(t, mustRunBlueprint(t, "blueprint", "validate", "--json"))
	if !out.OK {
		t.Fatalf("validate failed: %+v", out)
	}
	if out.Path != "blueprint.toml" {
		t.Errorf("path = %q, want blueprint.toml", out.Path)
	}
	if out.Preset.Name != "default" || out.Preset.Source.Kind != "builtin" || out.Preset.Source.Value != "default" {
		t.Errorf("preset = %+v, want builtin default", out.Preset)
	}
	wantPacks := []string{"service-data", "messaging", "interface-client", "api-policies"}
	if !reflect.DeepEqual(out.Packs, wantPacks) {
		t.Errorf("packs = %v, want %v", out.Packs, wantPacks)
	}
	wantApps := []blueprintAppJSON{
		{Name: "fulfillment", Layer: "service", Port: 9004, Components: []string{"postgres", "sqlc", "rocketmq"}},
		{Name: "staff", Layer: "interface", Port: 8080, Components: []string{"redis", "grpc-client", "logging"}},
	}
	if !reflect.DeepEqual(out.Apps, wantApps) {
		t.Errorf("apps = %+v, want %+v", out.Apps, wantApps)
	}
	if out.Frontends != 1 || out.ExternalSystems != 1 {
		t.Errorf("counts = frontends %d, external_systems %d; want 1, 1", out.Frontends, out.ExternalSystems)
	}
	if out.Warnings == nil || len(out.Warnings) != 0 {
		t.Errorf("warnings = %#v, want []", out.Warnings)
	}

	human := mustRunBlueprint(t, "blueprint", "validate")
	for _, want := range []string{"blueprint.toml", "default", "2", "1", "service-data", "messaging", "interface-client", "api-policies"} {
		if !strings.Contains(human, want) {
			t.Errorf("human validate output missing %q:\n%s", want, human)
		}
	}
	if strings.Count(strings.TrimSpace(human), "\n") != 0 {
		t.Errorf("human validate output should be a single line:\n%s", human)
	}

	if after := snapshotTree(t, cwd); after != before {
		t.Errorf("validate modified the tree:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestBlueprintPlanDeterministicOrderAndJSON(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	writeBlueprint(t, cwd, `schema = 1
preset = "default"

[[app]]
name = "webgate"
layer = "interface"

[[app]]
name = "ops"
layer = "admin"
port = 9001
components = ["postgres", "sqlc"]

[[app]]
name = "catalog"
layer = "service"
port = 9005

[[app]]
name = "billing"
layer = "service"
port = 9002
components = ["sqlc"]

[[app]]
name = "alpha"
layer = "service"
port = 9003
components = []
`)
	before := snapshotTree(t, cwd)
	first := mustRunBlueprint(t, "blueprint", "plan", "--json")
	second := mustRunBlueprint(t, "blueprint", "plan", "--json")
	if first != second {
		t.Errorf("plan JSON is not deterministic:\nfirst:\n%s\nsecond:\n%s", first, second)
	}
	plan := decodeBlueprintPlan(t, first)
	if !plan.OK {
		t.Fatalf("plan failed: %+v", plan)
	}
	if plan.Blueprint != "blueprint.toml" {
		t.Errorf("blueprint = %q, want blueprint.toml", plan.Blueprint)
	}
	if plan.Preset.Name != "default" || plan.Preset.Source.Kind != "builtin" || plan.Preset.Source.Value != "default" {
		t.Errorf("preset = %+v", plan.Preset)
	}
	if plan.Project.Dir != "." || plan.Project.Exists {
		t.Errorf("project = %+v, want dir . exists false", plan.Project)
	}
	wantPacks := []string{"service-data", "messaging", "interface-client", "api-policies"}
	if !reflect.DeepEqual(plan.Packs, wantPacks) {
		t.Errorf("packs = %v, want %v", plan.Packs, wantPacks)
	}

	wantSteps := []blueprintStepJSON{
		{ID: "app:alpha", Kind: "app_new", App: "alpha", Layer: "service", Port: 9003, Components: []string{}, Status: "pending"},
		{ID: "app:billing", Kind: "app_new", App: "billing", Layer: "service", Port: 9002, Components: []string{"sqlc"}, Status: "pending"},
		{ID: "app:catalog", Kind: "app_new", App: "catalog", Layer: "service", Port: 9005, Components: []string{"postgres", "sqlc", "rocketmq"}, Status: "pending"},
		{ID: "app:ops", Kind: "app_new", App: "ops", Layer: "admin", Port: 9001, Components: []string{"postgres", "sqlc"}, Status: "pending"},
		{ID: "app:webgate", Kind: "app_new", App: "webgate", Layer: "interface", Port: 8080, Components: []string{"redis", "grpc-client"}, Status: "pending"},
		{ID: "components:billing", Kind: "component_add", App: "billing", Components: []string{"postgres", "sqlc"}, Status: "pending"},
		{ID: "components:catalog", Kind: "component_add", App: "catalog", Components: []string{"postgres", "sqlc", "rocketmq"}, Status: "pending"},
		{ID: "components:ops", Kind: "component_add", App: "ops", Components: []string{"postgres", "sqlc"}, Status: "pending"},
		{ID: "components:webgate", Kind: "component_add", App: "webgate", Components: []string{"redis", "grpc-client"}, Status: "pending"},
		{ID: "docs:render", Kind: "docs_render", Files: expectedManagedDocs(wantPacks), Status: "pending"},
	}
	if !reflect.DeepEqual(plan.Steps, wantSteps) {
		t.Errorf("steps mismatch:\ngot  %+v\nwant %+v", plan.Steps, wantSteps)
	}
	if plan.Warnings == nil || len(plan.Warnings) != 0 {
		t.Errorf("warnings = %#v, want []", plan.Warnings)
	}

	human := mustRunBlueprint(t, "blueprint", "plan")
	for _, want := range []string{"ID", "KIND", "STATUS", "SUMMARY", "app:alpha", "app_new", "components:billing", "component_add", "docs:render", "docs_render", "pending", "9003", "postgres", "sqlc"} {
		if !strings.Contains(human, want) {
			t.Errorf("human plan output missing %q:\n%s", want, human)
		}
	}
	if after := snapshotTree(t, cwd); after != before {
		t.Errorf("plan modified the tree:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func expectedManagedDocs(packs []string) []string {
	paths := []string{
		"AGENTS.md",
		"CLAUDE.md",
		"GLOSSARY.md",
		"README.md",
		"docs/adr/README.md",
		"docs/adr/_template.md",
		"docs/agents/rules/adr.md",
		"docs/agents/rules/coding.md",
		"docs/agents/rules/engineering.md",
		"docs/spec/README.md",
		"docs/spec/architecture.md",
		"docs/spec/project-management.md",
	}
	for _, pack := range packs {
		paths = append(paths, "docs/agents/rules/packs/"+pack+".md")
	}
	// Keep the literal expectation independent of the implementation's order:
	// sort it the same way docs-render.md's managed set is ordered in plans.
	sortStrings(paths)
	return paths
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

func TestBlueprintValidateMissingFile(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	stdout, stderr, code := runBlueprint(t, "blueprint", "validate", "--json")
	if code == 0 {
		t.Fatalf("validate missing blueprint exited 0, want failure; stdout:\n%s", stdout)
	}
	failure := decodeBlueprintFailure(t, stdout)
	if failure.Path != "blueprint.toml" {
		t.Errorf("failure path = %q, want blueprint.toml", failure.Path)
	}
	if !hasBlueprintError(failure, "blueprint_not_found", "") {
		t.Errorf("errors = %+v, want blueprint_not_found", failure.Errors)
	}
	if stderr == "" {
		t.Errorf("missing file failure wrote nothing to stderr")
	}
	if _, err := os.Stat(filepath.Join(cwd, "kratos-kit.toml")); !os.IsNotExist(err) {
		t.Errorf("validate created kratos-kit.toml")
	}
}

func hasBlueprintError(failure blueprintFailureJSON, code, path string) bool {
	for _, e := range failure.Errors {
		if e.Code == code && (path == "" || e.Path == path) {
			return true
		}
	}
	return false
}

func hasBlueprintErrorPath(failure blueprintFailureJSON, code string, paths ...string) bool {
	for _, e := range failure.Errors {
		if e.Code != code {
			continue
		}
		if len(paths) == 0 {
			return true
		}
		if slices.Contains(paths, e.Path) {
			return true
		}
	}
	return false
}
