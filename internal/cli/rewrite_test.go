package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewRewritesAllIdentityPositions(t *testing.T) {
	layout := newTestLayout(t)
	target := newTestTarget(t, "newproj")

	stdout, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/newproj",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	assertFile(t, target, "go.mod", "module github.com/example/newproj\n\ngo 1.22\n")
	assertFile(t, target, "Makefile", "MODULE := github.com/example/newproj\n")
	assertFile(t, target, "README.md", "# newproj\n\nThis project is a Kratos layout.\n")
	assertFile(t, target, "AGENTS.md", "Use `newproj` as the template.\n")
	assertFile(t, target, "buf.gen.yaml", "version: v2\nplugins:\n  - local: protoc-gen-openapiv2\n    out: docs/openapi\n    opt:\n      - title=newproj-api\n")
	assertFile(t, target, "deploy/compose/compose.yaml", "name: newproj-dev\nservices:\n  db:\n    environment:\n      POSTGRES_DB: newproj_test\n")
	assertFile(t, target, "clients/packages/ui/package.json", "{\n  \"name\": \"@newproj/ui\",\n  \"private\": true\n}\n")
	assertFile(t, target, "configs/sample.env", "NEWPROJ_DATABASE_URL=postgres://localhost/newproj_test\n")
	assertFile(t, target, "pkg/greet/greet.go", "package greet\n\nimport \"github.com/example/newproj/pkg/hello\"\n\n// Message returns a greeting from the hello package.\nfunc Message() string {\n\treturn hello.Greeting()\n}\n")
	assertFile(t, target, "scripts/check-boundary.sh", "#!/bin/sh\ngrep -E 'github\\.com/example/newproj' go.mod\n")
	assertFile(t, target, "crlf.txt", "# newproj\r\nThis project is a Kratos layout.\r\n")

	assertContains(t, stdout, "Rewritten: 11 files")
}

func TestNewLeavesGenericWordsAndFilenamesAlone(t *testing.T) {
	layout := newTestLayout(t)
	target := newTestTarget(t, "newproj")

	_, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/newproj",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	assertFile(t, target, "docs/overview.md", "# Overview\n\nThis Kratos layout is built with kratos-layout and go-project-layout.\n")
	assertFile(t, target, "pkg/hello/hello.go", "package hello\n\n// Greeting returns a static greeting.\nfunc Greeting() string {\n\treturn \"hello\"\n}\n")
	// Paths are never renamed by v1.
	assertFile(t, target, "copy-me.txt", "copy me\n")
	assertFile(t, target, "pkg/keep.txt", "keep me\n")
	// Symlink targets are preserved verbatim.
	link, err := os.Readlink(filepath.Join(target, "README.link"))
	if err != nil {
		t.Fatalf("read symlink: %v", err)
	}
	if link != "README.md" {
		t.Errorf("symlink target = %q, want README.md", link)
	}
}

func TestNewRewriteIsNonCascading(t *testing.T) {
	layout := newTestLayout(t)
	target := newTestTarget(t, "cascade")

	_, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/layout-pro",
		"--name", "layout-pro",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	assertFile(t, target, "go.mod", "module github.com/example/layout-pro\n\ngo 1.22\n")
	assertFile(t, target, "README.md", "# layout-pro\n\nThis project is a Kratos layout.\n")
	assertFile(t, target, "deploy/compose/compose.yaml", "name: layout-pro-dev\nservices:\n  db:\n    environment:\n      POSTGRES_DB: layout-pro_test\n")
	assertFile(t, target, "clients/packages/ui/package.json", "{\n  \"name\": \"@layout-pro/ui\",\n  \"private\": true\n}\n")
	assertFile(t, target, "configs/sample.env", "LAYOUT_PRO_DATABASE_URL=postgres://localhost/layout-pro_test\n")
	assertFile(t, target, "scripts/check-boundary.sh", "#!/bin/sh\ngrep -E 'github\\.com/example/layout-pro' go.mod\n")
	assertFile(t, target, "crlf.txt", "# layout-pro\r\nThis project is a Kratos layout.\r\n")

	err := filepath.WalkDir(target, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "layout-pro-pro") {
			t.Errorf("%s contains a cascaded replacement", path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk generated project: %v", err)
	}
}

func TestNewWithSameIdentityLeavesContentUnchanged(t *testing.T) {
	layout := newTestLayout(t)
	target := newTestTarget(t, "layout")

	stdout, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/layout",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	assertFile(t, target, "go.mod", "module github.com/example/layout\n\ngo 1.22\n")
	assertFile(t, target, "README.md", "# layout\n\nThis project is a Kratos layout.\n")
	assertFile(t, target, "AGENTS.md", "Use `layout` as the template.\n")
	assertFile(t, target, "deploy/compose/compose.yaml", "name: layout-dev\nservices:\n  db:\n    environment:\n      POSTGRES_DB: layout_test\n")
	assertFile(t, target, "configs/sample.env", "LAYOUT_DATABASE_URL=postgres://localhost/layout_test\n")
	assertFile(t, target, "crlf.txt", "# layout\r\nThis project is a Kratos layout.\r\n")
	assertContains(t, stdout, "Rewritten: 0 files")
}

// TestNewDerivedNamesRespectLeftBoundary guards the derived-name rules: a
// source name that is part of a larger identifier (kratos-layout/tools) must
// not be rewritten, while a name at the start of a token still must be.
func TestNewDerivedNamesRespectLeftBoundary(t *testing.T) {
	layout := newTestLayout(t)
	writeFile(t, filepath.Join(layout, "derived.txt"), strings.Join([]string{
		"kratos-layout/tools",
		"go-project-layout/x",
		"xlayout/y",
		"layout-api layout_test @layout/types layout/child",
	}, "\n")+"\n")
	runGit(t, layout, "add", "-A")
	runGit(t, layout, "commit", "-q", "-m", "derived fixtures")

	target := newTestTarget(t, "newproj")
	_, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/newproj",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	assertFile(t, target, "derived.txt", strings.Join([]string{
		"kratos-layout/tools",
		"go-project-layout/x",
		"xlayout/y",
		"newproj-api newproj_test @newproj/types newproj/child",
	}, "\n")+"\n")
	// The framework names in the prose fixture stay untouched too.
	assertFile(t, target, "docs/overview.md", "# Overview\n\nThis Kratos layout is built with kratos-layout and go-project-layout.\n")
}

func TestNewSkipsMajorVersionSuffixInSourceName(t *testing.T) {
	layout := newTestLayout(t)
	writeFile(t, filepath.Join(layout, "go.mod"), "module github.com/example/layout/v3\n\ngo 1.22\n")
	target := newTestTarget(t, "newproj")

	stdout, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/newproj",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	// The source name is "layout", so derived identifiers and the env prefix
	// still match even though the module path ends in /v3.
	assertFile(t, target, "go.mod", "module github.com/example/newproj\n\ngo 1.22\n")
	assertFile(t, target, "deploy/compose/compose.yaml", "name: newproj-dev\nservices:\n  db:\n    environment:\n      POSTGRES_DB: newproj_test\n")
	assertFile(t, target, "configs/sample.env", "NEWPROJ_DATABASE_URL=postgres://localhost/newproj_test\n")
	assertContains(t, stdout, "Env prefix: NEWPROJ")
}

func TestNewRejectsUnusableLayoutGoMod(t *testing.T) {
	cases := []struct {
		name    string
		prepare func(t *testing.T, layout string)
		wantErr string
	}{
		{
			name: "missing",
			prepare: func(t *testing.T, layout string) {
				if err := os.Remove(filepath.Join(layout, "go.mod")); err != nil {
					t.Fatalf("remove go.mod: %v", err)
				}
			},
			wantErr: "go.mod",
		},
		{
			name: "no module directive",
			prepare: func(t *testing.T, layout string) {
				writeFile(t, filepath.Join(layout, "go.mod"), "go 1.22\n")
			},
			wantErr: "module directive",
		},
		{
			name: "unparseable",
			prepare: func(t *testing.T, layout string) {
				writeFile(t, filepath.Join(layout, "go.mod"), "module \"unterminated\n")
			},
			wantErr: "go.mod",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			layout := newTestLayout(t)
			tc.prepare(t, layout)
			target := newTestTarget(t, "bad-gomod")
			_, stderr, code := run(t,
				"new", target,
				"--layout", layout,
				"--module", "github.com/example/project",
			)
			if code == 0 {
				t.Fatal("exit code = 0, want failure")
			}
			assertContains(t, stderr, tc.wantErr)
			if _, err := os.Stat(target); !os.IsNotExist(err) {
				t.Errorf("target was created before source identity validation: %v", err)
			}
		})
	}
}

func TestNewAcceptsGoModWithOnlyModuleDirective(t *testing.T) {
	layout := newTestLayout(t)
	writeFile(t, filepath.Join(layout, "go.mod"), "module github.com/example/layout\n")
	target := newTestTarget(t, "newproj")

	_, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/newproj",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	assertFile(t, target, "go.mod", "module github.com/example/newproj\n")
}

func TestNewTextDetection(t *testing.T) {
	layout := newTestLayout(t)

	// A NUL after the first 8 KiB and valid UTF-8 means the file is still text.
	lateNUL := strings.Repeat("a", 8*1024) + "\x00\n# layout\n"
	writeFile(t, filepath.Join(layout, "late-nul.txt"), lateNUL)
	// Invalid UTF-8 marks the file binary even without a NUL byte.
	binary := "layout-\xff\n"
	writeFile(t, filepath.Join(layout, "invalid-utf8.bin"), binary)
	runGit(t, layout, "add", "-A")
	runGit(t, layout, "commit", "-q", "-m", "detection fixtures")

	target := newTestTarget(t, "newproj")
	_, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/newproj",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	assertFile(t, target, "late-nul.txt", strings.Repeat("a", 8*1024)+"\x00\n# newproj\n")
	assertFile(t, target, "invalid-utf8.bin", binary)
}

func TestNewGeneratedProjectBuilds(t *testing.T) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not available")
	}
	layout := newTestLayout(t)
	target := newTestTarget(t, "buildable")

	_, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/buildable",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	cmd := exec.Command(goBin, "build", "./...")
	cmd.Dir = target
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./... in generated project: %v\n%s", err, out)
	}
}
