package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/skill"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type skillsRootJSON struct {
	Agent    string `json:"agent"`
	Root     string `json:"root"`
	Manifest string `json:"manifest"`
}

type skillsFileJSON struct {
	Agent  string `json:"agent"`
	Path   string `json:"path"`
	Action string `json:"action"`
}

type skillsResultJSON struct {
	OK       bool             `json:"ok"`
	Scope    string           `json:"scope"`
	Agent    string           `json:"agent"`
	Roots    []skillsRootJSON `json:"roots"`
	Files    []skillsFileJSON `json:"files"`
	Manifest []string         `json:"manifest"`
	Error    *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Details []struct {
			Path    string `json:"path"`
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"details"`
	} `json:"error"`
}

func runSkillsAt(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	return runMainAt(t, &fakeToolRunner{}, nil, append([]string{"skills"}, args...)...)
}

func decodeSkills(t *testing.T, stdout string) skillsResultJSON {
	t.Helper()
	var out skillsResultJSON
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("skills JSON is invalid: %v\n%s", err, stdout)
	}
	return out
}

func TestSkillsInstallCommandAndHelp(t *testing.T) {
	root := newRootCmd(NewDeps())
	skillsCmd := findSubcommand(root, "skills")
	if skillsCmd == nil {
		t.Fatal("root command does not register skills")
	}
	if findSubcommand(skillsCmd, "install") == nil {
		t.Fatal("skills does not register install")
	}
	stdout, stderr, code := runSkillsAt(t, "install", "--help")
	if code != 0 {
		t.Fatalf("skills install --help exit = %d; stderr:\n%s", code, stderr)
	}
	for _, flag := range []string{"--scope", "--agent", "--dir", "--force", "--dry-run", "--json"} {
		if !strings.Contains(stdout, flag) {
			t.Errorf("skills install help lacks %s:\n%s", flag, stdout)
		}
	}
	if !strings.Contains(stdout, "global") || !strings.Contains(stdout, "workspace") {
		t.Errorf("skills install help lacks scope values:\n%s", stdout)
	}
}

func TestSkillsInstallGlobalClaudeCreatesAssetsAndManifest(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	stdout, stderr, code := runSkillsAt(t, "install", "--scope", "global", "--agent", "claude", "--json")
	if code != 0 {
		t.Fatalf("skills install exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr, stdout)
	}
	out := decodeSkills(t, stdout)
	if !out.OK || out.Scope != "global" || out.Agent != "claude" {
		t.Fatalf("result header = %+v", out)
	}
	if len(out.Roots) != 1 || out.Roots[0].Agent != "claude" {
		t.Fatalf("roots = %+v, want one claude root", out.Roots)
	}
	wantRoot := filepath.Join(home, ".claude")
	if out.Roots[0].Root != wantRoot {
		t.Errorf("root = %q, want %q", out.Roots[0].Root, wantRoot)
	}
	wantManifest := filepath.Join(wantRoot, ".kratos-kit-manifest.json")
	if len(out.Manifest) != 1 || out.Manifest[0] != wantManifest {
		t.Errorf("manifest = %v, want [%s]", out.Manifest, wantManifest)
	}
	wantPaths := []string{
		".claude/commands/init-project.md",
		".claude/skills/init-project/SKILL.md",
		".claude/skills/init-project/references/adr-triggers.md",
		".claude/skills/init-project/references/blueprint.md",
		".claude/skills/init-project/references/commands.md",
		".claude/skills/init-project/references/interview.md",
	}
	if len(out.Files) != len(wantPaths) {
		t.Fatalf("files = %+v, want %d entries", out.Files, len(wantPaths))
	}
	for i, file := range out.Files {
		if file.Agent != "claude" || file.Path != wantPaths[i] || file.Action != "create" {
			t.Errorf("files[%d] = %+v, want claude create %s", i, file, wantPaths[i])
		}
		target := filepath.Join(home, filepath.FromSlash(file.Path))
		if info, err := os.Stat(target); err != nil || info.IsDir() {
			t.Errorf("missing installed file %s: %v", file.Path, err)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".agents")); !os.IsNotExist(err) {
		t.Errorf(".agents directory created for --agent claude: %v", err)
	}
	data, err := os.ReadFile(wantManifest)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var manifest struct {
		Schema int               `json:"schema"`
		Files  map[string]string `json:"files"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("manifest is not JSON: %v\n%s", err, data)
	}
	if manifest.Schema != 1 {
		t.Errorf("manifest schema = %d, want 1", manifest.Schema)
	}
	if len(manifest.Files) != 6 {
		t.Errorf("manifest files = %v, want 6 entries", manifest.Files)
	}
	for _, rel := range []string{
		"skills/init-project/SKILL.md",
		"skills/init-project/references/interview.md",
		"skills/init-project/references/adr-triggers.md",
		"skills/init-project/references/blueprint.md",
		"skills/init-project/references/commands.md",
		"commands/init-project.md",
	} {
		hash, ok := manifest.Files[rel]
		if !ok {
			t.Errorf("manifest lacks %s", rel)
			continue
		}
		if !strings.HasPrefix(hash, "sha256:") || len(hash) != len("sha256:")+64 {
			t.Errorf("manifest hash for %s = %q, want sha256:<hex>", rel, hash)
		}
	}
}

func TestSkillsInstallWorkspaceAgentsAndAll(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	ws := t.TempDir()
	writeMainFixture(t, ws, "go.mod", "module example.com/ws\n\ngo 1.27.4\n")
	nested := filepath.Join(ws, "internal", "deep")
	writeMainFixture(t, nested, "keep.txt", "keep\n")
	t.Chdir(nested)

	stdout, stderr, code := runSkillsAt(t, "install", "--scope", "workspace", "--agent", "agents", "--json")
	if code != 0 {
		t.Fatalf("workspace agents install exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr, stdout)
	}
	out := decodeSkills(t, stdout)
	if !out.OK || out.Scope != "workspace" || out.Agent != "agents" {
		t.Fatalf("result header = %+v", out)
	}
	if len(out.Roots) != 1 || out.Roots[0].Agent != "agents" || out.Roots[0].Root != filepath.Join(ws, ".agents") {
		t.Fatalf("roots = %+v, want one agents root %s", out.Roots, filepath.Join(ws, ".agents"))
	}
	wantAgentsPaths := []string{
		".agents/skills/init-project/SKILL.md",
		".agents/skills/init-project/references/adr-triggers.md",
		".agents/skills/init-project/references/blueprint.md",
		".agents/skills/init-project/references/commands.md",
		".agents/skills/init-project/references/interview.md",
	}
	if len(out.Files) != len(wantAgentsPaths) {
		t.Fatalf("agents files = %+v, want %d", out.Files, len(wantAgentsPaths))
	}
	for i, file := range out.Files {
		if file.Agent != "agents" || file.Path != wantAgentsPaths[i] || file.Action != "create" {
			t.Errorf("files[%d] = %+v, want agents create %s", i, file, wantAgentsPaths[i])
		}
	}
	if _, err := os.Stat(filepath.Join(ws, ".claude")); !os.IsNotExist(err) {
		t.Errorf(".claude created for --agent agents: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".agents")); !os.IsNotExist(err) {
		t.Errorf("workspace install wrote into home: %v", err)
	}

	stdout, stderr, code = runSkillsAt(t, "install", "--scope", "workspace", "--agent", "all", "--json")
	if code != 0 {
		t.Fatalf("workspace all install exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr, stdout)
	}
	out = decodeSkills(t, stdout)
	if len(out.Roots) != 2 || out.Roots[0].Agent != "claude" || out.Roots[0].Root != filepath.Join(ws, ".claude") ||
		out.Roots[1].Agent != "agents" || out.Roots[1].Root != filepath.Join(ws, ".agents") {
		t.Fatalf("all roots = %+v", out.Roots)
	}
	actions := map[string]string{}
	for _, file := range out.Files {
		actions[file.Path] = file.Action
	}
	for _, p := range []string{
		".claude/commands/init-project.md",
		".claude/skills/init-project/SKILL.md",
		".claude/skills/init-project/references/interview.md",
	} {
		if actions[p] != "create" {
			t.Errorf("all install %s action = %q, want create", p, actions[p])
		}
	}
	for _, p := range wantAgentsPaths {
		if actions[p] != "unchanged" {
			t.Errorf("all reinstall %s action = %q, want unchanged", p, actions[p])
		}
	}
	if _, err := os.Stat(filepath.Join(ws, ".claude", "commands", "init-project.md")); err != nil {
		t.Errorf("claude slash command missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(ws, ".agents", "commands")); !os.IsNotExist(err) {
		t.Errorf("agents target received commands directory: %v", err)
	}
}

func TestSkillsInstallWorkspaceFindsKratosKitRootAndExplicitDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	ws := t.TempDir()
	writeMainFixture(t, ws, "kratos-kit.toml", "schema = 1\n\n[project]\nname = \"demo\"\n")
	nested := filepath.Join(ws, "sub")
	writeMainFixture(t, nested, "file.txt", "x\n")
	t.Chdir(nested)

	stdout, stderr, code := runSkillsAt(t, "install", "--scope", "workspace", "--agent", "agents", "--json")
	if code != 0 {
		t.Fatalf("kratos-kit root detection exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr, stdout)
	}
	out := decodeSkills(t, stdout)
	if len(out.Roots) != 1 || out.Roots[0].Root != filepath.Join(ws, ".agents") {
		t.Fatalf("detected root = %+v, want %s", out.Roots, filepath.Join(ws, ".agents"))
	}

	explicit := t.TempDir()
	t.Chdir(t.TempDir())
	stdout, stderr, code = runSkillsAt(t, "install", "--scope", "workspace", "--dir", explicit, "--agent", "claude", "--json")
	if code != 0 {
		t.Fatalf("explicit --dir install exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr, stdout)
	}
	out = decodeSkills(t, stdout)
	if len(out.Roots) != 1 || out.Roots[0].Root != filepath.Join(explicit, ".claude") {
		t.Fatalf("explicit --dir root = %+v, want %s", out.Roots, filepath.Join(explicit, ".claude"))
	}
	if _, err := os.Stat(filepath.Join(explicit, ".claude", "skills", "init-project", "SKILL.md")); err != nil {
		t.Errorf("explicit --dir target missing: %v", err)
	}
}

func TestSkillsInstallErrorsAreUnifiedJSON(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	filePath := filepath.Join(home, "not-a-dir")
	writeMainFixture(t, home, "not-a-dir", "file\n")
	emptyWorkspace := t.TempDir()

	cases := []struct {
		name string
		args []string
		code string
	}{
		{name: "invalid scope", args: []string{"install", "--scope", "nope", "--json"}, code: "invalid_scope"},
		{name: "invalid agent", args: []string{"install", "--scope", "global", "--agent", "nope", "--json"}, code: "invalid_agent"},
		{name: "dir with global", args: []string{"install", "--scope", "global", "--dir", home, "--json"}, code: "invalid_input"},
		{name: "missing workspace dir", args: []string{"install", "--scope", "workspace", "--dir", filepath.Join(home, "missing"), "--json"}, code: "invalid_input"},
		{name: "workspace dir is file", args: []string{"install", "--scope", "workspace", "--dir", filePath, "--json"}, code: "invalid_input"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, code := runSkillsAt(t, tc.args...)
			if code == 0 {
				t.Fatalf("exit = 0, want non-zero; stdout:\n%s", stdout)
			}
			out := decodeSkills(t, stdout)
			if out.OK || out.Error == nil {
				t.Fatalf("failure JSON = %+v, want ok:false error", out)
			}
			if out.Error.Code != tc.code {
				t.Errorf("error.code = %q, want %q (message: %s)", out.Error.Code, tc.code, out.Error.Message)
			}
			if out.Error.Message == "" {
				t.Error("error.message is empty")
			}
			if !strings.Contains(stderr, "Error:") {
				t.Errorf("stderr lacks human error line:\n%s", stderr)
			}
		})
	}

	t.Run("workspace without project root", func(t *testing.T) {
		t.Chdir(emptyWorkspace)
		stdout, stderr, code := runSkillsAt(t, "install", "--scope", "workspace", "--json")
		if code == 0 {
			t.Fatalf("workspace without root exit = 0; stdout:\n%s", stdout)
		}
		out := decodeSkills(t, stdout)
		if out.OK || out.Error == nil || out.Error.Code != "project_root_not_found" {
			t.Fatalf("failure = %+v, want project_root_not_found", out)
		}
		if !strings.Contains(out.Error.Message, "--scope global") || !strings.Contains(out.Error.Message, "--dir") {
			t.Errorf("message lacks recovery guidance: %s", out.Error.Message)
		}
		if !strings.Contains(stderr, "Error:") {
			t.Errorf("stderr lacks human error line:\n%s", stderr)
		}
		if _, err := os.Stat(filepath.Join(emptyWorkspace, ".agents")); !os.IsNotExist(err) {
			t.Errorf("failed workspace install created files: %v", err)
		}
	})
}

func TestSkillsInstallHumanOutputAndDryRun(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	ws := t.TempDir()
	writeMainFixture(t, ws, "go.mod", "module example.com/ws\n\ngo 1.27.4\n")
	t.Chdir(ws)

	stdout, stderr, code := runSkillsAt(t, "install", "--dry-run")
	if code != 0 {
		t.Fatalf("dry-run human exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "Dry run: no files written.") {
		t.Errorf("dry-run output lacks header:\n%s", stdout)
	}
	for _, needle := range []string{"create", ".claude/skills/init-project/SKILL.md", ".agents/skills/init-project/SKILL.md"} {
		if !strings.Contains(stdout, needle) {
			t.Errorf("dry-run output lacks %q:\n%s", needle, stdout)
		}
	}
	entries, err := os.ReadDir(ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "go.mod" {
		t.Errorf("dry-run created entries in workspace: %v", entries)
	}
	entries, err = os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("dry-run created entries in HOME: %v", entries)
	}

	stdout, stderr, code = runSkillsAt(t, "install", "--agent", "claude")
	if code != 0 {
		t.Fatalf("human install exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr, stdout)
	}
	for _, needle := range []string{"Installed skill assets.", "create", ".claude/commands/init-project.md", "6 create", "Manifest:"} {
		if !strings.Contains(stdout, needle) {
			t.Errorf("human output lacks %q:\n%s", needle, stdout)
		}
	}
	if _, err := os.Stat(filepath.Join(ws, ".claude", "skills", "init-project", "SKILL.md")); err != nil {
		t.Errorf("default install did not write workspace asset: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude")); !os.IsNotExist(err) {
		t.Errorf("default install wrote into HOME: %v", err)
	}
	stdout, _, code = runSkillsAt(t, "install", "--agent", "claude")
	if code != 0 {
		t.Fatalf("second human install exit = %d", code)
	}
	if !strings.Contains(stdout, "6 unchanged") {
		t.Errorf("second human output lacks unchanged summary:\n%s", stdout)
	}
}

func TestSkillsInstallIsIdempotentUpdatesOwnedAndRemovesStale(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	_, stderr, code := runSkillsAt(t, "install", "--scope", "global", "--agent", "claude", "--json")
	if code != 0 {
		t.Fatalf("initial install exit = %d; stderr:\n%s", code, stderr)
	}
	manifestPath := filepath.Join(home, ".claude", ".kratos-kit-manifest.json")
	manifestBefore, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}

	stdout, _, code := runSkillsAt(t, "install", "--scope", "global", "--agent", "claude", "--json")
	if code != 0 {
		t.Fatalf("second install exit = %d", code)
	}
	out := decodeSkills(t, stdout)
	if len(out.Files) != 6 {
		t.Fatalf("second install files = %+v", out.Files)
	}
	for _, file := range out.Files {
		if file.Action != "unchanged" {
			t.Errorf("second install %s action = %q, want unchanged", file.Path, file.Action)
		}
	}
	manifestAfter, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(manifestBefore, manifestAfter) {
		t.Errorf("unchanged reinstall rewrote manifest")
	}

	// An owned file edited by the user is kit-owned and restored with update.
	skillPath := filepath.Join(home, ".claude", "skills", "init-project", "SKILL.md")
	if err := os.WriteFile(skillPath, []byte("user edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	customPath := filepath.Join(home, ".claude", "skills", "init-project", "references", "custom.md")
	if err := os.WriteFile(customPath, []byte("my notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, _, code = runSkillsAt(t, "install", "--scope", "global", "--agent", "claude", "--json")
	if code != 0 {
		t.Fatalf("update install exit = %d", code)
	}
	out = decodeSkills(t, stdout)
	skillAction := ""
	for _, file := range out.Files {
		if file.Path == ".claude/skills/init-project/SKILL.md" {
			skillAction = file.Action
		}
	}
	if skillAction != "update" {
		t.Errorf("edited owned SKILL.md action = %q, want update", skillAction)
	}
	wantSkill, err := skill.ReadAsset("skills/init-project/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	gotSkill, err := os.ReadFile(skillPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotSkill, wantSkill) {
		t.Errorf("owned SKILL.md was not restored to the shipped asset")
	}
	if got, err := os.ReadFile(customPath); err != nil || string(got) != "my notes\n" {
		t.Errorf("same-dir user file changed: %q, %v", got, err)
	}

	// A manifest-recorded stale file is removed on reinstall.
	var manifest struct {
		Schema int               `json:"schema"`
		Files  map[string]string `json:"files"`
	}
	if err := json.Unmarshal(manifestBefore, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.Files["skills/init-project/references/old.md"] = "sha256:" + strings.Repeat("0", 64)
	updatedManifest, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, append(updatedManifest, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	stalePath := filepath.Join(home, ".claude", "skills", "init-project", "references", "old.md")
	if err := os.WriteFile(stalePath, []byte("old asset\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, _, code = runSkillsAt(t, "install", "--scope", "global", "--agent", "claude", "--json")
	if code != 0 {
		t.Fatalf("stale-removal install exit = %d", code)
	}
	out = decodeSkills(t, stdout)
	staleAction := ""
	for _, file := range out.Files {
		if file.Path == ".claude/skills/init-project/references/old.md" {
			staleAction = file.Action
		}
	}
	if staleAction != "remove" {
		t.Errorf("stale file action = %q, want remove", staleAction)
	}
	if _, err := os.Stat(stalePath); !os.IsNotExist(err) {
		t.Errorf("stale manifest file still exists: %v", err)
	}
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "old.md") {
		t.Errorf("manifest still records stale path:\n%s", data)
	}
	if got, err := os.ReadFile(customPath); err != nil || string(got) != "my notes\n" {
		t.Errorf("same-dir user file changed after stale reinstall: %q, %v", got, err)
	}
}

func TestSkillsInstallConflictForceAndDryRunPlan(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	conflictPath := filepath.Join(home, ".claude", "skills", "init-project", "references", "commands.md")
	writeMainFixture(t, home, ".claude/skills/init-project/references/commands.md", "consumer notes\n")

	stdout, stderr, code := runSkillsAt(t, "install", "--scope", "global", "--agent", "claude", "--json")
	if code == 0 {
		t.Fatalf("conflicting install exit = 0; stdout:\n%s", stdout)
	}
	out := decodeSkills(t, stdout)
	if out.OK || out.Error == nil || out.Error.Code != "install_conflict" {
		t.Fatalf("failure = %+v, want install_conflict", out)
	}
	if len(out.Error.Details) == 0 || out.Error.Details[0].Path != ".claude/skills/init-project/references/commands.md" {
		t.Errorf("conflict details = %+v", out.Error.Details)
	}
	if !strings.Contains(out.Error.Message, "--force") {
		t.Errorf("conflict message lacks --force hint: %s", out.Error.Message)
	}
	if !strings.Contains(stderr, "Error:") {
		t.Errorf("stderr lacks human error line:\n%s", stderr)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "skills", "init-project", "SKILL.md")); !os.IsNotExist(err) {
		t.Errorf("failed conflict install wrote another file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", ".kratos-kit-manifest.json")); !os.IsNotExist(err) {
		t.Errorf("failed conflict install wrote manifest: %v", err)
	}

	// Empty unowned target files are claimed without --force.
	writeMainFixture(t, home, ".claude/commands/init-project.md", "")
	stdout, _, code = runSkillsAt(t, "install", "--scope", "global", "--agent", "claude", "--force", "--json")
	if code != 0 {
		t.Fatalf("force install exit = %d; stdout:\n%s", code, stdout)
	}
	out = decodeSkills(t, stdout)
	actions := map[string]string{}
	for _, file := range out.Files {
		actions[file.Path] = file.Action
	}
	if actions[".claude/skills/init-project/references/commands.md"] != "update" {
		t.Errorf("force-claimed file action = %q, want update", actions[".claude/skills/init-project/references/commands.md"])
	}
	wantCommand, err := skill.ReadAsset("skills/init-project/references/commands.md")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(conflictPath); err != nil || !bytes.Equal(got, wantCommand) {
		t.Errorf("force did not overwrite conflict with shipped asset: %v", err)
	}
	if actions[".claude/commands/init-project.md"] != "update" {
		t.Errorf("empty unowned command file action = %q, want update", actions[".claude/commands/init-project.md"])
	}

	// Dry-run shows planned updates without writing.
	skillPath := filepath.Join(home, ".claude", "skills", "init-project", "SKILL.md")
	if err := os.WriteFile(skillPath, []byte("edited again\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	beforeManifest, err := os.ReadFile(filepath.Join(home, ".claude", ".kratos-kit-manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	stdout, _, code = runSkillsAt(t, "install", "--scope", "global", "--agent", "claude", "--dry-run", "--json")
	if code != 0 {
		t.Fatalf("dry-run update exit = %d; stdout:\n%s", code, stdout)
	}
	out = decodeSkills(t, stdout)
	skillAction := ""
	for _, file := range out.Files {
		if file.Path == ".claude/skills/init-project/SKILL.md" {
			skillAction = file.Action
		}
	}
	if skillAction != "update" {
		t.Errorf("dry-run edited SKILL action = %q, want update", skillAction)
	}
	if got, err := os.ReadFile(skillPath); err != nil || string(got) != "edited again\n" {
		t.Errorf("dry-run modified target: %q, %v", got, err)
	}
	afterManifest, err := os.ReadFile(filepath.Join(home, ".claude", ".kratos-kit-manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(beforeManifest, afterManifest) {
		t.Errorf("dry-run rewrote manifest")
	}
}

func TestSkillsInstallEmptyUnownedFileClaimed(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeMainFixture(t, home, ".claude/skills/init-project/SKILL.md", "")
	stdout, stderr, code := runSkillsAt(t, "install", "--scope", "global", "--agent", "claude", "--json")
	if code != 0 {
		t.Fatalf("empty file install exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr, stdout)
	}
	out := decodeSkills(t, stdout)
	action := ""
	for _, file := range out.Files {
		if file.Path == ".claude/skills/init-project/SKILL.md" {
			action = file.Action
		}
	}
	if action != "update" {
		t.Errorf("empty file action = %q, want update (files %+v)", action, out.Files)
	}
}

func TestSkillsInstallRejectsInvalidManifest(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeMainFixture(t, home, ".claude/.kratos-kit-manifest.json", "{not json")
	stdout, stderr, code := runSkillsAt(t, "install", "--scope", "global", "--agent", "claude", "--json")
	if code == 0 {
		t.Fatalf("invalid manifest exit = 0; stdout:\n%s", stdout)
	}
	out := decodeSkills(t, stdout)
	if out.OK || out.Error == nil || out.Error.Code != "manifest_invalid" {
		t.Fatalf("failure = %+v, want manifest_invalid", out)
	}
	if !strings.Contains(stderr, "Error:") {
		t.Errorf("stderr lacks human error line:\n%s", stderr)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "skills")); !os.IsNotExist(err) {
		t.Errorf("invalid manifest still wrote files: %v", err)
	}

	unsafe := `{"schema":1,"files":{"../escape.md":"sha256:` + strings.Repeat("0", 64) + `"}}`
	if err := os.WriteFile(filepath.Join(home, ".claude", ".kratos-kit-manifest.json"), []byte(unsafe), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, _, code = runSkillsAt(t, "install", "--scope", "global", "--agent", "claude", "--json")
	if code == 0 {
		t.Fatalf("unsafe manifest exit = 0; stdout:\n%s", stdout)
	}
	out = decodeSkills(t, stdout)
	if out.OK || out.Error == nil || out.Error.Code != "manifest_invalid" {
		t.Fatalf("unsafe manifest failure = %+v, want manifest_invalid", out)
	}
}

func TestSkillsInstallDoesNotTouchProjectFiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	ws := t.TempDir()
	writeMainFixture(t, ws, "kratos-kit.toml", "schema = 1\n\n[project]\nname = \"demo\"\n")
	writeMainFixture(t, ws, "AGENTS.md", "# AGENTS\n")
	writeMainFixture(t, ws, "docs/spec/architecture.md", "# arch\n")
	writeMainFixture(t, ws, "go.mod", "module example.com/ws\n\ngo 1.27.4\n")
	before := map[string]string{
		"kratos-kit.toml":           "schema = 1\n\n[project]\nname = \"demo\"\n",
		"AGENTS.md":                 "# AGENTS\n",
		"docs/spec/architecture.md": "# arch\n",
		"go.mod":                    "module example.com/ws\n\ngo 1.27.4\n",
	}
	t.Chdir(ws)
	_, stderr, code := runSkillsAt(t, "install", "--scope", "workspace", "--agent", "all", "--json")
	if code != 0 {
		t.Fatalf("workspace install exit = %d; stderr:\n%s", code, stderr)
	}
	for rel, want := range before {
		got, err := os.ReadFile(filepath.Join(ws, filepath.FromSlash(rel)))
		if err != nil || string(got) != want {
			t.Errorf("project file %s changed: %q, %v", rel, got, err)
		}
	}
	entries, err := os.ReadDir(ws)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, entry := range entries {
		names[entry.Name()] = true
	}
	for _, want := range []string{".claude", ".agents", "AGENTS.md", "docs", "go.mod", "kratos-kit.toml"} {
		if !names[want] {
			t.Errorf("workspace entry %s missing after install: %v", want, names)
		}
	}
	if len(names) != 6 {
		t.Errorf("workspace entries = %v, want only project files plus .claude/.agents", names)
	}
}

func TestSkillsInstallRollsBackOnWriteFailure(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission-based failure simulation requires a non-root user")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeMainFixture(t, home, ".claude/commands/user.txt", "commands user\n")
	writeMainFixture(t, home, ".claude/skills/init-project/references/user.txt", "references user\n")
	refsDir := filepath.Join(home, ".claude", "skills", "init-project", "references")
	if err := os.Chmod(refsDir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(refsDir, 0o755) })

	stdout, stderr, code := runSkillsAt(t, "install", "--scope", "global", "--agent", "claude", "--json")
	if code == 0 {
		t.Fatalf("install into read-only directory exit = 0; stdout:\n%s", stdout)
	}
	out := decodeSkills(t, stdout)
	if out.OK || out.Error == nil || out.Error.Code != "install_failed" {
		t.Fatalf("failure = %+v, want install_failed", out)
	}
	if !strings.Contains(stderr, "Error:") {
		t.Errorf("stderr lacks human error line:\n%s", stderr)
	}
	for _, rel := range []string{
		".claude/commands/init-project.md",
		".claude/skills/init-project/SKILL.md",
		".claude/skills/init-project/references/adr-triggers.md",
		".claude/.kratos-kit-manifest.json",
	} {
		if _, err := os.Stat(filepath.Join(home, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Errorf("partial file %s survived rollback: %v", rel, err)
		}
	}
	if got, err := os.ReadFile(filepath.Join(home, ".claude", "commands", "user.txt")); err != nil || string(got) != "commands user\n" {
		t.Errorf("user command file changed: %q, %v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(refsDir, "user.txt")); err != nil || string(got) != "references user\n" {
		t.Errorf("user reference file changed: %q, %v", got, err)
	}
}

func readSkillTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func skillAssetTexts(t *testing.T) map[string]string {
	t.Helper()
	assets, err := skill.Assets()
	if err != nil {
		t.Fatalf("skill.Assets: %v", err)
	}
	out := map[string]string{}
	for _, asset := range assets {
		if len(asset.Content) == 0 {
			t.Errorf("asset %s is empty", asset.Path)
		}
		out[asset.Path] = string(asset.Content)
	}
	return out
}

func assertContains(t *testing.T, label, text string, needles ...string) {
	t.Helper()
	for _, needle := range needles {
		if !strings.Contains(text, needle) {
			t.Errorf("%s lacks %q", label, needle)
		}
	}
}

func TestSkillAssetsLogicalTreeAndContent(t *testing.T) {
	texts := skillAssetTexts(t)
	want := []string{
		"commands/init-project.md",
		"skills/init-project/SKILL.md",
		"skills/init-project/references/adr-triggers.md",
		"skills/init-project/references/blueprint.md",
		"skills/init-project/references/commands.md",
		"skills/init-project/references/interview.md",
	}
	if len(texts) != len(want) {
		t.Fatalf("asset tree = %v, want %v", mapKeys(texts), want)
	}
	for _, rel := range want {
		if _, ok := texts[rel]; !ok {
			t.Errorf("asset tree lacks %s", rel)
		}
	}

	skillMD := texts["skills/init-project/SKILL.md"]
	if !strings.HasPrefix(skillMD, "---\nname: init-project\ndescription: ") {
		t.Errorf("SKILL.md lacks skill frontmatter:\n%s", skillMD[:min(len(skillMD), 200)])
	}
	for step := 1; step <= 9; step++ {
		marker := fmt.Sprintf("### %d. ", step)
		if !strings.Contains(skillMD, marker) {
			t.Errorf("SKILL.md lacks workflow step heading %q", marker)
		}
	}
	assertContains(t, "SKILL.md", skillMD,
		"kratos-kit preset list --json",
		"kratos-kit preset show",
		"kratos-kit app component list --json",
		"references/interview.md",
		"references/adr-triggers.md",
		"references/blueprint.md",
		"references/commands.md",
		"kratos-kit blueprint validate <target>/blueprint.toml --adr-dir <target>/docs/adr --json",
		"kratos-kit blueprint plan <target>/blueprint.toml --json",
		"kratos-kit project new <target> --module <module> --name <name> --preset <preset> --blueprint <target>/blueprint.toml --dry-run --json",
		"kratos-kit project new <target> --module <module> --name <name> --preset <preset> --blueprint <target>/blueprint.toml --json",
		"kratos-kit app list --check --json",
		"kratos-kit docs check --adr --json",
		"kratos-kit docs render --dry-run --json",
		"kratos-kit docs render --json",
		"kratos-kit docs render --force",
		"--resume",
		"明确确认",
		"不编造决策",
		"停止并询问",
		"不生成前端代码",
		"`kratos-kit.toml`",
		"不由本 skill 手写",
		"除非用户明确要求",
	)
	// ADR confirmation gate appears before any ADR write instruction.
	if !strings.Contains(skillMD, "只有用户**明确确认**后才把 ADR 写入") {
		t.Errorf("SKILL.md lacks explicit ADR confirmation gate")
	}
	// Dry-run confirmation gate appears before execution.
	if !strings.Contains(skillMD, "只有用户明确确认后才继续执行") {
		t.Errorf("SKILL.md lacks explicit dry-run execution confirmation gate")
	}

	orderInSkill := []string{
		"kratos-kit preset list --json",
		"kratos-kit blueprint validate",
		"kratos-kit blueprint plan",
		"--dry-run",
		"kratos-kit app list --check --json",
		"kratos-kit docs check --adr --json",
		"kratos-kit docs render --dry-run --json",
	}
	assertOrdered(t, "SKILL.md", skillMD, orderInSkill)

	interview := texts["skills/init-project/references/interview.md"]
	assertContains(t, "interview.md", interview,
		"## 轮 1", "## 轮 2", "## 轮 3", "## 轮 4", "## 停止条件",
		"kratos-kit preset list --json",
		"kratos-kit preset show <ref> --json",
		"kratos-kit app component list --json",
		"不生成前端代码",
		"depends_on",
		"policies",
		"TODO",
	)

	adr := texts["skills/init-project/references/adr-triggers.md"]
	assertContains(t, "adr-triggers.md", adr,
		"ADR-trigger-01", "ADR-trigger-02", "ADR-trigger-03",
		"ADR-trigger-04", "ADR-trigger-05", "ADR-trigger-06",
		"`id`", "`title`", "`status`", "`scope`", "`supersedes`",
		"proposed", "accepted", "superseded", "deprecated",
		"## 背景与问题", "## 决策", "## 取舍", "## 影响",
		"docs/adr/<NNNN>-<slug>.md",
		"只有用户**明确确认**后才创建",
		"kratos-kit docs check --adr --json",
	)

	blueprint := texts["skills/init-project/references/blueprint.md"]
	assertContains(t, "blueprint.md", blueprint,
		"schema = 1", "preset =", "[[app]]", "[[frontend]]",
		"[[external_system]]", "[[data_ownership]]", "[policies]",
		"depends_on = []", "components = []",
		"TODO: 调用关系未在 blueprint 声明",
		"TODO: 职责未在 blueprint 声明",
		"TODO: 数据所有权未在 blueprint 声明",
		"不生成代码",
		"kratos-kit blueprint validate <target>/blueprint.toml --adr-dir <target>/docs/adr --json",
		"kratos-kit blueprint plan",
	)

	commandsMD := texts["skills/init-project/references/commands.md"]
	assertContains(t, "commands.md", commandsMD,
		"kratos-kit skills install",
		".claude/.kratos-kit-manifest.json",
		".agents/.kratos-kit-manifest.json",
		"install_conflict",
		"project_root_not_found",
		"manifest_invalid",
		"install_failed",
		"invalid_scope",
		"invalid_agent",
		"--resume",
		"## 跨 agent 回退指南",
		"kratos-kit --help",
		".agents/skills/init-project/SKILL.md",
		"kratos-kit docs render --dry-run --json",
		"kratos-kit docs render --json",
		"kratos-kit docs render --force",
	)
	fallbackStart := strings.Index(commandsMD, "## 跨 agent 回退指南")
	if fallbackStart < 0 {
		t.Fatal("commands.md lacks fallback guide heading")
	}
	fallback := commandsMD[fallbackStart:]
	assertOrdered(t, "commands.md fallback", fallback, []string{
		"kratos-kit preset list --json",
		"kratos-kit preset show",
		"kratos-kit app component list --json",
		"kratos-kit blueprint validate",
		"kratos-kit blueprint plan",
		"kratos-kit project new",
		"--dry-run",
		"kratos-kit app list --check --json",
		"kratos-kit docs check --adr --json",
		"kratos-kit docs render --dry-run --json",
	})

	slash := texts["commands/init-project.md"]
	assertContains(t, "commands/init-project.md", slash, "init-project", "skill", "$ARGUMENTS")
	for _, duplicated := range []string{"kratos-kit project new", "blueprint validate", "### "} {
		if strings.Contains(slash, duplicated) {
			t.Errorf("slash command duplicates workflow prose %q:\n%s", duplicated, slash)
		}
	}
}

func mapKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func assertOrdered(t *testing.T, label, text string, tokens []string) {
	t.Helper()
	prev := -1
	prevToken := ""
	for _, token := range tokens {
		idx := strings.Index(text, token)
		if idx < 0 {
			t.Errorf("%s lacks ordered token %q", label, token)
			continue
		}
		if idx < prev {
			t.Errorf("%s token %q appears before %q", label, token, prevToken)
		}
		prev = idx
		prevToken = token
	}
}

var backtickKratosRE = regexp.MustCompile("`(kratos-kit[^`]*)`")

func extractKratosCommands(content string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(raw string) {
		raw = strings.TrimSpace(raw)
		if !strings.HasPrefix(raw, "kratos-kit ") || seen[raw] {
			return
		}
		seen[raw] = true
		out = append(out, raw)
	}
	for _, match := range backtickKratosRE.FindAllStringSubmatch(content, -1) {
		add(match[1])
	}
	for line := range strings.SplitSeq(content, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "kratos-kit ") {
			add(line)
		}
	}
	return out
}

func lookupFlag(cmd *cobra.Command, name string) *pflag.Flag {
	for current := cmd; current != nil; current = current.Parent() {
		if flag := current.Flags().Lookup(name); flag != nil {
			return flag
		}
		if flag := current.PersistentFlags().Lookup(name); flag != nil {
			return flag
		}
	}
	return nil
}

func TestSkillAssetsReferenceExistingCommandsAndFlags(t *testing.T) {
	root := newRootCmd(NewDeps())
	for rel, content := range skillAssetTexts(t) {
		commands := extractKratosCommands(content)
		if rel == "commands/init-project.md" {
			continue
		}
		if len(commands) == 0 {
			t.Errorf("%s references no kratos-kit commands", rel)
		}
		for _, raw := range commands {
			validateSkillCommand(t, rel, root, raw)
		}
	}
	for _, route := range []string{
		"preset list", "preset show", "blueprint validate", "blueprint plan",
		"project new", "app component list", "app list", "docs render",
		"docs check", "skills install", "gen data", "gen proto", "gen api",
	} {
		parts := strings.Fields(route)
		cmd := root
		for _, part := range parts {
			cmd = findSubcommand(cmd, part)
			if cmd == nil {
				t.Fatalf("root command tree lacks route %q", route)
			}
		}
	}
}

func validateSkillCommand(t *testing.T, file string, root *cobra.Command, raw string) {
	t.Helper()
	tokens := strings.Fields(raw)
	if len(tokens) == 0 || tokens[0] != "kratos-kit" {
		t.Errorf("%s: malformed command %q", file, raw)
		return
	}
	cmd := root
	var positionals []string
	sawSubcommand := false
	for i := 1; i < len(tokens); i++ {
		tok := strings.TrimSpace(tokens[i])
		tok = strings.TrimLeft(tok, "[")
		tok = strings.TrimRight(tok, "]")
		if tok == "" {
			continue
		}
		if strings.HasPrefix(tok, "-") {
			if tok == "-h" || tok == "--help" {
				continue
			}
			name := strings.TrimLeft(tok, "-")
			hasValue := false
			if before, _, ok := strings.Cut(name, "="); ok {
				name = before
				hasValue = true
			}
			flag := lookupFlag(cmd, name)
			if flag == nil {
				t.Errorf("%s: %q references unknown flag --%s on %q", file, raw, name, cmd.CommandPath())
				continue
			}
			if !hasValue && flag.NoOptDefVal == "" && i+1 < len(tokens) {
				i++
			}
			continue
		}
		if !sawSubcommand {
			child := findSubcommand(cmd, tok)
			if child == nil {
				t.Errorf("%s: %q references unknown command %q under %q", file, raw, tok, cmd.CommandPath())
				return
			}
			cmd = child
			sawSubcommand = true
			continue
		}
		if child := findSubcommand(cmd, tok); child != nil && len(positionals) == 0 {
			cmd = child
			continue
		}
		positionals = append(positionals, tok)
	}
	if !sawSubcommand {
		if raw == "kratos-kit --help" {
			return
		}
		t.Errorf("%s: %q does not resolve to a subcommand", file, raw)
		return
	}
	if cmd.Args != nil {
		if err := cmd.Args(cmd, positionals); err != nil {
			t.Errorf("%s: %q has invalid arguments for %q: %v", file, raw, cmd.CommandPath(), err)
		}
	}
}

func TestRenderedAgentsRoutesFallbackWorkflow(t *testing.T) {
	repoRoot, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	target := createMinimalProject(t, base)
	rendered := readMainFile(t, filepath.Join(target, "AGENTS.md"))
	tokens := []string{
		".agents/skills/init-project/SKILL.md",
		"kratos-kit skills install --agent agents",
		"kratos-kit --help",
		"kratos-kit preset list --json",
		"kratos-kit preset show <ref> --json",
		"kratos-kit app component list --json",
		"kratos-kit blueprint validate blueprint.toml --adr-dir docs/adr --json",
		"kratos-kit blueprint plan blueprint.toml --json",
		"kratos-kit project new <dir> --module <module> --name <name> --preset <ref> --blueprint blueprint.toml --dry-run --json",
		"kratos-kit project new <dir> --module <module> --name <name> --preset <ref> --blueprint blueprint.toml --json",
		"--resume",
		"kratos-kit app list --check --json",
		"kratos-kit docs check --adr --json",
		"kratos-kit docs render --json",
		"--force",
	}
	assertContains(t, "rendered AGENTS.md", rendered, tokens...)
	assertOrdered(t, "rendered AGENTS.md", rendered, []string{
		"kratos-kit preset list --json",
		"kratos-kit app component list --json",
		"kratos-kit blueprint validate",
		"kratos-kit blueprint plan",
		"kratos-kit project new <dir> --module <module> --name <name> --preset <ref> --blueprint blueprint.toml --dry-run --json",
		"kratos-kit project new <dir> --module <module> --name <name> --preset <ref> --blueprint blueprint.toml --json",
		"kratos-kit app list --check --json",
		"kratos-kit docs check --adr --json",
		"kratos-kit docs render --json",
	})
	root := newRootCmd(NewDeps())
	for _, raw := range extractKratosCommands(rendered) {
		if raw == "kratos-kit <command> --help" {
			continue
		}
		validateSkillCommand(t, "rendered AGENTS.md", root, raw)
	}

	for _, path := range []string{
		filepath.Join(repoRoot, "layout", "AGENTS.md"),
		filepath.Join(repoRoot, "internal", "docs", "templates", "agents.md.tmpl"),
	} {
		text := readSkillTestFile(t, path)
		assertContains(t, path, text, tokens...)
	}
	fallback := skillAssetTexts(t)["skills/init-project/references/commands.md"]
	assertContains(t, "commands.md fallback", fallback,
		".agents/skills/init-project/SKILL.md",
		"kratos-kit skills install",
		"kratos-kit preset list --json",
		"kratos-kit blueprint validate",
		"kratos-kit app list --check --json",
		"kratos-kit docs render --dry-run --json",
	)
}

func TestAppListCheckJSONForSkillDelivery(t *testing.T) {
	base := t.TempDir()
	target := createMinimalProject(t, base)
	t.Chdir(target)

	type checkOut struct {
		OK     bool   `json:"ok"`
		Root   string `json:"root"`
		Drifts []struct {
			App     string `json:"app"`
			Message string `json:"message"`
		} `json:"drifts"`
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	run := func() (checkOut, string, int) {
		stdout, stderr, code := runRootAt(t, nil, "app", "list", "--check", "--json")
		var out checkOut
		if err := json.Unmarshal([]byte(stdout), &out); err != nil {
			t.Fatalf("app list --check --json is not JSON: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
		}
		return out, stderr, code
	}

	out, stderr, code := run()
	if code != 0 {
		t.Fatalf("app list --check --json exit = %d; stderr:\n%s", code, stderr)
	}
	if !out.OK || out.Error != nil || len(out.Drifts) != 0 {
		t.Errorf("clean check result = %+v", out)
	}
	if out.Root == "" || !strings.HasSuffix(out.Root, filepath.Base(target)) {
		t.Errorf("check root = %q, want target %q", out.Root, target)
	}

	if err := os.MkdirAll(filepath.Join(target, "app", "service", "ghost"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, stderr, code = run()
	if code == 0 {
		t.Fatalf("drift check exit = 0, want non-zero")
	}
	if out.OK || out.Error == nil || out.Error.Code != "registry_drift" || len(out.Drifts) == 0 {
		t.Errorf("drift check result = %+v, want ok:false registry_drift with drifts", out)
	}
	if !strings.Contains(stderr, "Error:") {
		t.Errorf("stderr lacks human error line:\n%s", stderr)
	}
}
