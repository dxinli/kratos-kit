package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/component"
)

type docsCheckIssueJSON struct {
	File    string `json:"file"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

type docsCheckResultJSON struct {
	OK      bool                  `json:"ok"`
	Checked int                   `json:"checked"`
	Skipped int                   `json:"skipped"`
	Errors  []docsCheckIssueJSON  `json:"errors"`
	Error   *docsCheckFailureData `json:"error"`
}

type docsCheckFailureData struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func runDocsCheckAt(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := executeWith(append([]string{"docs", "check"}, args...), &stdout, &stderr, Deps{
		ToolRunner: &fakeToolRunner{},
		Catalog:    &component.EmbeddedCatalog{},
	})
	return stdout.String(), stderr.String(), code
}

func mustRunDocsCheck(t *testing.T, args ...string) string {
	t.Helper()
	stdout, stderr, code := runDocsCheckAt(t, args...)
	if code != 0 {
		t.Fatalf("docs check %s exit = %d, want 0; stderr:\n%s\nstdout:\n%s", strings.Join(args, " "), code, stderr, stdout)
	}
	return stdout
}

func decodeDocsCheck(t *testing.T, stdout string) docsCheckResultJSON {
	t.Helper()
	var out docsCheckResultJSON
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("docs check --json is not valid JSON: %v\n%s", err, stdout)
	}
	return out
}

func writeProjectMetadataFixture(t *testing.T, root string) {
	t.Helper()
	writeMainFixture(t, root, "kratos-kit.toml", `schema = 1

[project]
name = "demo"
layout = "builtin"
`)
}

func TestDocsCheckRegistersCommandAndRequiresADRFlag(t *testing.T) {
	root := newRootCmd(NewDeps())
	docsCmd := findSubcommand(root, "docs")
	if docsCmd == nil {
		t.Fatal("root command does not register docs")
	}
	checkCmd := findSubcommand(docsCmd, "check")
	if checkCmd == nil {
		t.Fatalf("docs does not register check")
	}
	var stdout, stderr bytes.Buffer
	if code := executeWith([]string{"docs", "check", "--help"}, &stdout, &stderr, NewDeps()); code != 0 {
		t.Fatalf("docs check --help exit = %d; stderr:\n%s", code, stderr.String())
	}
	for _, flag := range []string{"--adr", "--adr-dir", "--json"} {
		if !strings.Contains(stdout.String(), flag) {
			t.Errorf("docs check help lacks %s:\n%s", flag, stdout.String())
		}
	}

	cwd := t.TempDir()
	t.Chdir(cwd)
	stdout.Reset()
	stderr.Reset()
	code := executeWith([]string{"docs", "check"}, &stdout, &stderr, Deps{ToolRunner: &fakeToolRunner{}, Catalog: &component.EmbeddedCatalog{}})
	if code == 0 {
		t.Fatalf("docs check without --adr exited 0:\n%s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	stdoutText, _, code := runDocsCheckAt(t, "--json")
	if code == 0 {
		t.Fatalf("docs check --json without --adr exited 0:\n%s", stdoutText)
	}
	out := decodeDocsCheck(t, stdoutText)
	if out.OK || out.Error == nil || out.Error.Code != "invalid_input" {
		t.Errorf("failure = %+v, want unified invalid_input error", out)
	}
}

func findSubcommand(parent *cobra.Command, name string) *cobra.Command {
	for _, child := range parent.Commands() {
		if child.Name() == name {
			return child
		}
	}
	return nil
}

func TestDocsCheckDefaultDirUsesProjectRootAndSkipsFreeForm(t *testing.T) {
	root := t.TempDir()
	writeProjectMetadataFixture(t, root)
	writeMainFixture(t, root, "docs/adr/0003-good.md", `---
id: "0003"
title: "项目元数据与组件模型"
status: accepted
scope: ["metadata", "components"]
supersedes: []
---

正文……
`)
	writeMainFixture(t, root, "docs/adr/0001-free.md", "# free-form ADR\n")
	writeMainFixture(t, root, "docs/adr/README.md", "# ADR\n")
	writeMainFixture(t, root, "docs/adr/_template.md", "---\nid: \"0000\"\n---\n")
	writeMainFixture(t, root, "docs/adr/notes-custom.md", "---\nid: \"9999\"\ntitle: \"ignored\"\n---\n")
	if err := os.MkdirAll(filepath.Join(root, "sub", "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(root, "sub", "dir"))

	out := decodeDocsCheck(t, mustRunDocsCheck(t, "--adr", "--json"))
	if !out.OK || out.Checked != 1 || out.Skipped != 4 {
		t.Errorf("result = %+v, want ok checked=1 skipped=4", out)
	}
	if out.Errors == nil || len(out.Errors) != 0 {
		t.Errorf("errors = %#v, want empty array", out.Errors)
	}
	human := mustRunDocsCheck(t, "--adr")
	if !strings.Contains(human, "checked 1, skipped 4") {
		t.Errorf("human output = %q, want checked 1, skipped 4", human)
	}
}

func TestDocsCheckSupportsBlockListsCommentsAndSupersedes(t *testing.T) {
	root := t.TempDir()
	writeProjectMetadataFixture(t, root)
	// Free-form formal ADR file participates in supersedes existence.
	writeMainFixture(t, root, "docs/adr/0001-free.md", "# old ADR\n")
	writeMainFixture(t, root, "docs/adr/0002-next.md", `---
id: '0002'
title: "Supported syntax"
status: superseded # inline comment
scope:
  - metadata
  - components # trailing comment
supersedes: [0001]
---
body
`)
	t.Chdir(root)
	out := decodeDocsCheck(t, mustRunDocsCheck(t, "--adr", "--json"))
	if !out.OK || out.Checked != 1 || out.Skipped != 1 {
		t.Errorf("result = %+v, want ok checked=1 skipped=1", out)
	}
}

func TestDocsCheckReportsEveryValidationError(t *testing.T) {
	root := t.TempDir()
	writeProjectMetadataFixture(t, root)

	valid := func(id, body string) string {
		return "---\nid: \"" + id + "\"\ntitle: \"" + id + " title\"\nstatus: proposed\nscope: [\"scope\"]\nsupersedes: []\n---\n" + body
	}
	writeMainFixture(t, root, "docs/adr/0001-valid.md", valid("0001", "ok body\n"))
	writeMainFixture(t, root, "docs/adr/0002-missing-title.md", "---\nid: \"0002\"\nstatus: accepted\nscope: [\"scope\"]\n---\n")
	writeMainFixture(t, root, "docs/adr/0003-bad-status.md", "---\nid: \"0003\"\ntitle: \"t\"\nstatus: maybe\nscope: [\"scope\"]\n---\n")
	writeMainFixture(t, root, "docs/adr/0004-empty-scope.md", "---\nid: \"0004\"\ntitle: \"t\"\nstatus: accepted\nscope: []\n---\n")
	writeMainFixture(t, root, "docs/adr/0005-bad-scope-item.md", "---\nid: \"0005\"\ntitle: \"t\"\nstatus: accepted\nscope: [\"ok\", \"\"]\n---\n")
	writeMainFixture(t, root, "docs/adr/0006-mismatch.md", "---\nid: \"9999\"\ntitle: \"t\"\nstatus: accepted\nscope: [\"scope\"]\n---\n")
	writeMainFixture(t, root, "docs/adr/0007-unknown-field.md", "---\nid: \"0007\"\ntitle: \"t\"\nstatus: accepted\nscope: [\"scope\"]\nowner: \"x\"\n---\n")
	writeMainFixture(t, root, "docs/adr/0008-self-supersede.md", "---\nid: \"0008\"\ntitle: \"t\"\nstatus: accepted\nscope: [\"scope\"]\nsupersedes: [\"0008\"]\n---\n")
	writeMainFixture(t, root, "docs/adr/0009-dangling-supersede.md", "---\nid: \"0009\"\ntitle: \"t\"\nstatus: accepted\nscope: [\"scope\"]\nsupersedes: [\"9999\"]\n---\n")
	writeMainFixture(t, root, "docs/adr/0010-malformed-yaml.md", "---\nid: \"0010\"\ntitle: \"unterminated\nstatus: accepted\nscope: [\"scope\"]\n---\n")
	writeMainFixture(t, root, "docs/adr/0011-no-closing.md", "---\nid: \"0011\"\ntitle: \"t\"\n")
	writeMainFixture(t, root, "docs/adr/0012-duplicate-a.md", valid("0012", "a\n"))
	writeMainFixture(t, root, "docs/adr/0013-duplicate-b.md", valid("0012", "b\n"))
	writeMainFixture(t, root, "docs/adr/0014-bad-id.md", "---\nid: \"14\"\ntitle: \"t\"\nstatus: accepted\nscope: [\"scope\"]\n---\n")
	writeMainFixture(t, root, "docs/adr/0015-empty-title.md", "---\nid: \"0015\"\ntitle: \"  \"\nstatus: accepted\nscope: [\"scope\"]\n---\n")
	writeMainFixture(t, root, "docs/adr/0016-bad-supersede.md", "---\nid: \"0016\"\ntitle: \"t\"\nstatus: accepted\nscope: [\"scope\"]\nsupersedes: [\"12\"]\n---\n")
	writeMainFixture(t, root, "docs/adr/0017-scalar-scope.md", "---\nid: \"0017\"\ntitle: \"t\"\nstatus: accepted\nscope: metadata\n---\n")
	writeMainFixture(t, root, "docs/adr/0018-not-yaml.md", "---\njust a line\n---\n")
	t.Chdir(root)

	before := snapshotTree(t, root)
	stdout, _, code := runDocsCheckAt(t, "--adr", "--json")
	if code == 0 {
		t.Fatalf("invalid ADRs exited 0:\n%s", stdout)
	}
	if after := snapshotTree(t, root); after != before {
		t.Errorf("docs check --adr modified the tree")
	}
	out := decodeDocsCheck(t, stdout)
	if out.OK {
		t.Fatalf("ok = true on validation errors")
	}
	if out.Error != nil {
		t.Errorf("validation failure used unified error envelope: %+v", out.Error)
	}
	if out.Checked != 18 || out.Skipped != 0 {
		t.Errorf("checked/skipped = %d/%d, want 18/0", out.Checked, out.Skipped)
	}
	find := func(fileSuffix, field string) bool {
		for _, issue := range out.Errors {
			if strings.HasSuffix(issue.File, fileSuffix) && issue.Field == field && issue.Message != "" {
				return true
			}
		}
		return false
	}
	expect := []struct{ file, field string }{
		{"0002-missing-title.md", "title"},
		{"0003-bad-status.md", "status"},
		{"0004-empty-scope.md", "scope"},
		{"0005-bad-scope-item.md", "scope"},
		{"0006-mismatch.md", "id"},
		{"0007-unknown-field.md", "owner"},
		{"0008-self-supersede.md", "supersedes"},
		{"0009-dangling-supersede.md", "supersedes"},
		{"0010-malformed-yaml.md", "title"},
		{"0011-no-closing.md", "frontmatter"},
		{"0013-duplicate-b.md", "id"},
		{"0014-bad-id.md", "id"},
		{"0015-empty-title.md", "title"},
		{"0016-bad-supersede.md", "supersedes"},
		{"0017-scalar-scope.md", "scope"},
		{"0018-not-yaml.md", "frontmatter"},
	}
	for _, want := range expect {
		if !find(want.file, want.field) {
			t.Errorf("errors missing %s field %s:\n%+v", want.file, want.field, out.Errors)
		}
	}
	for _, issue := range out.Errors {
		if !strings.HasPrefix(issue.File, "docs/adr/") {
			t.Errorf("issue file = %q, want docs/adr/ relative prefix", issue.File)
		}
		if issue.Message == "" {
			t.Errorf("issue %+v has empty message", issue)
		}
	}
	human, _, code := runDocsCheckAt(t, "--adr")
	if code == 0 {
		t.Fatalf("human invalid ADRs exited 0")
	}
	for _, want := range []string{"0003-bad-status.md", "status", "maybe"} {
		if !strings.Contains(human, want) {
			t.Errorf("human failure output missing %q:\n%s", want, human)
		}
	}
}

func TestDocsCheckMetadataResolutionAndExplicitAdrDir(t *testing.T) {
	t.Run("no metadata and no adr-dir", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		stdout, _, code := runDocsCheckAt(t, "--adr", "--json")
		if code == 0 {
			t.Fatalf("missing metadata exited 0:\n%s", stdout)
		}
		out := decodeDocsCheck(t, stdout)
		if out.OK || out.Error == nil || out.Error.Code != "metadata_missing" {
			t.Errorf("result = %+v, want metadata_missing", out)
		}
	})

	t.Run("explicit adr-dir without metadata", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		writeMainFixture(t, cwd, "adrs/0001-good.md", `---
id: "0001"
title: "ok"
status: proposed
scope: ["scope"]
---
`)
		out := decodeDocsCheck(t, mustRunDocsCheck(t, "--adr", "--adr-dir", "adrs", "--json"))
		if !out.OK || out.Checked != 1 || out.Skipped != 0 {
			t.Errorf("result = %+v, want checked=1", out)
		}
		// Missing explicit directory is success with zero files.
		out = decodeDocsCheck(t, mustRunDocsCheck(t, "--adr", "--adr-dir", "missing", "--json"))
		if !out.OK || out.Checked != 0 || out.Skipped != 0 || len(out.Errors) != 0 {
			t.Errorf("missing dir result = %+v, want zero success", out)
		}
		human := mustRunDocsCheck(t, "--adr", "--adr-dir", "missing")
		if !strings.Contains(human, "checked 0, skipped 0") {
			t.Errorf("missing dir human = %q", human)
		}
	})

	t.Run("explicit adr-dir failure display and read-only", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		writeMainFixture(t, cwd, "custom/0001-bad.md", `---
id: "0002"
title: "bad"
status: proposed
scope: ["scope"]
---
`)
		if err := os.MkdirAll(filepath.Join(cwd, "docs"), 0o755); err != nil {
			t.Fatal(err)
		}
		before := snapshotTree(t, cwd)
		stdout, _, code := runDocsCheckAt(t, "--adr", "--adr-dir", "custom", "--json")
		if code == 0 {
			t.Fatalf("invalid explicit dir exited 0:\n%s", stdout)
		}
		out := decodeDocsCheck(t, stdout)
		if out.OK || len(out.Errors) == 0 {
			t.Errorf("result = %+v, want errors", out)
		}
		if out.Errors[0].File != "custom/0001-bad.md" {
			t.Errorf("file = %q, want custom/0001-bad.md", out.Errors[0].File)
		}
		if after := snapshotTree(t, cwd); after != before {
			t.Errorf("docs check modified the tree")
		}
	})
}
