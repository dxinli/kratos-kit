package adr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseContentRejectsUnsupportedYAMLConstructs(t *testing.T) {
	lines := []string{
		`title: |`,
		`title: >`,
		`title: |-`,
		`title: >-`,
		`title: &anchor value`,
		`title: *alias`,
		`title: !tag value`,
		`title: {nested: map}`,
	}
	for _, line := range lines {
		t.Run(line, func(t *testing.T) {
			content := "---\nid: \"0001\"\n" + line + "\nstatus: accepted\nscope: [\"scope\"]\n---\n"
			_, has, errs := ParseContent("0001-test.md", []byte(content))
			if !has {
				t.Fatal("frontmatter was not detected")
			}
			if len(errs) == 0 {
				t.Fatalf("%q was accepted, want frontmatter YAML error", line)
			}
			if errs[0].Field != "frontmatter" {
				t.Errorf("error field = %q, want frontmatter: %+v", errs[0].Field, errs)
			}
		})
	}
	for _, item := range []string{"- &anchor value", "- *alias", "- !tag value", "- [nested]"} {
		t.Run("list "+item, func(t *testing.T) {
			content := "---\nid: \"0001\"\ntitle: \"t\"\nstatus: accepted\nscope:\n  " + item + "\n---\n"
			_, _, errs := ParseContent("0001-test.md", []byte(content))
			if len(errs) == 0 {
				t.Fatalf("list item %q was accepted, want YAML error", item)
			}
			if errs[0].Field != "frontmatter" {
				t.Errorf("error field = %q, want frontmatter: %+v", errs[0].Field, errs)
			}
		})
	}
}

func TestParseContentAcceptsQuotedIndicatorCharacters(t *testing.T) {
	content := "---\nid: \"0001\"\ntitle: \"|literal & anchor *alias !tag\"\nstatus: accepted\nscope: [\"scope\"]\n---\n"
	rec, _, errs := ParseContent("0001-test.md", []byte(content))
	if len(errs) > 0 {
		t.Fatalf("quoted scalar rejected: %+v", errs)
	}
	if !strings.HasPrefix(rec.Title, "|literal") {
		t.Errorf("title = %q", rec.Title)
	}
}

func TestLoadDirReportsDuplicateIDsWithOtherFieldErrors(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		// The first file is invalid (missing title) but declares id 0001.
		"0001-invalid.md": "---\nid: \"0001\"\nstatus: accepted\nscope: [\"scope\"]\n---\n",
		"0002-valid.md":   "---\nid: \"0001\"\ntitle: \"t\"\nstatus: accepted\nscope: [\"scope\"]\n---\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	res, err := LoadDir(dir)
	if err != nil {
		t.Fatalf("LoadDir: %v", err)
	}
	if res.Checked != 2 {
		t.Errorf("checked = %d, want 2", res.Checked)
	}
	found := false
	for _, issue := range res.Errors {
		if issue.File == "0002-valid.md" && issue.Field == "id" && strings.Contains(issue.Message, "duplicate ADR id") {
			found = true
		}
	}
	if !found {
		t.Errorf("errors = %+v, want duplicate id reported on 0002-valid.md", res.Errors)
	}
}
