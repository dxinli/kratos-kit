package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/component"
)

const minimalBlueprint = `schema = 1
preset = "minimal"
`

func TestBlueprintValidatePresetResolution(t *testing.T) {
	t.Run("missing preset and flag", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		writeBlueprint(t, cwd, `schema = 1
[[app]]
name = "svc"
layer = "service"
port = 9001
components = []
`)
		stdout, _, code := runBlueprint(t, "blueprint", "validate", "--json")
		if code == 0 {
			t.Fatalf("missing preset succeeded:\n%s", stdout)
		}
		failure := decodeBlueprintFailure(t, stdout)
		if !hasBlueprintErrorPath(failure, "schema_invalid", "preset") {
			t.Errorf("errors = %+v, want schema_invalid at preset", failure.Errors)
		}
	})

	t.Run("preset flag supplies omitted blueprint preset", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		writeBlueprint(t, cwd, `schema = 1
[[app]]
name = "svc"
layer = "service"
port = 9001
`)
		out := decodeBlueprintValidate(t, mustRunBlueprint(t, "blueprint", "validate", "--preset", "default", "--json"))
		if out.Preset.Name != "default" {
			t.Errorf("preset = %+v, want default", out.Preset)
		}
		wantApps := []blueprintAppJSON{{Name: "svc", Layer: "service", Port: 9001, Components: []string{"postgres", "sqlc", "rocketmq"}}}
		if !reflect.DeepEqual(out.Apps, wantApps) {
			t.Errorf("apps = %+v, want %+v", out.Apps, wantApps)
		}
		wantPacks := []string{"service-data", "messaging", "api-policies"}
		if !reflect.DeepEqual(out.Packs, wantPacks) {
			t.Errorf("packs = %v, want %v", out.Packs, wantPacks)
		}
	})

	t.Run("preset conflict", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		writeBlueprint(t, cwd, `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 9001
components = []
`)
		stdout, _, code := runBlueprint(t, "blueprint", "validate", "--preset", "default", "--json")
		if code == 0 {
			t.Fatalf("conflicting preset succeeded:\n%s", stdout)
		}
		failure := decodeBlueprintFailure(t, stdout)
		if !hasBlueprintErrorPath(failure, "invalid_preset", "preset") {
			t.Errorf("errors = %+v, want invalid_preset at preset", failure.Errors)
		}
	})

	t.Run("same preset confirmed", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		writeBlueprint(t, cwd, minimalBlueprint)
		out := decodeBlueprintValidate(t, mustRunBlueprint(t, "blueprint", "validate", "--preset", "minimal", "--json"))
		if out.Preset.Name != "minimal" || out.Preset.Source.Kind != "builtin" {
			t.Errorf("preset = %+v, want builtin minimal", out.Preset)
		}
		if out.Packs == nil || len(out.Packs) != 0 {
			t.Errorf("packs = %#v, want []", out.Packs)
		}
	})

	t.Run("unknown preset", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		writeBlueprint(t, cwd, `schema = 1
preset = "does-not-exist"
`)
		stdout, _, code := runBlueprint(t, "blueprint", "validate", "--json")
		if code == 0 {
			t.Fatalf("unknown preset succeeded:\n%s", stdout)
		}
		failure := decodeBlueprintFailure(t, stdout)
		if !hasBlueprintError(failure, "preset_not_found", "") {
			t.Errorf("errors = %+v, want preset_not_found", failure.Errors)
		}
	})

	t.Run("preset_ref with builtin rejected", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		writeBlueprint(t, cwd, `schema = 1
preset = "default"
preset_ref = "main"
`)
		stdout, _, code := runBlueprint(t, "blueprint", "validate", "--json")
		if code == 0 {
			t.Fatalf("preset_ref on builtin succeeded:\n%s", stdout)
		}
		failure := decodeBlueprintFailure(t, stdout)
		if !hasBlueprintErrorPath(failure, "invalid_preset", "preset_ref") {
			t.Errorf("errors = %+v, want invalid_preset at preset_ref", failure.Errors)
		}
	})

	t.Run("preset_ref flag on builtin rejected", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		writeBlueprint(t, cwd, `schema = 1
preset = "minimal"
`)
		stdout, _, code := runBlueprint(t, "blueprint", "validate", "--preset-ref", "main", "--json")
		if code == 0 {
			t.Fatalf("--preset-ref on builtin succeeded:\n%s", stdout)
		}
		failure := decodeBlueprintFailure(t, stdout)
		if !hasBlueprintErrorPath(failure, "invalid_preset", "preset_ref") {
			t.Errorf("errors = %+v, want invalid_preset at preset_ref", failure.Errors)
		}
	})

	t.Run("external local preset", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		writeMainFixture(t, filepath.Join(cwd, "presets", "company"), "preset.toml", `schema = 1
name = "company"
description = "Company preset"
extra_packs = ["messaging"]
[profiles.service]
port = 9100
components = ["logging"]
`)
		writeBlueprint(t, cwd, `schema = 1
preset = "./presets/company"
[[app]]
name = "svc"
layer = "service"
`)
		out := decodeBlueprintValidate(t, mustRunBlueprint(t, "blueprint", "validate", "--json"))
		if out.Preset.Name != "company" || out.Preset.Source.Kind != "path" {
			t.Errorf("preset = %+v, want path company", out.Preset)
		}
		wantValue := filepath.Join(cwd, "presets", "company")
		if out.Preset.Source.Value != wantValue {
			t.Errorf("preset source value = %q, want %q", out.Preset.Source.Value, wantValue)
		}
		wantApps := []blueprintAppJSON{{Name: "svc", Layer: "service", Port: 9100, Components: []string{"logging"}}}
		if !reflect.DeepEqual(out.Apps, wantApps) {
			t.Errorf("apps = %+v, want %+v", out.Apps, wantApps)
		}
		if !reflect.DeepEqual(out.Packs, []string{"messaging"}) {
			t.Errorf("packs = %v, want [messaging]", out.Packs)
		}
	})

	t.Run("invalid external preset error included", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		writeMainFixture(t, filepath.Join(cwd, "bad"), "preset.toml", `schema = 2
name = "bad"
description = "Bad"
`)
		writeBlueprint(t, cwd, `schema = 1
preset = "./bad"
`)
		stdout, _, code := runBlueprint(t, "blueprint", "validate", "--json")
		if code == 0 {
			t.Fatalf("invalid preset succeeded:\n%s", stdout)
		}
		failure := decodeBlueprintFailure(t, stdout)
		if !hasBlueprintError(failure, "invalid_preset", "") {
			t.Errorf("errors = %+v, want invalid_preset", failure.Errors)
		}
	})

	t.Run("preset apps used when blueprint omits apps", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		writeMainFixture(t, filepath.Join(cwd, "preset-apps"), "preset.toml", `schema = 1
name = "app-preset"
description = "Preset with apps"
[[apps]]
name = "core"
layer = "service"
port = 9004
components = ["logging"]
`)
		writeBlueprint(t, cwd, `schema = 1
preset = "./preset-apps"
`)
		out := decodeBlueprintValidate(t, mustRunBlueprint(t, "blueprint", "validate", "--json"))
		wantApps := []blueprintAppJSON{{Name: "core", Layer: "service", Port: 9004, Components: []string{"logging"}}}
		if !reflect.DeepEqual(out.Apps, wantApps) {
			t.Errorf("apps = %+v, want preset app core %+v", out.Apps, wantApps)
		}
		plan := decodeBlueprintPlan(t, mustRunBlueprint(t, "blueprint", "plan", "--json"))
		if len(plan.Steps) != 3 || plan.Steps[0].ID != "app:core" || plan.Steps[1].ID != "components:core" || plan.Steps[2].ID != "docs:render" {
			t.Errorf("plan steps = %+v, want app:core, components:core, docs:render", plan.Steps)
		}
		if !reflect.DeepEqual(plan.Steps[1].Components, []string{"logging"}) {
			t.Errorf("components:core closure = %v, want [logging]", plan.Steps[1].Components)
		}
	})

	t.Run("blueprint apps replace preset apps", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		writeMainFixture(t, filepath.Join(cwd, "preset-apps"), "preset.toml", `schema = 1
name = "app-preset"
description = "Preset with apps"
[[apps]]
name = "core"
layer = "service"
port = 9004
components = ["logging"]
`)
		writeBlueprint(t, cwd, `schema = 1
preset = "./preset-apps"
[[app]]
name = "own"
layer = "service"
port = 9005
components = []
`)
		out := decodeBlueprintValidate(t, mustRunBlueprint(t, "blueprint", "validate", "--json"))
		wantApps := []blueprintAppJSON{{Name: "own", Layer: "service", Port: 9005, Components: []string{}}}
		if !reflect.DeepEqual(out.Apps, wantApps) {
			t.Errorf("apps = %+v, want only blueprint app %+v", out.Apps, wantApps)
		}
	})
}

func TestBlueprintValidationRules(t *testing.T) {
	cases := []struct {
		name      string
		blueprint string
		setup     func(t *testing.T, dir string)
		wantCode  string
		wantPath  string
		wantText  string
	}{
		{
			name:      "unsupported schema",
			blueprint: "schema = 2\npreset = \"minimal\"\n",
			wantCode:  "schema_invalid",
			wantPath:  "schema",
		},
		{
			name:      "missing schema",
			blueprint: "preset = \"minimal\"\n",
			wantCode:  "schema_invalid",
			wantPath:  "schema",
		},
		{
			name:      "toml syntax error",
			blueprint: "schema = 1\n[",
			wantCode:  "schema_invalid",
		},
		{
			name:      "unknown top-level field",
			blueprint: "schema = 1\npreset = \"minimal\"\nmystery = 1\n",
			wantCode:  "unknown_field",
			wantPath:  "mystery",
		},
		{
			name: "unknown app field including policies",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 9001
components = []
policies = { "api.page.default_size" = 10 }
`,
			wantCode: "unknown_field",
			wantPath: "app[0].policies",
		},
		{
			name: "port wrong type",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = "9001"
components = []
`,
			wantCode: "schema_invalid",
			wantPath: "app[0].port",
		},
		{
			name: "port out of range",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 70000
components = []
`,
			wantCode: "schema_invalid",
			wantPath: "app[0].port",
		},
		{
			name: "missing app name",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
layer = "service"
port = 9001
`,
			wantCode: "schema_invalid",
			wantPath: "app[0].name",
		},
		{
			name: "invalid app name",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "Bad_Name"
layer = "service"
port = 9001
`,
			wantCode: "schema_invalid",
			wantPath: "app[0].name",
		},
		{
			name: "invalid app layer",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "job"
port = 9001
`,
			wantCode: "invalid_layer",
			wantPath: "app[0].layer",
		},
		{
			name: "missing app layer",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "svc"
port = 9001
`,
			wantCode: "invalid_layer",
			wantPath: "app[0].layer",
		},
		{
			name: "duplicate app name",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 9001
components = []
[[app]]
name = "svc"
layer = "service"
port = 9002
components = []
`,
			wantCode: "duplicate_name",
			wantPath: "app[1].name",
		},
		{
			name: "duplicate name across app and frontend",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "staff"
layer = "service"
port = 9001
components = []
[[frontend]]
name = "staff"
framework = "react"
kind = "web"
`,
			wantCode: "duplicate_name",
			wantPath: "frontend[0].name",
		},
		{
			name: "duplicate name across app and external system",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "erp"
layer = "service"
port = 9001
components = []
[[external_system]]
name = "erp"
kind = "http"
`,
			wantCode: "duplicate_name",
			wantPath: "external_system[0].name",
		},
		{
			name: "duplicate data ownership subject",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 9001
components = []
[[data_ownership]]
subject = "svc.data"
owner = "svc"
[[data_ownership]]
subject = "svc.data"
owner = "svc"
`,
			wantCode: "duplicate_name",
			wantPath: "data_ownership[1].subject",
		},
		{
			name: "unknown component",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 9001
components = ["nope"]
`,
			wantCode: "unknown_component",
			wantPath: "app[0].components[0]",
		},
		{
			name: "component layer mismatch",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 9001
components = ["grpc-client"]
`,
			wantCode: "component_layer_mismatch",
			wantPath: "app[0].components[0]",
		},
		{
			name: "duplicate component",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 9001
components = ["logging", "logging"]
`,
			wantCode: "duplicate_component",
			wantPath: "app[0].components[1]",
		},
		{
			name: "self dependency",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "gate"
layer = "interface"
port = 8080
components = []
depends_on = ["gate"]
`,
			wantCode: "dependency_cycle",
			wantPath: "app[0].depends_on[0]",
		},
		{
			name: "dependency cycle between service apps",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "a"
layer = "service"
port = 9001
components = []
depends_on = ["b"]
[[app]]
name = "b"
layer = "service"
port = 9002
components = []
depends_on = ["a"]
`,
			wantCode: "dependency_cycle",
		},
		{
			name: "dangling app dependency",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "gate"
layer = "interface"
port = 8080
components = []
depends_on = ["ghost"]
`,
			wantCode: "dangling_reference",
			wantPath: "app[0].depends_on[0]",
		},
		{
			name: "service app cannot declare depends_on",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "a"
layer = "service"
port = 9001
components = []
depends_on = ["b"]
[[app]]
name = "b"
layer = "service"
port = 9002
components = []
`,
			wantCode: "invalid_dependency",
			wantPath: "app[0].depends_on[0]",
		},
		{
			name: "interface app cannot depend on interface app",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "a"
layer = "interface"
port = 8080
components = []
depends_on = ["b"]
[[app]]
name = "b"
layer = "interface"
port = 8081
components = []
`,
			wantCode: "invalid_dependency",
			wantPath: "app[0].depends_on[0]",
		},
		{
			name: "duplicate depends_on",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "gate"
layer = "interface"
port = 8080
components = []
depends_on = ["svc", "svc"]
[[app]]
name = "svc"
layer = "service"
port = 9001
components = []
`,
			wantCode: "duplicate_reference",
			wantPath: "app[0].depends_on[1]",
		},
		{
			name: "dangling external dependency",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 9001
components = []
external_deps = ["ghost"]
`,
			wantCode: "dangling_reference",
			wantPath: "app[0].external_deps[0]",
		},
		{
			name: "duplicate external dependency",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 9001
components = []
external_deps = ["erp", "erp"]
[[external_system]]
name = "erp"
kind = "http"
`,
			wantCode: "duplicate_reference",
			wantPath: "app[0].external_deps[1]",
		},
		{
			name: "invalid frontend framework",
			blueprint: `schema = 1
preset = "minimal"
[[frontend]]
name = "web"
framework = "React!"
kind = "web"
`,
			wantCode: "schema_invalid",
			wantPath: "frontend[0].framework",
		},
		{
			name: "invalid frontend kind",
			blueprint: `schema = 1
preset = "minimal"
[[frontend]]
name = "web"
framework = "react"
kind = "tv"
`,
			wantCode: "schema_invalid",
			wantPath: "frontend[0].kind",
		},
		{
			name: "dangling frontend dependency",
			blueprint: `schema = 1
preset = "minimal"
[[frontend]]
name = "web"
framework = "react"
kind = "web"
depends_on = ["ghost"]
`,
			wantCode: "dangling_reference",
			wantPath: "frontend[0].depends_on[0]",
		},
		{
			name: "frontend dependency must target interface",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 9001
components = []
[[frontend]]
name = "web"
framework = "react"
kind = "web"
depends_on = ["svc"]
`,
			wantCode: "invalid_dependency",
			wantPath: "frontend[0].depends_on[0]",
		},
		{
			name: "invalid external system kind",
			blueprint: `schema = 1
preset = "minimal"
[[external_system]]
name = "erp"
kind = "ftp"
`,
			wantCode: "schema_invalid",
			wantPath: "external_system[0].kind",
		},
		{
			name: "data ownership owner missing app",
			blueprint: `schema = 1
preset = "minimal"
[[data_ownership]]
subject = "stores"
owner = "ghost"
`,
			wantCode: "dangling_reference",
			wantPath: "data_ownership[0].owner",
		},
		{
			name: "data ownership missing subject",
			blueprint: `schema = 1
preset = "minimal"
[[data_ownership]]
owner = "svc"
`,
			wantCode: "schema_invalid",
			wantPath: "data_ownership[0].subject",
		},
		{
			name: "data ownership missing owner",
			blueprint: `schema = 1
preset = "minimal"
[[data_ownership]]
subject = "stores"
`,
			wantCode: "schema_invalid",
			wantPath: "data_ownership[0].owner",
		},
		{
			name: "invalid adr reference format",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 9001
components = []
adrs = ["12"]
`,
			wantCode: "invalid_adr_reference",
			wantPath: "app[0].adrs[0]",
		},
		{
			name: "missing adr file",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 9001
components = []
adrs = ["0099"]
`,
			wantCode: "dangling_reference",
			wantPath: "app[0].adrs[0]",
		},
		{
			name: "duplicate adr reference",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 9001
components = []
adrs = ["0001", "0001"]
`,
			setup: func(t *testing.T, dir string) {
				writeADR(t, dir, "0001-svc.md")
			},
			wantCode: "duplicate_reference",
			wantPath: "app[0].adrs[1]",
		},
		{
			name: "frontend invalid adr reference",
			blueprint: `schema = 1
preset = "minimal"
[[frontend]]
name = "web"
framework = "react"
kind = "web"
adrs = ["not-an-adr"]
`,
			wantCode: "invalid_adr_reference",
			wantPath: "frontend[0].adrs[0]",
		},
		{
			name: "unknown policy override",
			blueprint: `schema = 1
preset = "default"
[policies]
"api.unknown.key" = 1
`,
			wantCode: "invalid_policy_override",
			wantPath: "policies.api.unknown.key",
		},
		{
			name: "policy override type mismatch",
			blueprint: `schema = 1
preset = "default"
[policies]
"api.page.default_size" = "ten"
`,
			wantCode: "invalid_policy_override",
			wantPath: "policies.api.page.default_size",
		},
		{
			name: "policy override invalid value type",
			blueprint: `schema = 1
preset = "default"
[policies]
"api.page.default_size" = [1, 2]
`,
			wantCode: "invalid_policy_override",
			wantPath: "policies.api.page.default_size",
		},
		{
			name: "policy override on minimal preset",
			blueprint: `schema = 1
preset = "minimal"
[policies]
"api.page.default_size" = 10
`,
			wantCode: "invalid_policy_override",
			wantPath: "policies.api.page.default_size",
		},
		{
			name: "port conflict explicit",
			blueprint: `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 9001
components = []
[[app]]
name = "ops"
layer = "admin"
port = 9001
components = []
`,
			wantCode: "port_conflict",
			wantPath: "app[1].port",
			wantText: "svc",
		},
		{
			name: "port conflict default profile ports",
			blueprint: `schema = 1
preset = "default"
[[app]]
name = "a"
layer = "service"
[[app]]
name = "b"
layer = "service"
`,
			wantCode: "port_conflict",
			wantPath: "app[1].port",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cwd := t.TempDir()
			t.Chdir(cwd)
			writeBlueprint(t, cwd, tc.blueprint)
			if tc.setup != nil {
				tc.setup(t, cwd)
			}
			before := snapshotTree(t, cwd)
			stdout, stderr, code := runBlueprint(t, "blueprint", "validate", "--json")
			if code == 0 {
				t.Fatalf("expected failure, got success:\n%s", stdout)
			}
			failure := decodeBlueprintFailure(t, stdout)
			if failure.Path == "" {
				t.Errorf("failure path is empty")
			}
			if !hasBlueprintError(failure, tc.wantCode, tc.wantPath) {
				t.Errorf("errors = %+v, want code %q path %q", failure.Errors, tc.wantCode, tc.wantPath)
			}
			if tc.wantText != "" {
				found := false
				for _, e := range failure.Errors {
					if strings.Contains(e.Message, tc.wantText) {
						found = true
					}
				}
				if !found {
					t.Errorf("errors = %+v, want message containing %q", failure.Errors, tc.wantText)
				}
			}
			if stderr == "" {
				t.Errorf("failure wrote nothing to stderr")
			}
			if after := snapshotTree(t, cwd); after != before {
				t.Errorf("failed validate modified tree:\nbefore:\n%s\nafter:\n%s", before, after)
			}
		})
	}
}

func TestBlueprintValidateUsesInjectedCatalog(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	catalog := &fakePresetCatalog{manifests: map[string]component.Manifest{
		"a": {Schema: 1, Name: "a", Category: "data", Layers: []string{"service"}, Description: "A", Requires: []string{"b"}},
		"b": {Schema: 1, Name: "b", Category: "data", Layers: []string{"service"}, Description: "B", Requires: []string{"a"}},
		"widget": {
			Schema: 1, Name: "widget", Category: "data", Layers: []string{"interface"},
			Description: "Widget", RulePacks: []string{"messaging"},
		},
	}}
	writeBlueprint(t, cwd, `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 9001
components = ["a"]
`)
	var stdout, stderr bytes.Buffer
	code := executeWith([]string{"blueprint", "validate", "--json"}, &stdout, &stderr, Deps{Catalog: catalog})
	if code == 0 {
		t.Fatalf("cycle in injected catalog succeeded:\n%s", stdout.String())
	}
	failure := decodeBlueprintFailure(t, stdout.String())
	if !hasBlueprintErrorPath(failure, "dependency_cycle", "app[0].components") {
		t.Errorf("errors = %+v, want dependency_cycle at app[0].components", failure.Errors)
	}

	writeBlueprint(t, cwd, `schema = 1
preset = "minimal"
[[app]]
name = "gate"
layer = "interface"
components = ["widget"]
`)
	stdout.Reset()
	stderr.Reset()
	code = executeWith([]string{"blueprint", "validate", "--json"}, &stdout, &stderr, Deps{Catalog: catalog})
	if code != 0 {
		t.Fatalf("validate with injected catalog failed: exit %d, stderr:\n%s", code, stderr.String())
	}
	out := decodeBlueprintValidate(t, stdout.String())
	if !reflect.DeepEqual(out.Packs, []string{"messaging", "interface-client"}) {
		t.Errorf("packs = %v, want [messaging interface-client]", out.Packs)
	}
}

func TestBlueprintValidateADRResolution(t *testing.T) {
	t.Run("adr-dir override", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		writeBlueprint(t, cwd, `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 9001
components = []
adrs = ["0001-custom"]
`)
		writeMainFixture(t, filepath.Join(cwd, "adrs"), "0001-custom.md", "# ADR\n")
		out := decodeBlueprintValidate(t, mustRunBlueprint(t, "blueprint", "validate", "--adr-dir", "adrs", "--json"))
		if !out.OK {
			t.Fatalf("validate with --adr-dir failed")
		}
	})

	t.Run("adr id matches slugged file", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		writeBlueprint(t, cwd, `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 9001
components = []
adrs = ["0001"]
`)
		writeADR(t, cwd, "0001-fulfillment.md")
		decodeBlueprintValidate(t, mustRunBlueprint(t, "blueprint", "validate", "--json"))
	})

	t.Run("project root docs/adr preferred", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		writeMainFixture(t, cwd, "kratos-kit.toml", "schema = 1\n[project]\nname = \"demo\"\nlayout = \"builtin\"\n")
		writeMainFixture(t, filepath.Join(cwd, "docs", "adr"), "0001-root.md", "# root\n")
		writeBlueprint(t, filepath.Join(cwd, "sub"), `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 9001
components = []
adrs = ["0001-root"]
`)
		writeMainFixture(t, filepath.Join(cwd, "sub", "docs", "adr"), "0001-local.md", "# local\n")
		decodeBlueprintValidate(t, mustRunBlueprint(t, "blueprint", "validate", "sub/blueprint.toml", "--json"))
	})

	t.Run("missing adr directory fails with dangling_reference", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		writeBlueprint(t, cwd, `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 9001
components = []
adrs = ["0001"]
`)
		stdout, _, code := runBlueprint(t, "blueprint", "validate", "--json")
		if code == 0 {
			t.Fatalf("missing ADR directory succeeded")
		}
		failure := decodeBlueprintFailure(t, stdout)
		if !hasBlueprintErrorPath(failure, "dangling_reference", "app[0].adrs[0]") {
			t.Errorf("errors = %+v, want dangling_reference", failure.Errors)
		}
	})
}

func TestBlueprintValidationCollectsAndSortsErrors(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	writeBlueprint(t, cwd, `schema = 1
preset = "default"
unknown_top = 1
[[app]]
name = "a"
layer = "service"
port = 9001
components = ["nope"]
adrs = ["bad"]
[[app]]
name = "a"
layer = "admin"
port = 9001
components = ["grpc-client"]
`)
	before := snapshotTree(t, cwd)
	stdout, _, code := runBlueprint(t, "blueprint", "validate", "--json")
	if code == 0 {
		t.Fatalf("multiple errors succeeded:\n%s", stdout)
	}
	failure := decodeBlueprintFailure(t, stdout)
	wantCodes := []string{"unknown_field", "unknown_component", "invalid_adr_reference", "duplicate_name", "port_conflict", "component_layer_mismatch"}
	for _, code := range wantCodes {
		if !hasBlueprintError(failure, code, "") {
			t.Errorf("errors = %+v, missing %s", failure.Errors, code)
		}
	}
	for i := 1; i < len(failure.Errors); i++ {
		prev, cur := failure.Errors[i-1], failure.Errors[i]
		if cur.Path < prev.Path || (cur.Path == prev.Path && cur.Code < prev.Code) {
			t.Errorf("errors are not sorted by path/code: %+v", failure.Errors)
			break
		}
	}
	beforeJSON := stdout
	second, _, _ := runBlueprint(t, "blueprint", "validate", "--json")
	if second != beforeJSON {
		t.Errorf("error output is not deterministic:\nfirst:\n%s\nsecond:\n%s", beforeJSON, second)
	}
	if after := snapshotTree(t, cwd); after != before {
		t.Errorf("failed validation modified tree:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestBlueprintValidateMissingVsEmptyDependsOn(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	writeBlueprint(t, cwd, `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 9001
components = []
[[frontend]]
name = "web"
framework = "react"
kind = "web"
`)
	decodeBlueprintValidate(t, mustRunBlueprint(t, "blueprint", "validate", "--json"))
	writeBlueprint(t, cwd, `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 9001
components = []
depends_on = []
[[frontend]]
name = "web"
framework = "react"
kind = "web"
depends_on = []
`)
	decodeBlueprintValidate(t, mustRunBlueprint(t, "blueprint", "validate", "--json"))
}

func TestBlueprintPlanProjectContextStatuses(t *testing.T) {
	workspace := t.TempDir()
	t.Chdir(workspace)
	blueprintPath := writeBlueprint(t, workspace, `schema = 1
preset = "default"
[[app]]
name = "fulfillment"
layer = "service"
port = 9004
components = ["postgres", "sqlc"]
[[app]]
name = "gate"
layer = "interface"
port = 8080
components = ["redis"]
[[frontend]]
name = "staff-web"
framework = "react"
kind = "web"
depends_on = ["gate"]
[[external_system]]
name = "erp"
kind = "http"
[[app]]
name = "worker"
layer = "service"
port = 9006
components = []
`)
	_ = blueprintPath

	project := filepath.Join(workspace, "demo")
	writeMainFixture(t, project, "kratos-kit.toml", `schema = 1
[project]
name = "demo"
layout = "builtin"
preset = "default"

[[app]]
name = "fulfillment"
layer = "service"
port = 9004
image = "layout/fulfillment"

[[app.component]]
name = "postgres"
source = "embedded"
`)

	plan := decodeBlueprintPlan(t, mustRunBlueprint(t, "blueprint", "plan", "--project", project, "--json"))
	if !plan.Project.Exists {
		t.Errorf("project.exists = false, want true")
	}
	if plan.Project.Dir != filepath.ToSlash(project) {
		t.Errorf("project.dir = %q, want %q", plan.Project.Dir, filepath.ToSlash(project))
	}
	wantPacks := []string{"service-data", "interface-client", "api-policies"}
	if !reflect.DeepEqual(plan.Packs, wantPacks) {
		t.Errorf("packs = %v, want %v", plan.Packs, wantPacks)
	}
	statuses := map[string]string{}
	for _, step := range plan.Steps {
		statuses[step.ID] = step.Status
	}
	if statuses["app:fulfillment"] != "satisfied" {
		t.Errorf("app:fulfillment status = %q, want satisfied", statuses["app:fulfillment"])
	}
	if statuses["components:fulfillment"] != "pending" {
		t.Errorf("components:fulfillment status = %q, want pending (sqlc missing)", statuses["components:fulfillment"])
	}
	if statuses["app:gate"] != "pending" || statuses["components:gate"] != "pending" {
		t.Errorf("gate statuses = app %q components %q, want pending", statuses["app:gate"], statuses["components:gate"])
	}
	if statuses["app:worker"] != "pending" {
		t.Errorf("app:worker status = %q, want pending", statuses["app:worker"])
	}
	if _, ok := statuses["components:worker"]; ok {
		t.Errorf("worker has no components, so it must not have a component_add step: %+v", plan.Steps)
	}
	if statuses["docs:render"] != "pending" {
		t.Errorf("docs:render status = %q, want pending", statuses["docs:render"])
	}
	for _, step := range plan.Steps {
		if step.Kind == "docs_render" {
			if !reflect.DeepEqual(step.Files, expectedManagedDocs(wantPacks)) {
				t.Errorf("docs files = %v, want %v", step.Files, expectedManagedDocs(wantPacks))
			}
		}
	}

	// Complete fulfillment components and register gate; docs still missing.
	writeMainFixture(t, project, "kratos-kit.toml", `schema = 1
[project]
name = "demo"
layout = "builtin"

[[app]]
name = "fulfillment"
layer = "service"
port = 9004
image = "layout/fulfillment"

[[app.component]]
name = "postgres"
source = "embedded"

[[app.component]]
name = "sqlc"
source = "embedded"

[[app]]
name = "gate"
layer = "interface"
port = 8080
image = "layout/gate"

[[app.component]]
name = "redis"
source = "embedded"
`)
	plan = decodeBlueprintPlan(t, mustRunBlueprint(t, "blueprint", "plan", "--project", project, "--json"))
	statuses = map[string]string{}
	for _, step := range plan.Steps {
		statuses[step.ID] = step.Status
	}
	if statuses["app:fulfillment"] != "satisfied" || statuses["components:fulfillment"] != "satisfied" {
		t.Errorf("fulfillment statuses = %q / %q, want satisfied", statuses["app:fulfillment"], statuses["components:fulfillment"])
	}
	if statuses["app:gate"] != "satisfied" || statuses["components:gate"] != "satisfied" {
		t.Errorf("gate statuses = %q / %q, want satisfied", statuses["app:gate"], statuses["components:gate"])
	}
	if statuses["docs:render"] != "pending" {
		t.Errorf("docs:render status = %q, want pending before files exist", statuses["docs:render"])
	}

	// Create every managed doc file; docs step becomes satisfied.
	for _, rel := range expectedManagedDocs(wantPacks) {
		writeMainFixture(t, project, rel, "# doc\n")
	}
	plan = decodeBlueprintPlan(t, mustRunBlueprint(t, "blueprint", "plan", "--project", project, "--json"))
	statuses = map[string]string{}
	for _, step := range plan.Steps {
		statuses[step.ID] = step.Status
	}
	for _, id := range []string{"app:fulfillment", "components:fulfillment", "app:gate", "components:gate", "docs:render"} {
		if statuses[id] != "satisfied" {
			t.Errorf("%s status = %q, want satisfied", id, statuses[id])
		}
	}
	if statuses["app:worker"] != "pending" {
		t.Errorf("app:worker status = %q, want pending", statuses["app:worker"])
	}

	// Metadata port mismatch makes the app pending again.
	writeMainFixture(t, project, "kratos-kit.toml", `schema = 1
[project]
name = "demo"
layout = "builtin"

[[app]]
name = "fulfillment"
layer = "service"
port = 9999
image = "layout/fulfillment"

[[app.component]]
name = "postgres"
source = "embedded"

[[app.component]]
name = "sqlc"
source = "embedded"
`)
	plan = decodeBlueprintPlan(t, mustRunBlueprint(t, "blueprint", "plan", "--project", project, "--json"))
	statuses = map[string]string{}
	for _, step := range plan.Steps {
		statuses[step.ID] = step.Status
	}
	if statuses["app:fulfillment"] != "pending" {
		t.Errorf("app:fulfillment status = %q after port mismatch, want pending", statuses["app:fulfillment"])
	}
}

func TestBlueprintPlanProjectContextMissingAndUpward(t *testing.T) {
	t.Run("explicit project without metadata is all pending", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		writeBlueprint(t, cwd, minimalBlueprint)
		project := filepath.Join(cwd, "future")
		if err := os.MkdirAll(project, 0o755); err != nil {
			t.Fatal(err)
		}
		plan := decodeBlueprintPlan(t, mustRunBlueprint(t, "blueprint", "plan", "--project", project, "--json"))
		if plan.Project.Exists {
			t.Errorf("project.exists = true, want false")
		}
		if plan.Project.Dir != filepath.ToSlash(project) {
			t.Errorf("project.dir = %q, want %q", plan.Project.Dir, filepath.ToSlash(project))
		}
		for _, step := range plan.Steps {
			if step.Status != "pending" {
				t.Errorf("step %s status = %q, want pending", step.ID, step.Status)
			}
		}
	})

	t.Run("cwd upward finds project root and blueprint", func(t *testing.T) {
		root := t.TempDir()
		writeBlueprint(t, root, `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "service"
port = 9001
components = []
`)
		writeMainFixture(t, root, "kratos-kit.toml", `schema = 1
[project]
name = "demo"
layout = "builtin"

[[app]]
name = "svc"
layer = "service"
port = 9001
image = "layout/svc"
`)
		sub := filepath.Join(root, "nested", "dir")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		t.Chdir(sub)
		before := snapshotTree(t, root)
		plan := decodeBlueprintPlan(t, mustRunBlueprint(t, "blueprint", "plan", "--json"))
		if !plan.Project.Exists {
			t.Errorf("project.exists = false, want true from upward search")
		}
		if plan.Project.Dir != filepath.ToSlash(filepath.Join("..", "..")) {
			t.Errorf("project.dir = %q, want ../../", plan.Project.Dir)
		}
		if plan.Blueprint != filepath.ToSlash(filepath.Join("..", "..", "blueprint.toml")) {
			t.Errorf("blueprint path = %q", plan.Blueprint)
		}
		status := map[string]string{}
		for _, step := range plan.Steps {
			status[step.ID] = step.Status
		}
		if status["app:svc"] != "satisfied" {
			t.Errorf("app:svc status = %q, want satisfied", status["app:svc"])
		}
		if after := snapshotTree(t, root); after != before {
			t.Errorf("plan modified project tree:\nbefore:\n%s\nafter:\n%s", before, after)
		}
	})
}

func TestBlueprintPlanFailureHasNoPartialPlan(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	writeBlueprint(t, cwd, `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "bad"
port = 9001
`)
	before := snapshotTree(t, cwd)
	stdout, stderr, code := runBlueprint(t, "blueprint", "plan", "--json")
	if code == 0 {
		t.Fatalf("invalid plan succeeded:\n%s", stdout)
	}
	failure := decodeBlueprintFailure(t, stdout)
	if !hasBlueprintErrorPath(failure, "invalid_layer", "app[0].layer") {
		t.Errorf("errors = %+v, want invalid_layer", failure.Errors)
	}
	if strings.Contains(stdout, `"steps"`) {
		t.Errorf("failure JSON contains partial steps:\n%s", stdout)
	}
	if stderr == "" {
		t.Errorf("failure wrote nothing to stderr")
	}
	if after := snapshotTree(t, cwd); after != before {
		t.Errorf("failed plan modified tree:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	// Human plan failure is readable and non-zero.
	stdout, stderr, code = runBlueprint(t, "blueprint", "plan")
	if code == 0 {
		t.Fatalf("invalid human plan succeeded:\n%s", stdout)
	}
	if stdout != "" {
		t.Errorf("human failure printed a partial plan:\n%s", stdout)
	}
	if !strings.Contains(stderr, "invalid_layer") || !strings.Contains(stderr, "app[0].layer") {
		t.Errorf("human failure not readable:\n%s", stderr)
	}
}

func TestBlueprintCommandsNeverWrite(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	writeBlueprint(t, cwd, `schema = 1
preset = "default"
[[app]]
name = "svc"
layer = "service"
port = 9004
components = ["postgres", "sqlc"]
adrs = ["0001"]
[policies]
"api.page.default_size" = 10
`)
	writeADR(t, cwd, "0001-svc.md")
	writeMainFixture(t, cwd, "kratos-kit.toml", `schema = 1
[project]
name = "demo"
layout = "builtin"

[[app]]
name = "svc"
layer = "service"
port = 9004
image = "layout/svc"

[[app.component]]
name = "postgres"
source = "embedded"
`)
	writeMainFixture(t, cwd, "docs/spec/data-model.md", "# consumer doc\n")
	before := snapshotTree(t, cwd)

	_ = mustRunBlueprint(t, "blueprint", "validate")
	_ = mustRunBlueprint(t, "blueprint", "validate", "--json")
	_ = mustRunBlueprint(t, "blueprint", "plan")
	_ = mustRunBlueprint(t, "blueprint", "plan", "--json")
	_ = mustRunBlueprint(t, "blueprint", "plan", "--project", cwd, "--json")
	for _, args := range [][]string{
		{"blueprint", "validate", "--json", "missing.toml"},
		{"blueprint", "plan", "--json", "missing.toml"},
		{"blueprint", "validate", "--json", "--preset", "minimal"},
		{"blueprint", "plan", "--json", "--preset", "minimal"},
	} {
		_, _, code := runBlueprint(t, args...)
		if code == 0 {
			t.Errorf("kratos-kit %s succeeded, want failure", strings.Join(args, " "))
		}
	}
	if after := snapshotTree(t, cwd); after != before {
		t.Errorf("blueprint commands modified the tree:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestBlueprintJSONFailureShapeIsSingleObject(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	writeBlueprint(t, cwd, `schema = 1
preset = "minimal"
[[app]]
name = "svc"
layer = "bad"
`)
	stdout, _, _ := runBlueprint(t, "blueprint", "validate", "--json")
	var raw map[string]any
	if err := json.Unmarshal([]byte(stdout), &raw); err != nil {
		t.Fatalf("stdout is not a single JSON object: %v\n%s", err, stdout)
	}
	if ok, _ := raw["ok"].(bool); ok {
		t.Errorf("failure object ok = true")
	}
	if _, ok := raw["path"].(string); !ok {
		t.Errorf("failure object missing path:\n%s", stdout)
	}
	if _, ok := raw["errors"].([]any); !ok {
		t.Errorf("failure object missing errors array:\n%s", stdout)
	}
}

func TestBlueprintValidateGitPreset(t *testing.T) {
	repo := t.TempDir()
	initGitRepo(t, repo)
	writePreset(t, repo, `schema = 1
name = "gitpreset"
description = "Git preset"
[profiles.service]
port = 9200
components = []
`)
	commit := commitAll(t, repo, "preset")
	gitTestCmd(t, repo, "tag", "v1")
	url := "file://" + filepath.ToSlash(repo)

	cwd := t.TempDir()
	t.Chdir(cwd)
	writeBlueprint(t, cwd, fmt.Sprintf(`schema = 1
preset = %q
preset_ref = "v1"
[[app]]
name = "svc"
layer = "service"
`, url))
	before := snapshotTree(t, cwd)
	out := decodeBlueprintValidate(t, mustRunBlueprint(t, "blueprint", "validate", "--json"))
	if out.Preset.Name != "gitpreset" || out.Preset.Source.Kind != "git" {
		t.Errorf("preset = %+v, want git gitpreset", out.Preset)
	}
	if out.Preset.Source.Value != url || out.Preset.Source.Ref != "v1" || out.Preset.Source.Commit != commit {
		t.Errorf("preset source = %+v, want url=%q ref=v1 commit=%q", out.Preset.Source, url, commit)
	}
	wantApps := []blueprintAppJSON{{Name: "svc", Layer: "service", Port: 9200, Components: []string{}}}
	if !reflect.DeepEqual(out.Apps, wantApps) {
		t.Errorf("apps = %+v, want %+v", out.Apps, wantApps)
	}
	if after := snapshotTree(t, cwd); after != before {
		t.Errorf("git preset validation modified working tree:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}
