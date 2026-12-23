package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/component"
)

// runPreset executes the root command with the embedded component catalog and
// returns stdout, stderr and the exit code.
func runPreset(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	return runMainAt(t, nil, nil, args...)
}

// mustRunPreset executes the root command and fails the test unless it exits 0.
func mustRunPreset(t *testing.T, args ...string) string {
	t.Helper()
	stdout, stderr, code := runPreset(t, args...)
	if code != 0 {
		t.Fatalf("kratos-kit %s exit code = %d, want 0; stderr:\n%s", strings.Join(args, " "), code, stderr)
	}
	return stdout
}

type presetProfilesJSON struct {
	Service   presetProfileJSON `json:"service"`
	Admin     presetProfileJSON `json:"admin"`
	Interface presetProfileJSON `json:"interface"`
}

type presetProfileJSON struct {
	Port       int      `json:"port"`
	Components []string `json:"components"`
}

type presetSourceJSON struct {
	Kind   string `json:"kind"`
	Value  string `json:"value"`
	Ref    string `json:"ref"`
	Commit string `json:"commit"`
}

type presetListEntryJSON struct {
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Source      presetSourceJSON   `json:"source"`
	Extends     *string            `json:"extends"`
	ExtraPacks  []string           `json:"extra_packs"`
	Profiles    presetProfilesJSON `json:"profiles"`
}

func TestPresetListHuman(t *testing.T) {
	cwd := t.TempDir()
	writeMainFixture(t, cwd, "sentinel.txt", "keep\n")
	t.Chdir(cwd)

	stdout := mustRunPreset(t, "preset", "list")
	for _, want := range []string{"NAME", "DESCRIPTION", "EXTENDS", "default", "minimal"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("preset list output missing %q:\n%s", want, stdout)
		}
	}
	assertEntriesUnchanged(t, cwd, []string{"sentinel.txt"})
}

func TestPresetListJSON(t *testing.T) {
	cwd := t.TempDir()
	writeMainFixture(t, cwd, "sentinel.txt", "keep\n")
	t.Chdir(cwd)

	stdout := mustRunPreset(t, "preset", "list", "--json")
	var entries []presetListEntryJSON
	if err := json.Unmarshal([]byte(stdout), &entries); err != nil {
		t.Fatalf("preset list --json is not valid JSON: %v\n%s", err, stdout)
	}
	if len(entries) != 2 {
		t.Fatalf("preset list --json len = %d, want 2\n%s", len(entries), stdout)
	}
	if entries[0].Name != "default" || entries[1].Name != "minimal" {
		t.Fatalf("preset list --json names = [%s, %s], want sorted [default, minimal]", entries[0].Name, entries[1].Name)
	}

	def := entries[0]
	if def.Description == "" {
		t.Error("default description is empty")
	}
	if def.Source.Kind != "builtin" || def.Source.Value != "default" {
		t.Errorf("default source = %+v, want builtin default", def.Source)
	}
	if def.Extends != nil {
		t.Errorf("default extends = %q, want null/omitted", *def.Extends)
	}
	if !reflect.DeepEqual(def.ExtraPacks, []string{"api-policies"}) {
		t.Errorf("default extra_packs = %v, want [api-policies]", def.ExtraPacks)
	}
	wantProfiles := presetProfilesJSON{
		Service:   presetProfileJSON{Port: 9000, Components: []string{"postgres", "sqlc", "rocketmq"}},
		Admin:     presetProfileJSON{Port: 9000, Components: []string{"postgres", "sqlc", "rocketmq"}},
		Interface: presetProfileJSON{Port: 8080, Components: []string{"redis", "grpc-client", "client-contract"}},
	}
	if !reflect.DeepEqual(def.Profiles, wantProfiles) {
		t.Errorf("default profiles = %+v, want %+v", def.Profiles, wantProfiles)
	}

	min := entries[1]
	if min.Source.Kind != "builtin" || min.Source.Value != "minimal" {
		t.Errorf("minimal source = %+v, want builtin minimal", min.Source)
	}
	if len(min.ExtraPacks) != 0 || min.ExtraPacks == nil {
		t.Errorf("minimal extra_packs = %#v, want []", min.ExtraPacks)
	}
	wantMinimal := presetProfilesJSON{
		Service:   presetProfileJSON{Port: 9000, Components: []string{}},
		Admin:     presetProfileJSON{Port: 9000, Components: []string{}},
		Interface: presetProfileJSON{Port: 8080, Components: []string{}},
	}
	if !reflect.DeepEqual(min.Profiles, wantMinimal) {
		t.Errorf("minimal profiles = %+v, want %+v", min.Profiles, wantMinimal)
	}
	assertEntriesUnchanged(t, cwd, []string{"sentinel.txt"})
}

// assertEntriesUnchanged asserts that root contains exactly the listed regular
// files and no other files or directories.
func assertEntriesUnchanged(t *testing.T, root string, want []string) {
	t.Helper()
	var got []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		got = append(got, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	sort.Strings(got)
	wantSorted := append([]string(nil), want...)
	sort.Strings(wantSorted)
	if !reflect.DeepEqual(got, wantSorted) {
		t.Errorf("files in %s = %v, want %v", root, got, wantSorted)
	}
}

type presetAppJSON struct {
	Name           string   `json:"name"`
	Layer          string   `json:"layer"`
	Port           int      `json:"port"`
	Components     []string `json:"components"`
	DependsOn      []string `json:"depends_on"`
	Responsibility string   `json:"responsibility"`
}

type presetShowJSON struct {
	Name         string             `json:"name"`
	Description  string             `json:"description"`
	Source       presetSourceJSON   `json:"source"`
	Extends      *string            `json:"extends"`
	ExtendsChain []string           `json:"extends_chain"`
	Profiles     presetProfilesJSON `json:"profiles"`
	Apps         []presetAppJSON    `json:"apps"`
	ExtraPacks   []string           `json:"extra_packs"`
	Policies     map[string]any     `json:"policies"`
	DocTemplate  *string            `json:"doc_template"`
	Packs        []string           `json:"packs"`
}

func decodeShow(t *testing.T, stdout string) presetShowJSON {
	t.Helper()
	var show presetShowJSON
	if err := json.Unmarshal([]byte(stdout), &show); err != nil {
		t.Fatalf("preset show --json is not valid JSON: %v\n%s", err, stdout)
	}
	return show
}

func TestPresetShowDefaultJSON(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)

	show := decodeShow(t, mustRunPreset(t, "preset", "show", "default", "--json"))
	if show.Name != "default" {
		t.Errorf("name = %q, want default", show.Name)
	}
	if show.Description == "" {
		t.Error("description is empty")
	}
	if show.Source.Kind != "builtin" || show.Source.Value != "default" {
		t.Errorf("source = %+v, want builtin default", show.Source)
	}
	if show.Extends != nil {
		t.Errorf("extends = %q, want null", *show.Extends)
	}
	if show.ExtendsChain == nil || len(show.ExtendsChain) != 0 {
		t.Errorf("extends_chain = %#v, want []", show.ExtendsChain)
	}
	wantProfiles := presetProfilesJSON{
		Service:   presetProfileJSON{Port: 9000, Components: []string{"postgres", "sqlc", "rocketmq"}},
		Admin:     presetProfileJSON{Port: 9000, Components: []string{"postgres", "sqlc", "rocketmq"}},
		Interface: presetProfileJSON{Port: 8080, Components: []string{"redis", "grpc-client", "client-contract"}},
	}
	if !reflect.DeepEqual(show.Profiles, wantProfiles) {
		t.Errorf("profiles = %+v, want %+v", show.Profiles, wantProfiles)
	}
	if show.Apps == nil || len(show.Apps) != 0 {
		t.Errorf("apps = %#v, want []", show.Apps)
	}
	if !reflect.DeepEqual(show.ExtraPacks, []string{"api-policies"}) {
		t.Errorf("extra_packs = %v, want [api-policies]", show.ExtraPacks)
	}
	wantPolicies := map[string]any{
		"api.page.default_size":    float64(20),
		"api.page.max_size":        float64(100),
		"api.export.sync_max_rows": float64(50000),
		"api.idempotency.ttl":      "24h",
		"api.batch.max_items":      float64(200),
		"api.upload.temp_ttl":      "24h",
	}
	if !reflect.DeepEqual(show.Policies, wantPolicies) {
		t.Errorf("policies = %#v, want %#v", show.Policies, wantPolicies)
	}
	if show.DocTemplate != nil {
		t.Errorf("doc_template = %q, want null", *show.DocTemplate)
	}
	wantPacks := []string{"service-data", "messaging", "interface-client", "api-policies"}
	if !reflect.DeepEqual(show.Packs, wantPacks) {
		t.Errorf("packs = %v, want %v", show.Packs, wantPacks)
	}
	assertEntriesUnchanged(t, cwd, nil)
}

func TestPresetShowMinimalJSON(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)

	show := decodeShow(t, mustRunPreset(t, "preset", "show", "minimal", "--json"))
	if show.Name != "minimal" || show.Source.Kind != "builtin" || show.Source.Value != "minimal" {
		t.Errorf("minimal show = %+v", show)
	}
	wantProfiles := presetProfilesJSON{
		Service:   presetProfileJSON{Port: 9000, Components: []string{}},
		Admin:     presetProfileJSON{Port: 9000, Components: []string{}},
		Interface: presetProfileJSON{Port: 8080, Components: []string{}},
	}
	if !reflect.DeepEqual(show.Profiles, wantProfiles) {
		t.Errorf("profiles = %+v, want %+v", show.Profiles, wantProfiles)
	}
	if show.ExtraPacks == nil || len(show.ExtraPacks) != 0 {
		t.Errorf("extra_packs = %#v, want []", show.ExtraPacks)
	}
	if show.Apps == nil || len(show.Apps) != 0 {
		t.Errorf("apps = %#v, want []", show.Apps)
	}
	if show.Policies == nil || len(show.Policies) != 0 {
		t.Errorf("policies = %#v, want {}", show.Policies)
	}
	if show.ExtendsChain == nil || len(show.ExtendsChain) != 0 {
		t.Errorf("extends_chain = %#v, want []", show.ExtendsChain)
	}
	if show.Packs == nil || len(show.Packs) != 0 {
		t.Errorf("packs = %#v, want []", show.Packs)
	}
	if show.DocTemplate != nil {
		t.Errorf("doc_template = %q, want null", *show.DocTemplate)
	}
}

func TestPresetShowHumanSections(t *testing.T) {
	t.Chdir(t.TempDir())

	stdout := mustRunPreset(t, "preset", "show", "default")
	for _, want := range []string{
		"Name: default",
		"Source: builtin",
		"Extends:",
		"Profiles:",
		"service",
		"9000",
		"postgres, sqlc, rocketmq",
		"interface",
		"8080",
		"redis, grpc-client, client-contract",
		"Extra packs:",
		"api-policies",
		"Packs:",
		"service-data",
		"messaging",
		"interface-client",
		"Policies:",
		"api.page.default_size",
		"Apps:",
		"Doc template:",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("preset show human output missing %q:\n%s", want, stdout)
		}
	}
}

// writePreset writes preset.toml under dir.
func writePreset(t *testing.T, dir, manifest string) {
	t.Helper()
	writeMainFixture(t, dir, "preset.toml", manifest)
}

// snapshotTree captures every file and directory under root so read-only tests
// can assert an exact before/after match.
func snapshotTree(t *testing.T, root string) string {
	t.Helper()
	var entries []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			entries = append(entries, "D "+rel)
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			entries = append(entries, "L "+rel+" -> "+target)
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		entries = append(entries, "F "+rel+" "+hex.EncodeToString(sum[:]))
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	sort.Strings(entries)
	return strings.Join(entries, "\n")
}

func gitTestCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func initGitRepo(t *testing.T, dir string) {
	t.Helper()
	gitTestCmd(t, dir, "init", "--quiet")
	gitTestCmd(t, dir, "config", "user.email", "preset@example.com")
	gitTestCmd(t, dir, "config", "user.name", "preset")
}

func commitAll(t *testing.T, dir, message string) string {
	t.Helper()
	gitTestCmd(t, dir, "add", "-A")
	gitTestCmd(t, dir, "commit", "--quiet", "-m", message)
	return gitTestCmd(t, dir, "rev-parse", "HEAD")
}

const externalPresetManifest = `schema = 1
name = "company"
description = "Company stack"
doc_template = "docs/architecture.md.tmpl"
extra_packs = ["messaging", "api-policies"]

[profiles.service]
port = 9101
components = ["postgres"]

[profiles.interface]
port = 8181
components = ["grpc-client"]

[policies]
"api.page.default_size" = 50

[[apps]]
name = "orders"
layer = "service"
port = 9102
components = ["postgres", "sqlc"]
depends_on = []
responsibility = "Order management"
`

func TestPresetShowExternalLocalPath(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	presetDir := filepath.Join(cwd, "presets", "company")
	writePreset(t, presetDir, externalPresetManifest)
	writeMainFixture(t, presetDir, "docs/architecture.md.tmpl", "# template\n")
	// A local directory named "default" must require ./default; a bare
	// "default" still resolves the builtin preset.
	writePreset(t, filepath.Join(cwd, "default"), `schema = 1
name = "default"
description = "Local default shadow"
`)
	before := snapshotTree(t, cwd)

	stdout := mustRunPreset(t, "preset", "show", "presets/company", "--json")
	show := decodeShow(t, stdout)
	if show.Name != "company" || show.Description != "Company stack" {
		t.Errorf("name/description = %q/%q", show.Name, show.Description)
	}
	wantPath := filepath.Join(presetDir)
	if show.Source.Kind != "path" || show.Source.Value != wantPath {
		t.Errorf("source = %+v, want path %s", show.Source, wantPath)
	}
	wantProfiles := presetProfilesJSON{
		Service:   presetProfileJSON{Port: 9101, Components: []string{"postgres"}},
		Admin:     presetProfileJSON{Port: 9000, Components: []string{}},
		Interface: presetProfileJSON{Port: 8181, Components: []string{"grpc-client"}},
	}
	if !reflect.DeepEqual(show.Profiles, wantProfiles) {
		t.Errorf("profiles = %+v, want %+v", show.Profiles, wantProfiles)
	}
	if len(show.Apps) != 1 {
		t.Fatalf("apps = %#v, want one app", show.Apps)
	}
	wantApp := presetAppJSON{Name: "orders", Layer: "service", Port: 9102, Components: []string{"postgres", "sqlc"}, DependsOn: []string{}, Responsibility: "Order management"}
	if !reflect.DeepEqual(show.Apps[0], wantApp) {
		t.Errorf("app = %+v, want %+v", show.Apps[0], wantApp)
	}
	if !reflect.DeepEqual(show.ExtraPacks, []string{"messaging", "api-policies"}) {
		t.Errorf("extra_packs = %v", show.ExtraPacks)
	}
	if !reflect.DeepEqual(show.Policies, map[string]any{"api.page.default_size": float64(50)}) {
		t.Errorf("policies = %#v", show.Policies)
	}
	if show.DocTemplate == nil || *show.DocTemplate != "docs/architecture.md.tmpl" {
		t.Errorf("doc_template = %v, want docs/architecture.md.tmpl", show.DocTemplate)
	}
	wantPacks := []string{"service-data", "messaging", "interface-client", "api-policies"}
	if !reflect.DeepEqual(show.Packs, wantPacks) {
		t.Errorf("packs = %v, want %v", show.Packs, wantPacks)
	}
	if after := snapshotTree(t, cwd); after != before {
		t.Errorf("preset show modified the working tree:\nbefore:\n%s\nafter:\n%s", before, after)
	}

	builtin := decodeShow(t, mustRunPreset(t, "preset", "show", "default", "--json"))
	if builtin.Source.Kind != "builtin" || builtin.Name != "default" {
		t.Errorf("bare default resolved to %+v, want builtin default", builtin.Source)
	}
	localDefault := decodeShow(t, mustRunPreset(t, "preset", "show", "./default", "--json"))
	if localDefault.Source.Kind != "path" || localDefault.Name != "default" {
		t.Errorf("./default resolved to %+v, want local path", localDefault.Source)
	}
}

func TestPresetShowExtendsMerge(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	child := filepath.Join(cwd, "child")
	writePreset(t, filepath.Join(child, "base"), `schema = 1
name = "base"
description = "Base preset"
doc_template = "doc.tmpl"
extra_packs = ["api-policies", "service-data"]

[profiles.service]
port = 9100
components = ["postgres", "rocketmq"]

[profiles.admin]
port = 9200
components = ["postgres"]

[profiles.interface]
port = 8300
components = ["grpc-client"]

[policies]
"api.page.default_size" = 20
"api.idempotency.ttl" = "24h"
"feature.enabled" = true

[[apps]]
name = "legacy"
layer = "service"
port = 9300
components = ["postgres"]
depends_on = []
responsibility = "Old"
`)
	writeMainFixture(t, filepath.Join(child, "base"), "doc.tmpl", "# base template\n")
	writePreset(t, child, `schema = 1
name = "child"
description = "Child preset"
extends = "./base"
extra_packs = ["messaging"]

[profiles.service]
port = 9123
components = []

[profiles.admin]
components = ["postgres", "redis"]

[profiles.interface]
port = 8181

[policies]
"api.page.default_size" = 50
"feature.enabled" = true
"export.mode" = "async"

[[apps]]
name = "orders"
layer = "interface"
port = 8182
components = []
depends_on = []
responsibility = "Orders"
`)
	before := snapshotTree(t, cwd)

	show := decodeShow(t, mustRunPreset(t, "preset", "show", "./child", "--json"))
	if show.Name != "child" || show.Description != "Child preset" {
		t.Errorf("name/description = %q/%q", show.Name, show.Description)
	}
	if show.Extends == nil || *show.Extends != "./base" {
		t.Errorf("extends = %v, want ./base", show.Extends)
	}
	if !reflect.DeepEqual(show.ExtendsChain, []string{"base"}) {
		t.Errorf("extends_chain = %v, want [base]", show.ExtendsChain)
	}
	wantProfiles := presetProfilesJSON{
		Service:   presetProfileJSON{Port: 9123, Components: []string{}},
		Admin:     presetProfileJSON{Port: 9200, Components: []string{"postgres", "redis"}},
		Interface: presetProfileJSON{Port: 8181, Components: []string{"grpc-client"}},
	}
	if !reflect.DeepEqual(show.Profiles, wantProfiles) {
		t.Errorf("profiles = %+v, want %+v", show.Profiles, wantProfiles)
	}
	wantPolicies := map[string]any{
		"api.page.default_size": float64(50),
		"api.idempotency.ttl":   "24h",
		"feature.enabled":       true,
		"export.mode":           "async",
	}
	if !reflect.DeepEqual(show.Policies, wantPolicies) {
		t.Errorf("policies = %#v, want %#v", show.Policies, wantPolicies)
	}
	wantPacksList := []string{"service-data", "messaging", "api-policies"}
	if !reflect.DeepEqual(show.ExtraPacks, wantPacksList) {
		t.Errorf("extra_packs = %v, want %v", show.ExtraPacks, wantPacksList)
	}
	if len(show.Apps) != 1 {
		t.Fatalf("apps = %#v, want replaced app list", show.Apps)
	}
	wantApp := presetAppJSON{Name: "orders", Layer: "interface", Port: 8182, Components: []string{}, DependsOn: []string{}, Responsibility: "Orders"}
	if !reflect.DeepEqual(show.Apps[0], wantApp) {
		t.Errorf("app = %+v, want %+v", show.Apps[0], wantApp)
	}
	if show.DocTemplate == nil || *show.DocTemplate != "doc.tmpl" {
		t.Errorf("doc_template = %v, want inherited doc.tmpl", show.DocTemplate)
	}
	wantPacks := []string{"service-data", "messaging", "interface-client", "api-policies"}
	if !reflect.DeepEqual(show.Packs, wantPacks) {
		t.Errorf("packs = %v, want %v", show.Packs, wantPacks)
	}
	if after := snapshotTree(t, cwd); after != before {
		t.Errorf("preset show mutated the working tree:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestPresetShowExtendsCycleAndDepth(t *testing.T) {
	t.Run("cycle", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		writePreset(t, filepath.Join(cwd, "cycle"), `schema = 1
name = "cycle"
description = "Cycle"
extends = "."
`)
		stdout, stderr, code := runPreset(t, "preset", "show", "./cycle", "--json")
		if code == 0 {
			t.Fatal("cyclic preset succeeded, want failure")
		}
		var envelope presetErrorEnvelope
		if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
			t.Fatalf("invalid JSON error: %v\n%s", err, stdout)
		}
		if envelope.OK || envelope.Error.Code != "invalid_preset" || !hasDetailCode(envelope, "extends_cycle") {
			t.Errorf("error = %+v, want invalid_preset/extends_cycle", envelope.Error)
		}
		if !strings.Contains(stderr, "extends_cycle") && !strings.Contains(stdout, "extends_cycle") {
			t.Errorf("cycle diagnostics missing extends_cycle:\nstdout:%s\nstderr:%s", stdout, stderr)
		}
	})

	t.Run("depth 8 allowed", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		buildExtendsChain(t, filepath.Join(cwd, "chain"), 8)
		show := decodeShow(t, mustRunPreset(t, "preset", "show", "./chain", "--json"))
		if show.Name != "level0" || len(show.ExtendsChain) != 8 {
			t.Errorf("name/chain = %q/%v", show.Name, show.ExtendsChain)
		}
	})

	t.Run("depth 9 rejected", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		buildExtendsChain(t, filepath.Join(cwd, "chain"), 9)
		stdout, _, code := runPreset(t, "preset", "show", "./chain", "--json")
		if code == 0 {
			t.Fatal("preset deeper than 8 succeeded, want failure")
		}
		var envelope presetErrorEnvelope
		if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
			t.Fatalf("invalid JSON error: %v\n%s", err, stdout)
		}
		if !hasDetailCode(envelope, "extends_depth") {
			t.Errorf("error = %+v, want extends_depth detail", envelope.Error)
		}
	})
}

// buildExtendsChain creates a preset directory whose top preset extends a
// nested directory edges levels deep.
func buildExtendsChain(t *testing.T, root string, edges int) {
	t.Helper()
	dir := root
	for i := 0; i <= edges; i++ {
		var manifest strings.Builder
		fmt.Fprintf(&manifest, "schema = 1\nname = \"level%d\"\ndescription = \"Level %d\"\n", i, i)
		if i < edges {
			fmt.Fprintf(&manifest, "extends = \"./l%d\"\n", i+1)
		}
		writePreset(t, dir, manifest.String())
		dir = filepath.Join(dir, fmt.Sprintf("l%d", i+1))
	}
}

type presetErrorEnvelope struct {
	OK    bool `json:"ok"`
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Details []struct {
			Path    string `json:"path"`
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"details"`
	} `json:"error"`
}

func hasDetailCode(envelope presetErrorEnvelope, code string) bool {
	for _, detail := range envelope.Error.Details {
		if detail.Code == code {
			return true
		}
	}
	return false
}

func hasDetailPath(envelope presetErrorEnvelope, path string) bool {
	for _, detail := range envelope.Error.Details {
		if detail.Path == path {
			return true
		}
	}
	return false
}

func TestPresetShowValidationErrors(t *testing.T) {
	cases := []struct {
		name       string
		manifest   string
		ref        string
		extraArgs  []string
		setup      func(t *testing.T, cwd, caseDir string)
		wantCode   string
		wantDetail string
		wantPath   string
		wantText   []string
	}{
		{
			name:       "unsupported schema",
			manifest:   "schema = 2\nname = \"x\"\ndescription = \"X\"\n",
			wantCode:   "invalid_preset",
			wantDetail: "schema_invalid",
			wantPath:   "schema",
			wantText:   []string{"schema"},
		},
		{
			name:       "unknown top-level key",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"X\"\nbogus = true\n",
			wantCode:   "invalid_preset",
			wantDetail: "unknown_field",
			wantPath:   "bogus",
			wantText:   []string{"bogus", "preset.toml"},
		},
		{
			name:       "invalid name",
			manifest:   "schema = 1\nname = \"Bad\"\ndescription = \"X\"\n",
			wantCode:   "invalid_preset",
			wantDetail: "invalid_name",
			wantPath:   "name",
			wantText:   []string{"Bad"},
		},
		{
			name:       "empty description",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"\"\n",
			wantCode:   "invalid_preset",
			wantDetail: "invalid_description",
			wantPath:   "description",
		},
		{
			name:       "multiline description",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"line1\\nline2\"\n",
			wantCode:   "invalid_preset",
			wantDetail: "invalid_description",
			wantPath:   "description",
		},
		{
			name:       "unknown profile layer",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"X\"\n[profiles.worker]\nport = 9000\n",
			wantCode:   "invalid_preset",
			wantDetail: "invalid_layer",
			wantPath:   "profiles.worker",
			wantText:   []string{"worker"},
		},
		{
			name:       "port out of range",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"X\"\n[profiles.service]\nport = 70000\n",
			wantCode:   "invalid_preset",
			wantDetail: "invalid_port",
			wantPath:   "profiles.service.port",
			wantText:   []string{"70000"},
		},
		{
			name:       "unknown component",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"X\"\n[profiles.service]\ncomponents = [\"mysql\"]\n",
			wantCode:   "invalid_preset",
			wantDetail: "unknown_component",
			wantPath:   "profiles.service.components[0]",
			wantText:   []string{"mysql"},
		},
		{
			name:       "component layer mismatch",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"X\"\n[profiles.interface]\ncomponents = [\"postgres\"]\n",
			wantCode:   "invalid_preset",
			wantDetail: "component_layer_mismatch",
			wantPath:   "profiles.interface.components[0]",
			wantText:   []string{"postgres", "interface"},
		},
		{
			name:       "duplicate profile component",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"X\"\n[profiles.service]\ncomponents = [\"postgres\", \"postgres\"]\n",
			wantCode:   "invalid_preset",
			wantDetail: "duplicate_component",
			wantPath:   "profiles.service.components[1]",
		},
		{
			name:       "core extra pack rejected",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"X\"\nextra_packs = [\"core\"]\n",
			wantCode:   "invalid_preset",
			wantDetail: "unknown_rule_pack",
			wantPath:   "extra_packs[0]",
			wantText:   []string{"core"},
		},
		{
			name:       "duplicate extra pack",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"X\"\nextra_packs = [\"api-policies\", \"api-policies\"]\n",
			wantCode:   "invalid_preset",
			wantDetail: "duplicate_rule_pack",
			wantPath:   "extra_packs[1]",
		},
		{
			name:       "invalid policy key",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"X\"\n[policies]\n\"Bad.Key\" = 1\n",
			wantCode:   "invalid_preset",
			wantDetail: "invalid_policy_key",
			wantPath:   "policies.Bad.Key",
		},
		{
			name:       "invalid policy value array",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"X\"\n[policies]\n\"api.bad\" = [1, 2]\n",
			wantCode:   "invalid_preset",
			wantDetail: "invalid_policy_value",
			wantPath:   "policies.api.bad",
		},
		{
			name:       "invalid policy value float",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"X\"\n[policies]\n\"api.ratio\" = 1.5\n",
			wantCode:   "invalid_preset",
			wantDetail: "invalid_policy_value",
			wantPath:   "policies.api.ratio",
		},
		{
			name:       "app unknown field",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"X\"\n[[apps]]\nname = \"orders\"\nlayer = \"service\"\nadrs = [\"0001\"]\n",
			wantCode:   "invalid_preset",
			wantDetail: "unknown_field",
			wantText:   []string{"adrs"},
		},
		{
			name:       "app name conflicts with profile key",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"X\"\n[[apps]]\nname = \"service\"\nlayer = \"service\"\n",
			wantCode:   "invalid_preset",
			wantDetail: "invalid_app",
			wantPath:   "apps[0].name",
		},
		{
			name:       "duplicate app name",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"X\"\n[[apps]]\nname = \"orders\"\nlayer = \"service\"\n[[apps]]\nname = \"orders\"\nlayer = \"admin\"\n",
			wantCode:   "invalid_preset",
			wantDetail: "duplicate_app",
			wantPath:   "apps[1].name",
		},
		{
			name:       "dangling app dependency",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"X\"\n[[apps]]\nname = \"orders\"\nlayer = \"service\"\ndepends_on = [\"missing\"]\n",
			wantCode:   "invalid_preset",
			wantDetail: "dangling_reference",
			wantPath:   "apps[0].depends_on[0]",
			wantText:   []string{"missing"},
		},
		{
			name:       "app component layer mismatch",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"X\"\n[[apps]]\nname = \"gateway\"\nlayer = \"interface\"\ncomponents = [\"postgres\"]\n",
			wantCode:   "invalid_preset",
			wantDetail: "component_layer_mismatch",
			wantPath:   "apps[0].components[0]",
		},
		{
			name:       "doc template parent escape",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"X\"\ndoc_template = \"../outside.tmpl\"\n",
			wantCode:   "invalid_preset",
			wantDetail: "invalid_doc_template",
			wantPath:   "doc_template",
			wantText:   []string{"outside.tmpl"},
		},
		{
			name:     "doc template missing",
			manifest: "schema = 1\nname = \"x\"\ndescription = \"X\"\ndoc_template = \"docs/missing.tmpl\"\n",
			wantCode: "invalid_preset", wantDetail: "invalid_doc_template", wantPath: "doc_template",
		},
		{
			name:     "doc template directory",
			manifest: "schema = 1\nname = \"x\"\ndescription = \"X\"\ndoc_template = \"docs/arch.tmpl\"\n",
			setup: func(t *testing.T, _, caseDir string) {
				if err := os.MkdirAll(filepath.Join(caseDir, "docs", "arch.tmpl"), 0o755); err != nil {
					t.Fatal(err)
				}
			},
			wantCode: "invalid_preset", wantDetail: "invalid_doc_template", wantPath: "doc_template",
		},
		{
			name:     "doc template symlink escape",
			manifest: "schema = 1\nname = \"x\"\ndescription = \"X\"\ndoc_template = \"docs/arch.tmpl\"\n",
			setup: func(t *testing.T, cwd, caseDir string) {
				writeMainFixture(t, cwd, "outside.tmpl", "# outside\n")
				if err := os.MkdirAll(filepath.Join(caseDir, "docs"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(cwd, "outside.tmpl"), filepath.Join(caseDir, "docs", "arch.tmpl")); err != nil {
					t.Fatal(err)
				}
			},
			wantCode: "invalid_preset", wantDetail: "invalid_doc_template", wantPath: "doc_template",
			wantText: []string{"escapes"},
		},
		{
			name:       "extends local escape",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"X\"\nextends = \"../outside\"\n",
			wantCode:   "invalid_preset",
			wantDetail: "path_escape",
			wantPath:   "extends",
			wantText:   []string{"outside"},
		},
		{
			name:       "extends absolute",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"X\"\nextends = \"/tmp/base\"\n",
			wantCode:   "invalid_preset",
			wantDetail: "path_escape",
			wantPath:   "extends",
		},
		{
			name:       "extends unknown builtin",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"X\"\nextends = \"nope\"\n",
			wantCode:   "preset_not_found",
			wantDetail: "not_found",
			wantPath:   "extends",
			wantText:   []string{"nope"},
		},
		{
			name:       "extends missing local",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"X\"\nextends = \"./base\"\n",
			wantCode:   "preset_not_found",
			wantDetail: "extends_not_found",
			wantPath:   "extends",
			wantText:   []string{"base"},
		},
		{
			name:       "extends cycle",
			manifest:   "schema = 1\nname = \"x\"\ndescription = \"X\"\nextends = \".\"\n",
			wantCode:   "invalid_preset",
			wantDetail: "extends_cycle",
			wantPath:   "extends",
		},
		{
			name:     "parent validation failure",
			manifest: "schema = 1\nname = \"child\"\ndescription = \"Child\"\nextends = \"./base\"\n",
			setup: func(t *testing.T, _, caseDir string) {
				writePreset(t, filepath.Join(caseDir, "base"), "schema = 1\nname = \"base\"\ndescription = \"Base\"\nbogus = 1\n")
			},
			wantCode: "invalid_preset", wantDetail: "unknown_field", wantPath: "bogus",
			wantText: []string{"bogus", "base/preset.toml"},
		},
		{
			name:     "policy merge type mismatch",
			manifest: "schema = 1\nname = \"child\"\ndescription = \"Child\"\nextends = \"./base\"\n[policies]\n\"api.page.default_size\" = \"twenty\"\n",
			setup: func(t *testing.T, _, caseDir string) {
				writePreset(t, filepath.Join(caseDir, "base"), "schema = 1\nname = \"base\"\ndescription = \"Base\"\n[policies]\n\"api.page.default_size\" = 20\n")
			},
			wantCode: "invalid_preset", wantDetail: "policy_type_mismatch", wantPath: "policies.api.page.default_size",
		},
		{
			name:      "preset-ref on builtin",
			ref:       "default",
			extraArgs: []string{"--preset-ref", "main"},
			wantCode:  "invalid_preset", wantDetail: "ref_not_allowed", wantPath: "preset-ref",
			wantText: []string{"--preset-ref", "git URL"},
		},
		{
			name:      "preset-ref on local path",
			manifest:  "schema = 1\nname = \"x\"\ndescription = \"X\"\n",
			extraArgs: []string{"--preset-ref", "main"},
			wantCode:  "invalid_preset", wantDetail: "ref_not_allowed", wantPath: "preset-ref",
		},
		{
			name:     "missing builtin",
			ref:      "does-not-exist",
			wantCode: "preset_not_found", wantDetail: "not_found",
			wantText: []string{"does-not-exist"},
		},
		{
			name:     "missing local path",
			ref:      "./missing",
			wantCode: "preset_not_found", wantDetail: "not_found",
			wantText: []string{"missing"},
		},
		{
			name: "local path without preset.toml",
			setup: func(t *testing.T, _, caseDir string) {
				if err := os.MkdirAll(caseDir, 0o755); err != nil {
					t.Fatal(err)
				}
			},
			wantCode: "preset_not_found", wantDetail: "not_found",
			wantText: []string{"preset.toml"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cwd := t.TempDir()
			t.Chdir(cwd)
			caseDir := filepath.Join(cwd, "case")
			if tc.manifest != "" {
				writePreset(t, caseDir, tc.manifest)
			}
			if tc.setup != nil {
				tc.setup(t, cwd, caseDir)
			}
			ref := tc.ref
			if ref == "" {
				ref = "./case"
			}
			args := []string{"preset", "show", ref, "--json"}
			args = append(args, tc.extraArgs...)
			stdout, stderr, code := runPreset(t, args...)
			if code == 0 {
				t.Fatalf("preset show %s succeeded, want failure\nstdout:\n%s", ref, stdout)
			}
			var envelope presetErrorEnvelope
			if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
				t.Fatalf("--json failure stdout is not a JSON object: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
			}
			if envelope.OK {
				t.Errorf("error envelope ok = true, want false")
			}
			if envelope.Error.Code != tc.wantCode {
				t.Errorf("error.code = %q, want %q\nstdout:\n%s\nstderr:\n%s", envelope.Error.Code, tc.wantCode, stdout, stderr)
			}
			if envelope.Error.Message == "" || envelope.Error.Details == nil {
				t.Errorf("error envelope missing message/details: %+v", envelope.Error)
			}
			if !hasDetailCode(envelope, tc.wantDetail) {
				t.Errorf("details = %+v, want detail code %q", envelope.Error.Details, tc.wantDetail)
			}
			if tc.wantPath != "" && !hasDetailPath(envelope, tc.wantPath) {
				t.Errorf("details = %+v, want detail path %q", envelope.Error.Details, tc.wantPath)
			}
			combined := stdout + "\n" + stderr
			for _, want := range tc.wantText {
				if !strings.Contains(combined, want) {
					t.Errorf("diagnostics missing %q\nstdout:\n%s\nstderr:\n%s", want, stdout, stderr)
				}
			}
			if !strings.Contains(stderr, "Error:") {
				t.Errorf("stderr missing root Error line:\n%s", stderr)
			}
		})
	}
}

func TestPresetShowGitURL(t *testing.T) {
	repo := t.TempDir()
	initGitRepo(t, repo)
	writePreset(t, repo, `schema = 1
name = "gitpreset"
description = "Git preset"
[profiles.service]
port = 9001
components = ["postgres"]
`)
	baseCommit := commitAll(t, repo, "base")
	gitTestCmd(t, repo, "tag", "v1")
	gitTestCmd(t, repo, "checkout", "-q", "-b", "feature")
	writePreset(t, repo, `schema = 1
name = "gitpreset"
description = "Git preset feature"
[profiles.service]
port = 9002
components = ["postgres"]
`)
	featureCommit := commitAll(t, repo, "feature")
	url := "file://" + filepath.ToSlash(repo)

	t.Run("default head", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		tmp := t.TempDir()
		t.Setenv("TMPDIR", tmp)
		show := decodeShow(t, mustRunPreset(t, "preset", "show", url, "--json"))
		if show.Name != "gitpreset" {
			t.Errorf("name = %q", show.Name)
		}
		if show.Source.Kind != "git" || show.Source.Value != url || show.Source.Commit != featureCommit {
			t.Errorf("source = %+v, want git %s @ %s", show.Source, url, featureCommit)
		}
		if show.Profiles.Service.Port != 9002 {
			t.Errorf("port = %d, want 9002 from feature branch HEAD", show.Profiles.Service.Port)
		}
		if entries, err := os.ReadDir(tmp); err != nil || len(entries) != 0 {
			t.Errorf("temporary clones left behind in %s: %v, %v", tmp, entries, err)
		}
		assertEntriesUnchanged(t, cwd, nil)
	})

	t.Run("preset ref branch", func(t *testing.T) {
		t.Chdir(t.TempDir())
		show := decodeShow(t, mustRunPreset(t, "preset", "show", url, "--preset-ref", "feature", "--json"))
		if show.Source.Kind != "git" || show.Source.Ref != "feature" || show.Source.Commit != featureCommit {
			t.Errorf("source = %+v, want git ref feature @ %s", show.Source, featureCommit)
		}
	})

	t.Run("preset ref tag", func(t *testing.T) {
		t.Chdir(t.TempDir())
		show := decodeShow(t, mustRunPreset(t, "preset", "show", url, "--preset-ref", "v1", "--json"))
		if show.Source.Ref != "v1" || show.Source.Commit != baseCommit {
			t.Errorf("source = %+v, want ref v1 @ %s", show.Source, baseCommit)
		}
		if show.Profiles.Service.Port != 9001 {
			t.Errorf("port = %d, want 9001 from tag", show.Profiles.Service.Port)
		}
	})

	t.Run("missing ref cleans temporary clone", func(t *testing.T) {
		t.Chdir(t.TempDir())
		tmp := t.TempDir()
		t.Setenv("TMPDIR", tmp)
		stdout, stderr, code := runPreset(t, "preset", "show", url, "--preset-ref", "does-not-exist", "--json")
		if code == 0 {
			t.Fatal("missing ref succeeded, want failure")
		}
		if !strings.Contains(stdout+stderr, "does-not-exist") {
			t.Errorf("error missing ref name:\nstdout:%s\nstderr:%s", stdout, stderr)
		}
		if entries, err := os.ReadDir(tmp); err != nil || len(entries) != 0 {
			t.Errorf("temporary clones left behind in %s: %v, %v", tmp, entries, err)
		}
	})
}

func TestPresetShowExtendsGitURL(t *testing.T) {
	repo := t.TempDir()
	initGitRepo(t, repo)
	writePreset(t, repo, `schema = 1
name = "gitbase"
description = "Git base"
[profiles.service]
port = 9100
components = ["postgres"]
`)
	commitAll(t, repo, "base")
	url := "file://" + filepath.ToSlash(repo)

	cwd := t.TempDir()
	t.Chdir(cwd)
	child := filepath.Join(cwd, "child")
	writePreset(t, child, fmt.Sprintf(`schema = 1
name = "child"
description = "Child"
extends = %q
`, url))
	show := decodeShow(t, mustRunPreset(t, "preset", "show", "./child", "--json"))
	if show.Profiles.Service.Port != 9100 || !reflect.DeepEqual(show.Profiles.Service.Components, []string{"postgres"}) {
		t.Errorf("profiles.service = %+v, want inherited git base", show.Profiles.Service)
	}
	if !reflect.DeepEqual(show.ExtendsChain, []string{"gitbase"}) {
		t.Errorf("extends_chain = %v, want [gitbase]", show.ExtendsChain)
	}
}

type fakePresetCatalog struct {
	manifests map[string]component.Manifest
}

func (f *fakePresetCatalog) Components() []string {
	names := make([]string, 0, len(f.manifests))
	for name := range f.manifests {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (f *fakePresetCatalog) Known(name string) (bool, error) {
	_, ok := f.manifests[name]
	return ok, nil
}

func (f *fakePresetCatalog) Open(string) (fs.FS, error) {
	return nil, fmt.Errorf("fake catalog Open is not supported")
}

func (f *fakePresetCatalog) Manifest(name string) (component.Manifest, error) {
	m, ok := f.manifests[name]
	if !ok {
		return component.Manifest{}, fmt.Errorf("unknown component %q", name)
	}
	return m, nil
}

func TestPresetShowUsesInjectedCatalog(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	writePreset(t, filepath.Join(cwd, "widget"), `schema = 1
name = "widget"
description = "Widget preset"
extra_packs = ["api-policies"]
[profiles.service]
components = ["widget"]
`)
	catalog := &fakePresetCatalog{manifests: map[string]component.Manifest{
		"widget": {
			Schema:      1,
			Name:        "widget",
			Category:    "data",
			Layers:      []string{"service"},
			Description: "Widget component",
			RulePacks:   []string{"messaging"},
		},
	}}
	var stdout, stderr bytes.Buffer
	code := executeWith([]string{"preset", "show", "./widget", "--json"}, &stdout, &stderr, Deps{Catalog: catalog})
	if code != 0 {
		t.Fatalf("preset show with fake catalog exit = %d; stderr:\n%s", code, stderr.String())
	}
	show := decodeShow(t, stdout.String())
	if !reflect.DeepEqual(show.Packs, []string{"messaging", "api-policies"}) {
		t.Errorf("packs = %v, want [messaging api-policies] derived from fake manifest", show.Packs)
	}

	writePreset(t, filepath.Join(cwd, "missing"), `schema = 1
name = "missing"
description = "Missing component"
[profiles.service]
components = ["absent"]
`)
	stdout.Reset()
	stderr.Reset()
	code = executeWith([]string{"preset", "show", "./missing", "--json"}, &stdout, &stderr, Deps{Catalog: catalog})
	if code == 0 {
		t.Fatal("unknown component in fake catalog succeeded, want failure")
	}
	var envelope presetErrorEnvelope
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("invalid JSON error: %v\n%s", err, stdout.String())
	}
	if !hasDetailCode(envelope, "unknown_component") {
		t.Errorf("details = %+v, want unknown_component", envelope.Error.Details)
	}
}

func TestPresetShowExtendsBuiltinAndDocTemplateOverride(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	presetDir := filepath.Join(cwd, "child")
	writePreset(t, presetDir, `schema = 1
name = "child"
description = "Child of minimal"
extends = "minimal"
doc_template = "arch.tmpl"

[profiles.service]
components = ["logging"]
`)
	writeMainFixture(t, presetDir, "arch.tmpl", "# custom template\n")
	show := decodeShow(t, mustRunPreset(t, "preset", "show", "./child", "--json"))
	if show.Extends == nil || *show.Extends != "minimal" {
		t.Errorf("extends = %v, want minimal", show.Extends)
	}
	if !reflect.DeepEqual(show.ExtendsChain, []string{"minimal"}) {
		t.Errorf("extends_chain = %v, want [minimal]", show.ExtendsChain)
	}
	if show.DocTemplate == nil || *show.DocTemplate != "arch.tmpl" {
		t.Errorf("doc_template = %v, want arch.tmpl", show.DocTemplate)
	}
	if show.Profiles.Service.Port != 9000 || !reflect.DeepEqual(show.Profiles.Service.Components, []string{"logging"}) {
		t.Errorf("profiles.service = %+v, want default port and logging", show.Profiles.Service)
	}
	if show.Packs == nil || len(show.Packs) != 0 {
		t.Errorf("packs = %#v, want [] (logging maps to no pack, no interface layer in use)", show.Packs)
	}
}

func TestPresetShowExtendsBareNestedParent(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	child := filepath.Join(cwd, "child")
	writePreset(t, filepath.Join(child, "base"), "schema = 1\nname = \"base\"\ndescription = \"Base\"\n[profiles.service]\nport = 9111\n")
	writePreset(t, child, "schema = 1\nname = \"child\"\ndescription = \"Child\"\nextends = \"base\"\n")
	show := decodeShow(t, mustRunPreset(t, "preset", "show", "./child", "--json"))
	if show.Profiles.Service.Port != 9111 {
		t.Errorf("service port = %d, want 9111 inherited from bare nested base", show.Profiles.Service.Port)
	}
	if !reflect.DeepEqual(show.ExtendsChain, []string{"base"}) {
		t.Errorf("extends_chain = %v, want [base]", show.ExtendsChain)
	}
}

func TestPresetExtendsDescriptionInheritance(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	writePreset(t, filepath.Join(cwd, "child", "base"), `schema = 1
name = "base"
description = "Base description"
`)
	writePreset(t, filepath.Join(cwd, "child"), `schema = 1
name = "child"
extends = "./base"
`)
	show := decodeShow(t, mustRunPreset(t, "preset", "show", "./child", "--json"))
	if show.Description != "Base description" {
		t.Errorf("inherited description = %q, want Base description", show.Description)
	}

	writePreset(t, filepath.Join(cwd, "override", "base"), `schema = 1
name = "base"
description = "Base description"
`)
	writePreset(t, filepath.Join(cwd, "override"), `schema = 1
name = "override"
description = "Child description"
extends = "./base"
`)
	override := decodeShow(t, mustRunPreset(t, "preset", "show", "./override", "--json"))
	if override.Description != "Child description" {
		t.Errorf("overridden description = %q, want Child description", override.Description)
	}

	writePreset(t, filepath.Join(cwd, "root"), `schema = 1
name = "root"
`)
	stdout, _, code := runPreset(t, "preset", "show", "./root", "--json")
	if code == 0 {
		t.Fatalf("root preset without description exited 0:\n%s", stdout)
	}
	var envelope presetErrorEnvelope
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("invalid JSON error: %v\n%s", err, stdout)
	}
	if !hasDetailCode(envelope, "invalid_description") || !hasDetailPath(envelope, "description") {
		t.Errorf("details = %+v, want invalid_description at description", envelope.Error.Details)
	}

	writePreset(t, filepath.Join(cwd, "empty-child", "base"), `schema = 1
name = "base"
description = "Base description"
`)
	writePreset(t, filepath.Join(cwd, "empty-child"), `schema = 1
name = "empty-child"
description = ""
extends = "./base"
`)
	stdout, _, code = runPreset(t, "preset", "show", "./empty-child", "--json")
	if code == 0 {
		t.Fatalf("child preset with explicit empty description exited 0:\n%s", stdout)
	}
	envelope = presetErrorEnvelope{}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("invalid JSON error: %v\n%s", err, stdout)
	}
	if !hasDetailCode(envelope, "invalid_description") {
		t.Errorf("details = %+v, want invalid_description", envelope.Error.Details)
	}
}
