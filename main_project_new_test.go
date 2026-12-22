package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/testtree"
)

func metaLoad(root string) (meta.Record, error) {
	return meta.Load(meta.ProjectRoot(root))
}

type projectNewJSON struct {
	OK        bool                  `json:"ok"`
	Dir       string                `json:"dir"`
	Name      string                `json:"name"`
	Module    string                `json:"module"`
	Project   projectNewProjectJSON `json:"project"`
	Preset    *blueprintPresetJSON  `json:"preset"`
	Blueprint string                `json:"blueprint"`
	Packs     []string              `json:"packs"`
	Steps     []blueprintStepJSON   `json:"steps"`
	Docs      []projectNewDocJSON   `json:"docs"`
	Warnings  []string              `json:"warnings"`
}

type projectNewProjectJSON struct {
	Name   string `json:"name"`
	Layout string `json:"layout"`
	Preset string `json:"preset"`
}

type projectNewDocJSON struct {
	Path   string `json:"path"`
	Action string `json:"action"`
}

type projectNewErrorJSON struct {
	OK    bool `json:"ok"`
	Error struct {
		Code    string               `json:"code"`
		Message string               `json:"message"`
		Details []blueprintErrorJSON `json:"details"`
	} `json:"error"`
}

func decodeProjectNew(t *testing.T, stdout string) projectNewJSON {
	t.Helper()
	var out projectNewJSON
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("project new --json is not valid JSON: %v\n%s", err, stdout)
	}
	return out
}

func decodeProjectNewError(t *testing.T, stdout string) projectNewErrorJSON {
	t.Helper()
	var out projectNewErrorJSON
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("project new --json failure is not valid JSON: %v\n%s", err, stdout)
	}
	if out.OK {
		t.Fatalf("failure JSON has ok=true:\n%s", stdout)
	}
	return out
}

func docActions(paths ...string) []projectNewDocJSON {
	out := make([]projectNewDocJSON, 0, len(paths))
	for _, path := range paths {
		out = append(out, projectNewDocJSON{Path: path, Action: "create"})
	}
	return out
}

const sampleBlueprint = `schema = 1
preset = "default"

[[app]]
name = "fulfillment"
layer = "service"
port = 9004
components = ["postgres", "sqlc", "rocketmq"]
external_deps = ["erp"]
responsibility = "履约与库存扣减"
data_ownership = ["fulfillment.stores"]
adrs = ["0001"]

[[app]]
name = "ops"
layer = "admin"
port = 9001
components = ["postgres"]

[[app]]
name = "staff"
layer = "interface"
port = 8080
components = ["redis", "grpc-client"]
depends_on = ["fulfillment", "ops"]
responsibility = "运营后台接入"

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
`

// TestProjectNewDryRunPlansDefaultPresetWithoutWrites pins the dry-run contract:
// the full plan validates and previews skeleton, ordered apps, component DAG
// closures and managed docs without creating the target or running tools.
func TestProjectNewDryRunPlansDefaultPresetWithoutWrites(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	writeMainFixture(t, cwd, "blueprint.toml", sampleBlueprint)
	writeMainFixture(t, cwd, "docs/adr/0001-arch.md", "# ADR 0001\n")
	target := filepath.Join(cwd, "xianke")
	before := snapshotTree(t, cwd)

	fake := &fakeToolRunner{}
	var stdout, stderr bytes.Buffer
	code := executeWith([]string{
		"project", "new", target,
		"--module", "github.com/example/xianke",
		"--preset", "default",
		"--blueprint", "blueprint.toml",
		"--adr-dir", "docs/adr",
		"--dry-run", "--json",
	}, &stdout, &stderr, Deps{ToolRunner: fake, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("dry-run exit code = %d, want 0; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}

	out := decodeProjectNew(t, stdout.String())
	if !out.OK {
		t.Fatalf("dry-run ok = false:\n%s", stdout.String())
	}
	if out.Dir != target || out.Name != "xianke" || out.Module != "github.com/example/xianke" {
		t.Errorf("identity = dir %q name %q module %q", out.Dir, out.Name, out.Module)
	}
	if out.Project.Name != "xianke" || out.Project.Layout != "builtin" || out.Project.Preset != "default" {
		t.Errorf("project = %+v, want name xianke layout builtin preset default", out.Project)
	}
	if out.Preset == nil || out.Preset.Name != "default" || out.Preset.Source.Kind != "builtin" || out.Preset.Source.Value != "default" {
		t.Errorf("preset = %+v, want builtin default", out.Preset)
	}
	if out.Blueprint != "blueprint.toml" {
		t.Errorf("blueprint = %q, want blueprint.toml", out.Blueprint)
	}
	wantPacks := []string{"service-data", "messaging", "interface-client", "api-policies"}
	if !reflect.DeepEqual(out.Packs, wantPacks) {
		t.Errorf("packs = %v, want %v", out.Packs, wantPacks)
	}
	wantSteps := []blueprintStepJSON{
		{ID: "skeleton", Kind: "skeleton", Status: "pending"},
		{ID: "app:fulfillment", Kind: "app_new", App: "fulfillment", Layer: "service", Port: 9004, Components: []string{"postgres", "sqlc", "rocketmq"}, Status: "pending"},
		{ID: "app:ops", Kind: "app_new", App: "ops", Layer: "admin", Port: 9001, Components: []string{"postgres"}, Status: "pending"},
		{ID: "app:staff", Kind: "app_new", App: "staff", Layer: "interface", Port: 8080, Components: []string{"redis", "grpc-client"}, Status: "pending"},
		{ID: "components:fulfillment", Kind: "component_add", App: "fulfillment", Components: []string{"postgres", "sqlc", "rocketmq"}, Status: "pending"},
		{ID: "components:ops", Kind: "component_add", App: "ops", Components: []string{"postgres"}, Status: "pending"},
		{ID: "components:staff", Kind: "component_add", App: "staff", Components: []string{"redis", "grpc-client"}, Status: "pending"},
		{ID: "docs:render", Kind: "docs_render", Files: expectedManagedDocs(wantPacks), Status: "pending"},
	}
	if !reflect.DeepEqual(out.Steps, wantSteps) {
		t.Errorf("steps mismatch:\ngot  %+v\nwant %+v", out.Steps, wantSteps)
	}
	if !reflect.DeepEqual(out.Docs, docActions(expectedManagedDocs(wantPacks)...)) {
		t.Errorf("docs plan = %+v, want create actions for managed paths", out.Docs)
	}
	if out.Warnings == nil || len(out.Warnings) != 0 {
		t.Errorf("warnings = %#v, want []", out.Warnings)
	}
	if got := fake.steps; !reflect.DeepEqual(got, []string{"preflight"}) {
		t.Errorf("tool steps = %v, want only the upfront preflight", got)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Errorf("dry-run created the target: %v", err)
	}
	if after := snapshotTree(t, cwd); after != before {
		t.Errorf("dry-run modified the working tree:\nbefore:\n%s\nafter:\n%s", before, after)
	}

	// Human dry-run output is readable and still writes nothing.
	fake2 := &fakeToolRunner{}
	stdout.Reset()
	stderr.Reset()
	code = executeWith([]string{
		"project", "new", target,
		"--module", "github.com/example/xianke",
		"--preset", "default",
		"--blueprint", "blueprint.toml",
		"--adr-dir", "docs/adr",
		"--dry-run",
	}, &stdout, &stderr, Deps{ToolRunner: fake2, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("human dry-run exit code = %d, want 0; stderr:\n%s", code, stderr.String())
	}
	for _, want := range []string{"skeleton", "app:fulfillment", "components:fulfillment", "docs:render", "pending", "service-data", "AGENTS.md"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("human dry-run plan missing %q:\n%s", want, stdout.String())
		}
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Errorf("human dry-run created the target: %v", err)
	}
}

// newOrchestrationLayout creates a small external git layout fixture so tests
// can assert the whole generated project tree deterministically.
func newOrchestrationLayout(t *testing.T, dir string) string {
	t.Helper()
	writeMainFixture(t, dir, "go.mod", "module github.com/example/layout\n\ngo 1.22\n")
	writeMainFixture(t, dir, "README.md", "# layout\n")
	writeMainFixture(t, dir, "AGENTS.md", "# agents\n")
	writeMainFixture(t, dir, "app/README.md", "# app\n")
	writeMainFixture(t, dir, "api/README.md", "# api\n")
	writeMainFixture(t, dir, "docs/adr/README.md", "# adr\n")
	writeMainFixture(t, dir, "docs/spec/architecture.md", "# architecture\n")
	initGitRepo(t, dir)
	commitAll(t, dir, "layout fixture")
	return dir
}

// TestProjectNewOrchestratesDefaultPresetBlueprint generates the complete
// project from the default preset and a sample blueprint: skeleton, ordered
// apps, component DAG installs, compile artifacts via the fake runner, and
// metadata with the preset source. Pre-seeded blueprint/ADR inputs are read
// and preserved, never copied or overwritten.
func TestProjectNewOrchestratesDefaultPresetBlueprint(t *testing.T) {
	base := t.TempDir()
	layout := newOrchestrationLayout(t, filepath.Join(base, "layout"))
	target := filepath.Join(base, "xianke")
	writeMainFixture(t, target, "blueprint.toml", sampleBlueprint)
	writeMainFixture(t, target, "docs/adr/0001-arch.md", "# ADR 0001\n")
	writeMainFixture(t, target, "docs/adr/README.md", "# consumer adr readme\n")

	fake := &fakeToolRunner{writeArtifacts: true}
	var stdout, stderr bytes.Buffer
	code := executeWith([]string{
		"project", "new", target,
		"--layout", layout,
		"--module", "github.com/example/xianke",
		"--name", "xianke",
		"--preset", "default",
		"--json",
	}, &stdout, &stderr, Deps{ToolRunner: fake, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("project new exit code = %d, want 0; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}
	out := decodeProjectNew(t, stdout.String())
	if !out.OK || out.Dir != target || out.Blueprint != "blueprint.toml" {
		t.Errorf("result = %+v", out)
	}
	if out.Project.Layout != "../layout" || out.Project.Preset != "default" {
		t.Errorf("project = %+v, want layout ../layout preset default", out.Project)
	}
	for _, step := range out.Steps {
		if step.Status != "done" {
			t.Errorf("step %s status = %q, want done", step.ID, step.Status)
		}
	}
	if len(out.Docs) == 0 || out.Docs[0].Path != "AGENTS.md" {
		t.Errorf("docs plan = %+v, want sorted managed docs", out.Docs)
	}

	// Pre-seeded consumer inputs are preserved byte-for-byte.
	projecttestMustFile(t, target, "blueprint.toml", sampleBlueprint)
	projecttestMustFile(t, target, "docs/adr/0001-arch.md", "# ADR 0001\n")
	projecttestMustFile(t, target, "docs/adr/README.md", "# consumer adr readme\n")
	if _, err := os.Stat(filepath.Join(target, "preset.toml")); !os.IsNotExist(err) {
		t.Errorf("preset source file leaked into the project")
	}

	// Skeleton, apps and compile artifacts exist.
	for _, rel := range []string{
		"go.mod",
		"README.md",
		"kratos-kit.toml",
		"app/service/fulfillment/cmd/main.go",
		"app/service/fulfillment/cmd/wire_gen.go",
		"app/service/fulfillment/internal/conf/conf.pb.go",
		"api/fulfillment/v1/fulfillment.pb.go",
		"api/fulfillment/v1/fulfillment_grpc.pb.go",
		"app/admin/ops/cmd/wire_gen.go",
		"api/ops/v1/ops_grpc.pb.go",
		"app/interface/staff/cmd/wire_gen.go",
		"api/staff/v1/staff_http.pb.go",
		"deploy/compose/services/fulfillment.yml",
		"deploy/docker/staff.Dockerfile",
	} {
		if _, err := os.Stat(filepath.Join(target, filepath.FromSlash(rel))); err != nil {
			t.Errorf("generated project lacks %s: %v", rel, err)
		}
	}

	// Components installed with seams and generated artifacts.
	for _, rel := range []string{
		"app/service/fulfillment/internal/data/postgres.go",
		"app/service/fulfillment/internal/data/rocketmq.go",
		"app/service/fulfillment/sqlc.yaml",
		"app/admin/ops/internal/data/postgres.go",
		"app/interface/staff/internal/data/redis.go",
		"app/interface/staff/internal/conf/conf_grpc_client.proto",
	} {
		if _, err := os.Stat(filepath.Join(target, filepath.FromSlash(rel))); err != nil {
			t.Errorf("component file %s missing: %v", rel, err)
		}
	}
	conf := readMainFile(t, filepath.Join(target, "app/service/fulfillment/internal/conf/conf.proto"))
	for _, want := range []string{
		"Database database = 1",
		"RocketMQ rocketmq = 3",
		"// kratos-kit:bootstrap-data",
	} {
		if !strings.Contains(conf, want) {
			t.Errorf("fulfillment conf.proto missing %q:\n%s", want, conf)
		}
	}
	staffConf := readMainFile(t, filepath.Join(target, "app/interface/staff/internal/conf/conf.proto"))
	if !strings.Contains(staffConf, "Clients clients = 3") {
		t.Errorf("staff conf.proto missing Clients field:\n%s", staffConf)
	}

	// Metadata records the preset source and all apps/components exactly once.
	rec, err := metaLoad(target)
	if err != nil {
		t.Fatalf("load metadata: %v", err)
	}
	if rec.Project.Name != "xianke" || rec.Project.Layout != "../layout" || rec.Project.Preset != "default" {
		t.Errorf("metadata project = %+v", rec.Project)
	}
	if rec.Project.PresetRef != "" || rec.Project.PresetCommit != "" {
		t.Errorf("builtin preset recorded ref/commit: %+v", rec.Project)
	}
	if len(rec.Apps) != 3 {
		t.Fatalf("metadata apps = %d, want 3:\n%+v", len(rec.Apps), rec.Apps)
	}
	wantApps := map[string]struct {
		layer      string
		port       int
		image      string
		components []string
	}{
		"fulfillment": {layer: "service", port: 9004, image: "xianke/fulfillment", components: []string{"postgres", "rocketmq", "sqlc"}},
		"ops":         {layer: "admin", port: 9001, image: "xianke/ops", components: []string{"postgres"}},
		"staff":       {layer: "interface", port: 8080, image: "xianke/staff", components: []string{"grpc-client", "redis"}},
	}
	for _, app := range rec.Apps {
		want, ok := wantApps[app.Name]
		if !ok {
			t.Errorf("unexpected metadata app %q", app.Name)
			continue
		}
		if app.Layer != want.layer || app.Port != want.port || app.Image != want.image {
			t.Errorf("metadata app %+v, want layer %s port %d image %s", app, want.layer, want.port, want.image)
		}
		var got []string
		for _, c := range app.Components {
			if c.Source != "embedded" {
				t.Errorf("component %s source = %q, want embedded", c.Name, c.Source)
			}
			got = append(got, c.Name)
		}
		if !reflect.DeepEqual(got, want.components) {
			t.Errorf("app %s components = %v, want %v", app.Name, got, want.components)
		}
	}

	// Tool-call sequence: upfront preflight, then app new and component add
	// atomic steps in fixed order.
	wantSteps := []string{"preflight"}
	appRequests := []string{"app/service/fulfillment", "app/admin/ops", "app/interface/staff"}
	for range appRequests {
		wantSteps = append(wantSteps, "preflight", "conf", "api", "tidy", "wire")
	}
	for range appRequests {
		wantSteps = append(wantSteps, "preflight", "conf", "tidy", "wire", "build")
	}
	if !reflect.DeepEqual(fake.steps, wantSteps) {
		t.Errorf("tool steps = %v, want %v", fake.steps, wantSteps)
	}
	if len(fake.requests) == 0 || fake.requests[0].ProjectRoot != layout {
		t.Errorf("upfront preflight request = %+v, want layout root %s", fake.requests, layout)
	}

	got := testtree.Render(t, target, "go test . -run TestProjectNewOrchestratesDefaultPresetBlueprint -update")
	testtree.Compare(t, filepath.Join("testdata", "golden", "project-new-default.txt"), got)
}

func readMainFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func projecttestMustFile(t *testing.T, root, rel, want string) {
	t.Helper()
	if got := readMainFile(t, filepath.Join(root, filepath.FromSlash(rel))); got != want {
		t.Errorf("%s =\n%q\nwant\n%q", rel, got, want)
	}
}

// TestProjectNewMinimalPresetIsSkeletonOnly pins the minimal preset: skeleton
// and docs plan only, core packs, no apps, no tool calls and preset source in
// metadata.
func TestProjectNewMinimalPresetIsSkeletonOnly(t *testing.T) {
	base := t.TempDir()
	layout := newOrchestrationLayout(t, filepath.Join(base, "layout"))
	target := filepath.Join(base, "bare")

	fake := &fakeToolRunner{}
	var stdout, stderr bytes.Buffer
	code := executeWith([]string{
		"project", "new", target,
		"--layout", layout,
		"--module", "github.com/example/bare",
		"--preset", "minimal",
		"--json",
	}, &stdout, &stderr, Deps{ToolRunner: fake, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("minimal project new exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}
	out := decodeProjectNew(t, stdout.String())
	if out.Project.Preset != "minimal" {
		t.Errorf("project.preset = %q, want minimal", out.Project.Preset)
	}
	if len(out.Packs) != 0 {
		t.Errorf("packs = %v, want none", out.Packs)
	}
	wantSteps := []blueprintStepJSON{
		{ID: "skeleton", Kind: "skeleton", Status: "done"},
		{ID: "docs:render", Kind: "docs_render", Files: expectedManagedDocs(nil), Status: "done"},
	}
	if !reflect.DeepEqual(out.Steps, wantSteps) {
		t.Errorf("steps = %+v, want %+v", out.Steps, wantSteps)
	}
	if len(fake.steps) != 0 {
		t.Errorf("minimal preset ran tools: %v", fake.steps)
	}
	rec, err := metaLoad(target)
	if err != nil {
		t.Fatalf("load metadata: %v", err)
	}
	if rec.Project.Preset != "minimal" || len(rec.Apps) != 0 {
		t.Errorf("metadata = %+v, want preset minimal and no apps", rec)
	}
	if _, err := os.Stat(filepath.Join(target, "app/service")); err == nil {
		t.Errorf("minimal preset generated an app layer directory")
	}
}

// TestProjectNewPresetOnlyUsesPresetApps covers running with only a preset:
// the preset apps drive app creation and component install without a
// blueprint file, and the external preset source is recorded relative to the
// target root without copying preset files.
func TestProjectNewPresetOnlyUsesPresetApps(t *testing.T) {
	base := t.TempDir()
	layout := newOrchestrationLayout(t, filepath.Join(base, "layout"))
	presetDir := filepath.Join(base, "preset")
	writeMainFixture(t, presetDir, "preset.toml", `schema = 1
name = "shop"
description = "Shop preset"

[profiles.service]
port = 9000
components = []

[[apps]]
name = "catalog"
layer = "service"
port = 9003
components = ["postgres"]
depends_on = []
responsibility = "商品目录"
`)
	target := filepath.Join(base, "shop")
	cwd := t.TempDir()
	t.Chdir(cwd)

	fake := &fakeToolRunner{writeArtifacts: true}
	var stdout, stderr bytes.Buffer
	code := executeWith([]string{
		"project", "new", target,
		"--layout", layout,
		"--module", "github.com/example/shop",
		"--preset", presetDir,
		"--json",
	}, &stdout, &stderr, Deps{ToolRunner: fake, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("preset-only project new exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}
	out := decodeProjectNew(t, stdout.String())
	if out.Preset == nil || out.Preset.Name != "shop" || out.Preset.Source.Kind != "path" {
		t.Errorf("preset = %+v, want path preset shop", out.Preset)
	}
	if out.Project.Preset != "../preset" {
		t.Errorf("project.preset = %q, want ../preset", out.Project.Preset)
	}
	if !reflect.DeepEqual(out.Packs, []string{"service-data"}) {
		t.Errorf("packs = %v, want [service-data]", out.Packs)
	}
	var ids []string
	for _, step := range out.Steps {
		ids = append(ids, step.ID)
		if step.Status != "done" {
			t.Errorf("step %s status = %q, want done", step.ID, step.Status)
		}
	}
	wantIDs := []string{"skeleton", "app:catalog", "components:catalog", "docs:render"}
	if !reflect.DeepEqual(ids, wantIDs) {
		t.Errorf("step ids = %v, want %v", ids, wantIDs)
	}
	rec, err := metaLoad(target)
	if err != nil {
		t.Fatalf("load metadata: %v", err)
	}
	if rec.Project.Preset != "../preset" || rec.Project.PresetRef != "" || rec.Project.PresetCommit != "" {
		t.Errorf("metadata preset fields = %+v", rec.Project)
	}
	if len(rec.Apps) != 1 || rec.Apps[0].Name != "catalog" || rec.Apps[0].Port != 9003 {
		t.Errorf("metadata apps = %+v", rec.Apps)
	}
	if _, err := os.Stat(filepath.Join(target, "preset.toml")); !os.IsNotExist(err) {
		t.Errorf("preset source file copied into project")
	}
}

// TestProjectNewValidationErrorsBeforeWrites drives the preflight failures
// through the root seam: bad blueprints, conflicting presets, non-empty
// targets, ref misuse and tool preflight failures all leave the target
// untouched and emit the unified JSON error object.
func TestProjectNewValidationErrorsBeforeWrites(t *testing.T) {
	cases := []struct {
		name       string
		setup      func(t *testing.T, cwd string) (target string, extraArgs []string)
		fake       *fakeToolRunner
		wantCode   string
		wantText   string
		wantDetail string
	}{
		{
			name: "bad blueprint port conflict",
			setup: func(t *testing.T, cwd string) (string, []string) {
				writeMainFixture(t, cwd, "blueprint.toml", `schema = 1
preset = "default"
[[app]]
name = "a"
layer = "service"
port = 9001
components = []
[[app]]
name = "b"
layer = "admin"
port = 9001
components = []
`)
				return filepath.Join(cwd, "target"), []string{"--blueprint", "blueprint.toml"}
			},
			fake:       &fakeToolRunner{},
			wantCode:   "invalid_blueprint",
			wantText:   "port_conflict",
			wantDetail: "port_conflict",
		},
		{
			name: "preset conflict with blueprint",
			setup: func(t *testing.T, cwd string) (string, []string) {
				writeMainFixture(t, cwd, "blueprint.toml", `schema = 1
preset = "minimal"
[[app]]
name = "a"
layer = "service"
port = 9001
components = []
`)
				return filepath.Join(cwd, "target"), []string{"--preset", "default", "--blueprint", "blueprint.toml"}
			},
			fake:       &fakeToolRunner{},
			wantCode:   "invalid_preset",
			wantText:   "conflict",
			wantDetail: "invalid_preset",
		},
		{
			name: "non-empty target",
			setup: func(t *testing.T, cwd string) (string, []string) {
				target := filepath.Join(cwd, "target")
				writeMainFixture(t, target, "keep.txt", "keep\n")
				return target, []string{"--preset", "minimal"}
			},
			fake:     &fakeToolRunner{},
			wantCode: "project_not_empty",
			wantText: "not empty",
		},
		{
			name: "non-empty docs content rejected",
			setup: func(t *testing.T, cwd string) (string, []string) {
				target := filepath.Join(cwd, "target")
				writeMainFixture(t, target, "docs/notes.md", "note\n")
				return target, []string{"--preset", "minimal"}
			},
			fake:     &fakeToolRunner{},
			wantCode: "project_not_empty",
			wantText: "docs/notes.md",
		},
		{
			name: "preset ref misuse on builtin",
			setup: func(t *testing.T, cwd string) (string, []string) {
				return filepath.Join(cwd, "target"), []string{"--preset", "default", "--preset-ref", "main"}
			},
			fake:     &fakeToolRunner{},
			wantCode: "invalid_preset",
			wantText: "--preset-ref",
		},
		{
			name: "preset ref without preset",
			setup: func(t *testing.T, cwd string) (string, []string) {
				return filepath.Join(cwd, "target"), []string{"--preset-ref", "main"}
			},
			fake:     &fakeToolRunner{},
			wantCode: "invalid_preset",
			wantText: "--preset-ref",
		},
		{
			name: "tool preflight failure",
			setup: func(t *testing.T, cwd string) (string, []string) {
				writeMainFixture(t, cwd, "blueprint.toml", `schema = 1
preset = "minimal"
[[app]]
name = "demo"
layer = "service"
port = 9001
components = []
`)
				return filepath.Join(cwd, "target"), []string{"--blueprint", "blueprint.toml"}
			},
			fake:     &fakeToolRunner{failStep: "preflight"},
			wantCode: "tool_preflight_failed",
			wantText: "preflight",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cwd := t.TempDir()
			t.Chdir(cwd)
			target, extraArgs := tc.setup(t, cwd)
			before := snapshotTree(t, cwd)
			args := []string{"project", "new", target, "--module", "github.com/example/x", "--json"}
			args = append(args, extraArgs...)
			var stdout, stderr bytes.Buffer
			code := executeWith(args, &stdout, &stderr, Deps{ToolRunner: tc.fake, Catalog: &component.EmbeddedCatalog{}})
			if code == 0 {
				t.Fatalf("exit code = 0, want failure; stdout:\n%s", stdout.String())
			}
			failure := decodeProjectNewError(t, stdout.String())
			if failure.Error.Code != tc.wantCode {
				t.Errorf("error.code = %q, want %q; message: %s", failure.Error.Code, tc.wantCode, failure.Error.Message)
			}
			if !strings.Contains(failure.Error.Message, tc.wantText) {
				t.Errorf("error.message = %q, want %q", failure.Error.Message, tc.wantText)
			}
			if tc.wantDetail != "" && !hasProjectNewDetail(failure, tc.wantDetail) {
				t.Errorf("error.details = %+v, want code %q", failure.Error.Details, tc.wantDetail)
			}
			if len(tc.fake.steps) > 0 && tc.wantCode != "tool_preflight_failed" {
				t.Errorf("validation failure ran tools: %v", tc.fake.steps)
			}
			if after := snapshotTree(t, cwd); after != before {
				t.Errorf("failure modified the tree:\nbefore:\n%s\nafter:\n%s", before, after)
			}
		})
	}
}

func hasProjectNewDetail(failure projectNewErrorJSON, code string) bool {
	for _, detail := range failure.Error.Details {
		if detail.Code == code {
			return true
		}
	}
	return false
}

// TestProjectNewPreseededBlueprintAndADRsPreserved covers the pre-seeded
// consumer input exception: blueprint.toml and docs/adr/*.md are allowed in
// the target and preserved, including a conflicting docs/adr/README.md that
// the layout copy skips.
func TestProjectNewPreseededBlueprintAndADRsPreserved(t *testing.T) {
	base := t.TempDir()
	layout := newOrchestrationLayout(t, filepath.Join(base, "layout"))
	target := filepath.Join(base, "demo")
	blueprintText := `schema = 1
preset = "minimal"

[[app]]
name = "demo"
layer = "service"
port = 9001
components = []
adrs = ["0001"]
`
	writeMainFixture(t, target, "blueprint.toml", blueprintText)
	writeMainFixture(t, target, "docs/adr/0001-architecture.md", "# ADR 0001 custom\n")
	writeMainFixture(t, target, "docs/adr/README.md", "# custom adr readme\n")

	args := []string{
		"project", "new", target,
		"--layout", layout,
		"--module", "github.com/example/demo",
		"--preset", "minimal",
		"--json",
	}
	var stdout, stderr bytes.Buffer
	code := executeWith(append(append([]string{}, args...), "--dry-run"), &stdout, &stderr, Deps{ToolRunner: &fakeToolRunner{}, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("dry-run exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}
	plan := decodeProjectNew(t, stdout.String())
	foundSkip := false
	for _, action := range plan.Docs {
		if action.Path == "docs/adr/README.md" {
			foundSkip = action.Action == "skip-existing"
		}
		if action.Path == "AGENTS.md" && action.Action != "create" {
			t.Errorf("AGENTS.md action = %q, want create", action.Action)
		}
	}
	if !foundSkip {
		t.Errorf("pre-seeded docs/adr/README.md was not planned as skip-existing: %+v", plan.Docs)
	}

	fake := &fakeToolRunner{writeArtifacts: true}
	stdout.Reset()
	stderr.Reset()
	code = executeWith(args, &stdout, &stderr, Deps{ToolRunner: fake, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}
	projecttestMustFile(t, target, "blueprint.toml", blueprintText)
	projecttestMustFile(t, target, "docs/adr/0001-architecture.md", "# ADR 0001 custom\n")
	projecttestMustFile(t, target, "docs/adr/README.md", "# custom adr readme\n")
	if _, err := os.Stat(filepath.Join(target, "app/service/demo/cmd/wire_gen.go")); err != nil {
		t.Errorf("app step did not run with pre-seeded target: %v", err)
	}
}

func stepStatuses(out projectNewJSON) map[string]string {
	m := make(map[string]string, len(out.Steps))
	for _, step := range out.Steps {
		m[step.ID] = step.Status
	}
	return m
}

func orchestrationArgs(t *testing.T, base, layout, target string) []string {
	t.Helper()
	_ = base
	return []string{
		"project", "new", target,
		"--layout", layout,
		"--module", "github.com/example/xianke",
		"--name", "xianke",
		"--preset", "default",
		"--json",
	}
}

func seedResumeTarget(t *testing.T, base string) (layout, target string) {
	t.Helper()
	layout = newOrchestrationLayout(t, filepath.Join(base, "layout"))
	target = filepath.Join(base, "xianke")
	writeMainFixture(t, target, "blueprint.toml", sampleBlueprint)
	writeMainFixture(t, target, "docs/adr/0001-arch.md", "# ADR 0001\n")
	return layout, target
}

// TestProjectNewAppFailureLeavesPrefixAndResumeCompletes simulates a later app
// failing: earlier apps and metadata stay, the failed app rolls back, dry-run
// previews the remaining steps and --resume completes once without duplicates.
func TestProjectNewAppFailureLeavesPrefixAndResumeCompletes(t *testing.T) {
	base := t.TempDir()
	layout, target := seedResumeTarget(t, base)
	args := orchestrationArgs(t, base, layout, target)

	failing := &fakeToolRunner{failStep: "wire", failAppDir: "app/admin/ops", writeArtifacts: true}
	var stdout, stderr bytes.Buffer
	code := executeWith(args, &stdout, &stderr, Deps{ToolRunner: failing, Catalog: &component.EmbeddedCatalog{}})
	if code == 0 {
		t.Fatalf("failing run exit = 0, want failure; stdout:\n%s", stdout.String())
	}
	failure := decodeProjectNewError(t, stdout.String())
	if failure.Error.Code != "step_failed" {
		t.Errorf("error.code = %q, want step_failed", failure.Error.Code)
	}
	if !strings.Contains(failure.Error.Message, "app:ops") || !strings.Contains(failure.Error.Message, "--resume") {
		t.Errorf("error.message = %q, want failing step and resume hint", failure.Error.Message)
	}

	rec, err := metaLoad(target)
	if err != nil {
		t.Fatalf("load metadata after failure: %v", err)
	}
	if len(rec.Apps) != 1 || rec.Apps[0].Name != "fulfillment" || rec.Apps[0].Layer != "service" {
		t.Fatalf("metadata apps after failure = %+v, want completed fulfillment prefix", rec.Apps)
	}
	if len(rec.Apps[0].Components) != 0 {
		t.Errorf("fulfillment components = %+v, want none before component step", rec.Apps[0].Components)
	}
	if rec.Project.Preset != "default" {
		t.Errorf("metadata preset = %q, want default", rec.Project.Preset)
	}
	for _, absent := range []string{"app/admin/ops", "api/ops", "deploy/compose/services/ops.yml"} {
		if _, err := os.Stat(filepath.Join(target, filepath.FromSlash(absent))); !os.IsNotExist(err) {
			t.Errorf("%s exists after failed app rollback", absent)
		}
	}
	projecttestMustFile(t, target, "blueprint.toml", sampleBlueprint)
	projecttestMustFile(t, target, "docs/adr/0001-arch.md", "# ADR 0001\n")

	before := snapshotTree(t, target)
	dryFake := &fakeToolRunner{}
	stdout.Reset()
	stderr.Reset()
	code = executeWith(append(append([]string{}, args...), "--resume", "--dry-run"), &stdout, &stderr, Deps{ToolRunner: dryFake, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("resume dry-run exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}
	dry := decodeProjectNew(t, stdout.String())
	wantDry := map[string]string{
		"skeleton":               "satisfied",
		"app:fulfillment":        "satisfied",
		"app:ops":                "pending",
		"app:staff":              "pending",
		"components:fulfillment": "pending",
		"components:ops":         "pending",
		"components:staff":       "pending",
		"docs:render":            "pending",
	}
	if got := stepStatuses(dry); !reflect.DeepEqual(got, wantDry) {
		t.Errorf("resume dry-run statuses = %v, want %v", got, wantDry)
	}
	if len(dryFake.requests) == 0 || dryFake.requests[0].ProjectRoot != target {
		t.Errorf("resume dry-run preflight requests = %+v, want target root %s", dryFake.requests, target)
	}
	if after := snapshotTree(t, target); after != before {
		t.Errorf("resume dry-run modified the target")
	}

	resumeFake := &fakeToolRunner{writeArtifacts: true}
	stdout.Reset()
	stderr.Reset()
	code = executeWith(append(append([]string{}, args...), "--resume"), &stdout, &stderr, Deps{ToolRunner: resumeFake, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("resume exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}
	resumed := decodeProjectNew(t, stdout.String())
	wantResumed := map[string]string{
		"skeleton":               "satisfied",
		"app:fulfillment":        "satisfied",
		"app:ops":                "done",
		"app:staff":              "done",
		"components:fulfillment": "done",
		"components:ops":         "done",
		"components:staff":       "done",
		"docs:render":            "done",
	}
	if got := stepStatuses(resumed); !reflect.DeepEqual(got, wantResumed) {
		t.Errorf("resume statuses = %v, want %v", got, wantResumed)
	}
	wantToolSteps := []string{"preflight"}
	for _, appDir := range []string{"app/admin/ops", "app/interface/staff"} {
		_ = appDir
		wantToolSteps = append(wantToolSteps, "preflight", "conf", "api", "tidy", "wire")
	}
	for range 3 {
		wantToolSteps = append(wantToolSteps, "preflight", "conf", "tidy", "wire", "build")
	}
	if !reflect.DeepEqual(resumeFake.steps, wantToolSteps) {
		t.Errorf("resume tool steps = %v, want %v", resumeFake.steps, wantToolSteps)
	}

	rec, err = metaLoad(target)
	if err != nil {
		t.Fatalf("load metadata after resume: %v", err)
	}
	if len(rec.Apps) != 3 {
		t.Fatalf("metadata apps after resume = %d, want 3:\n%+v", len(rec.Apps), rec.Apps)
	}
	for _, app := range rec.Apps {
		wantCount := map[string]int{"fulfillment": 3, "ops": 1, "staff": 2}[app.Name]
		if len(app.Components) != wantCount {
			t.Errorf("app %s has %d components, want %d: %+v", app.Name, len(app.Components), wantCount, app.Components)
		}
	}
	conf := readMainFile(t, filepath.Join(target, "app/service/fulfillment/internal/conf/conf.proto"))
	if strings.Count(conf, "Database database = 1") != 1 || strings.Count(conf, "RocketMQ rocketmq = 3") != 1 {
		t.Errorf("fulfillment conf seams duplicated:\n%s", conf)
	}
	metadataBefore := readMainFile(t, filepath.Join(target, "kratos-kit.toml"))
	afterSuccess := snapshotTree(t, target)

	// Re-running --resume after success is a no-op: no duplicate metadata,
	// files or tool calls.
	rerunFake := &fakeToolRunner{writeArtifacts: true}
	stdout.Reset()
	stderr.Reset()
	code = executeWith(append(append([]string{}, args...), "--resume"), &stdout, &stderr, Deps{ToolRunner: rerunFake, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("second resume exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}
	if len(rerunFake.steps) != 0 {
		t.Errorf("second resume ran tools: %v", rerunFake.steps)
	}
	if got := readMainFile(t, filepath.Join(target, "kratos-kit.toml")); got != metadataBefore {
		t.Errorf("second resume changed metadata:\n%s", got)
	}
	if after := snapshotTree(t, target); after != afterSuccess {
		t.Errorf("second resume modified the target tree")
	}
}

// TestProjectNewComponentFailureRollsBackAndResumes simulates a component
// install failing after all apps are created: the app skeleton and earlier
// components stay consistent and resume only installs the remaining
// components.
func TestProjectNewComponentFailureRollsBackAndResumes(t *testing.T) {
	base := t.TempDir()
	layout, target := seedResumeTarget(t, base)
	args := orchestrationArgs(t, base, layout, target)

	failing := &fakeToolRunner{failStep: "build", failAppDir: "app/admin/ops", writeArtifacts: true}
	var stdout, stderr bytes.Buffer
	code := executeWith(args, &stdout, &stderr, Deps{ToolRunner: failing, Catalog: &component.EmbeddedCatalog{}})
	if code == 0 {
		t.Fatalf("failing run exit = 0, want failure; stdout:\n%s", stdout.String())
	}
	failure := decodeProjectNewError(t, stdout.String())
	if failure.Error.Code != "step_failed" || !strings.Contains(failure.Error.Message, "components:ops") {
		t.Errorf("failure = %+v, want step_failed for components:ops", failure.Error)
	}

	rec, err := metaLoad(target)
	if err != nil {
		t.Fatalf("load metadata after failure: %v", err)
	}
	if len(rec.Apps) != 3 {
		t.Fatalf("metadata apps after failure = %d, want all 3 apps", len(rec.Apps))
	}
	for _, app := range rec.Apps {
		switch app.Name {
		case "fulfillment":
			if len(app.Components) != 3 {
				t.Errorf("fulfillment components = %+v, want 3", app.Components)
			}
		case "ops", "staff":
			if len(app.Components) != 0 {
				t.Errorf("%s components = %+v, want none after failed rollback", app.Name, app.Components)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(target, "app/admin/ops/internal/data/postgres.go")); !os.IsNotExist(err) {
		t.Errorf("failed component step left files behind")
	}
	opsConf := readMainFile(t, filepath.Join(target, "app/admin/ops/internal/conf/conf.proto"))
	if strings.Contains(opsConf, "Database") {
		t.Errorf("failed component step left conf.proto seams:\n%s", opsConf)
	}
	if _, err := os.Stat(filepath.Join(target, "app/admin/ops/cmd/main.go")); err != nil {
		t.Errorf("failed component rollback removed the app skeleton: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "app/service/fulfillment/internal/data/postgres.go")); err != nil {
		t.Errorf("earlier component install was lost: %v", err)
	}

	dryFake := &fakeToolRunner{}
	stdout.Reset()
	stderr.Reset()
	code = executeWith(append(append([]string{}, args...), "--resume", "--dry-run"), &stdout, &stderr, Deps{ToolRunner: dryFake, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("resume dry-run exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}
	dry := decodeProjectNew(t, stdout.String())
	wantDry := map[string]string{
		"skeleton":               "satisfied",
		"app:fulfillment":        "satisfied",
		"app:ops":                "satisfied",
		"app:staff":              "satisfied",
		"components:fulfillment": "satisfied",
		"components:ops":         "pending",
		"components:staff":       "pending",
		"docs:render":            "pending",
	}
	if got := stepStatuses(dry); !reflect.DeepEqual(got, wantDry) {
		t.Errorf("resume dry-run statuses = %v, want %v", got, wantDry)
	}

	resumeFake := &fakeToolRunner{writeArtifacts: true}
	stdout.Reset()
	stderr.Reset()
	code = executeWith(append(append([]string{}, args...), "--resume"), &stdout, &stderr, Deps{ToolRunner: resumeFake, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("resume exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}
	wantResumeSteps := []string{"preflight"}
	for range 2 {
		wantResumeSteps = append(wantResumeSteps, "preflight", "conf", "tidy", "wire", "build")
	}
	if !reflect.DeepEqual(resumeFake.steps, wantResumeSteps) {
		t.Errorf("resume tool steps = %v, want %v", resumeFake.steps, wantResumeSteps)
	}
	rec, err = metaLoad(target)
	if err != nil {
		t.Fatalf("load metadata after resume: %v", err)
	}
	for _, app := range rec.Apps {
		wantCount := map[string]int{"fulfillment": 3, "ops": 1, "staff": 2}[app.Name]
		if len(app.Components) != wantCount {
			t.Errorf("app %s components = %+v, want %d", app.Name, app.Components, wantCount)
		}
	}
	opsConf = readMainFile(t, filepath.Join(target, "app/admin/ops/internal/conf/conf.proto"))
	if strings.Count(opsConf, "Database database = 1") != 1 {
		t.Errorf("ops conf.proto seams duplicated or missing:\n%s", opsConf)
	}
	staffConf := readMainFile(t, filepath.Join(target, "app/interface/staff/internal/conf/conf.proto"))
	if strings.Count(staffConf, "Clients clients = 3") != 1 {
		t.Errorf("staff conf.proto seams duplicated or missing:\n%s", staffConf)
	}
}

// TestProjectNewPresetGitSourceRecordedInMetadata pins the git preset source
// record (URL + resolved ref/commit) and temporary clone cleanup.
func TestProjectNewPresetGitSourceRecordedInMetadata(t *testing.T) {
	base := t.TempDir()
	layout := newOrchestrationLayout(t, filepath.Join(base, "layout"))
	repo := filepath.Join(base, "preset-repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	initGitRepo(t, repo)
	writeMainFixture(t, repo, "preset.toml", `schema = 1
name = "gitbare"
description = "Git bare preset"
`)
	commit := commitAll(t, repo, "preset")
	gitTestCmd(t, repo, "tag", "v1")
	url := "file://" + filepath.ToSlash(repo)
	target := filepath.Join(base, "gitproj")

	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Chdir(t.TempDir())

	fake := &fakeToolRunner{}
	var stdout, stderr bytes.Buffer
	code := executeWith([]string{
		"project", "new", target,
		"--layout", layout,
		"--module", "github.com/example/gitproj",
		"--preset", url,
		"--preset-ref", "v1",
		"--json",
	}, &stdout, &stderr, Deps{ToolRunner: fake, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("git preset project new exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}
	out := decodeProjectNew(t, stdout.String())
	if out.Preset == nil || out.Preset.Source.Kind != "git" || out.Preset.Source.Ref != "v1" || out.Preset.Source.Commit != commit {
		t.Errorf("preset = %+v, want git ref v1 commit %s", out.Preset, commit)
	}
	rec, err := metaLoad(target)
	if err != nil {
		t.Fatalf("load metadata: %v", err)
	}
	if rec.Project.Preset != url || rec.Project.PresetRef != "v1" || rec.Project.PresetCommit != commit {
		t.Errorf("metadata preset source = %+v, want %s @ v1 %s", rec.Project, url, commit)
	}
	if _, err := os.Stat(filepath.Join(target, "preset.toml")); !os.IsNotExist(err) {
		t.Errorf("git preset file copied into project")
	}
	if entries, err := os.ReadDir(tmp); err != nil || len(entries) != 0 {
		t.Errorf("temporary preset clone left behind: %v %v", entries, err)
	}
}

// TestProjectNewPresetOnlyRendersPresetAppRelations covers the declared
// responsibility and depends_on intent of preset apps without a blueprint:
// declared values render, omitted depends_on stays TODO, and explicit []
// renders as declared-none both at project creation and after docs render.
func TestProjectNewPresetOnlyRendersPresetAppRelations(t *testing.T) {
	base := t.TempDir()
	layout := newOrchestrationLayout(t, filepath.Join(base, "layout"))
	presetDir := filepath.Join(base, "preset")
	writeMainFixture(t, presetDir, "preset.toml", `schema = 1
name = "shop"
description = "Shop preset"

[profiles.service]
port = 9000
components = []

[profiles.admin]
port = 9000
components = []

[profiles.interface]
port = 8080
components = []

[[apps]]
name = "catalog"
layer = "service"
port = 9003
components = []
responsibility = "商品目录"

[[apps]]
name = "orders"
layer = "service"
port = 9004
components = []
depends_on = []
responsibility = "订单管理"

[[apps]]
name = "gate"
layer = "interface"
port = 8080
components = []
depends_on = ["catalog", "orders"]
responsibility = "接入网关"
`)
	target := filepath.Join(base, "shop")
	t.Chdir(t.TempDir())
	var stdout, stderr bytes.Buffer
	code := executeWith([]string{
		"project", "new", target,
		"--layout", layout,
		"--module", "github.com/example/shop",
		"--preset", presetDir,
		"--json",
	}, &stdout, &stderr, Deps{ToolRunner: &fakeToolRunner{writeArtifacts: true}, Catalog: &component.EmbeddedCatalog{}})
	if code != 0 {
		t.Fatalf("preset-only project new exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}

	assertPresetRelations := func(t *testing.T, target string) {
		t.Helper()
		architecture := readMainFile(t, filepath.Join(target, "docs", "spec", "architecture.md"))
		for _, want := range []string{
			"| `catalog` | service | `app/service/catalog` | 9003 | gRPC | 无 | 商品目录 | TODO: 调用关系未在 blueprint 声明 |",
			"| `orders` | service | `app/service/orders` | 9004 | gRPC | 无 | 订单管理 | 无 |",
			"| `gate` | interface | `app/interface/gate` | 8080 | HTTP | 无 | 接入网关 | catalog, orders |",
			"- 应用 `catalog`：TODO: 调用关系未在 blueprint 声明",
			"- 应用 `orders`：无跨应用调用",
			"- 应用 `gate` → 应用 `catalog`",
			"- 应用 `gate` → 应用 `orders`",
			`if_gate -->|"依赖"| svc_catalog`,
			`if_gate -->|"依赖"| svc_orders`,
		} {
			if !strings.Contains(architecture, want) {
				t.Errorf("architecture.md missing %q:\n%s", want, architecture)
			}
		}
		for _, app := range []string{"catalog", "orders", "gate"} {
			if strings.Contains(architecture, "`"+app+"` | service | `app/service/"+app+"` | 9003 | gRPC | 无 | TODO: 职责") {
				t.Errorf("catalog responsibility rendered as TODO")
			}
		}
		if strings.Contains(architecture, "| `gate` | interface | `app/interface/gate` | 8080 | HTTP | 无 | 接入网关 | TODO: 调用关系") {
			t.Errorf("gate declared depends_on rendered as TODO")
		}
	}
	assertPresetRelations(t, target)

	t.Chdir(target)
	if _, stderr, code := runDocsRenderAt(t, "--force", "--json"); code != 0 {
		t.Fatalf("docs render on preset-only project exit = %d; stderr:\n%s", code, stderr)
	}
	assertPresetRelations(t, target)
}
