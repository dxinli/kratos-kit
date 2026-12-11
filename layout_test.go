package main

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCommandPackageLayout enforces the command namespace contract:
//
//   - internal/command holds command packages only; the namespace directory
//     itself has no Go files.
//   - every package under internal/command that is not below an "internal"
//     segment is a command node and exports NewCommand.
//   - cobra is imported only by command packages and the root main package.
//   - packages outside internal/command (other than the root main package)
//     never import command packages.
//
// The "internal" segment is Go's own visibility rule: a package at
// internal/command/<subtree>/internal/<name> is private to that subtree. Those
// private tools and the testdata fixtures are exempt from the NewCommand
// requirement.
func TestCommandPackageLayout(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}

	commandRoot := filepath.Join(root, "internal", "command")
	entries, err := os.ReadDir(commandRoot)
	if err != nil {
		t.Fatalf("read %s: %v", commandRoot, err)
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") {
			t.Errorf("%s: the command namespace must contain subpackages, not Go files", filepath.Join("internal", "command", entry.Name()))
		}
	}

	for _, dir := range packageDirs(t, root) {
		rel := relSlash(t, root, dir)
		pkg, ok := loadPackage(t, dir)
		if !ok {
			continue
		}
		insideCommand := rel == "internal/command" || strings.HasPrefix(rel, "internal/command/")
		imports := packageImports(pkg)

		if countFunc(t, dir, allGoFiles(pkg), "NewCommandWith") > 0 {
			t.Errorf("%s: NewCommandWith is forbidden; NewCommand takes its dependencies as parameters", rel)
		}
		if imports["github.com/spf13/cobra"] && !insideCommand && rel != "." {
			t.Errorf("%s: cobra is imported outside internal/command", rel)
		}
		for imp := range imports {
			if strings.HasPrefix(imp, "github.com/dxinli/kratos-kit/internal/command/") && !insideCommand && rel != "." {
				t.Errorf("%s: imports command package %s from outside the command namespace", rel, imp)
			}
		}

		if !insideCommand || rel == "internal/command" || hasInternalSegment(rel) || isFixture(rel) || !hasGoFiles(pkg) {
			continue
		}
		if countFunc(t, dir, pkg.GoFiles, "NewCommand") != 1 {
			t.Errorf("%s: command package must export exactly one NewCommand", rel)
		}
	}
}

// packageDirs returns the root package directory and every directory below
// internal. Directories without Go files are filtered later by loadPackage.
func packageDirs(t *testing.T, root string) []string {
	t.Helper()
	dirs := []string{root}
	walkRoot := filepath.Join(root, "internal")
	err := filepath.WalkDir(walkRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			dirs = append(dirs, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", walkRoot, err)
	}
	return dirs
}

// loadPackage imports the directory with go/build. Directories with no Go
// files (fixtures, embedded data) are skipped.
func loadPackage(t *testing.T, dir string) (*build.Package, bool) {
	t.Helper()
	pkg, err := build.ImportDir(dir, 0)
	if err != nil {
		if _, ok := err.(*build.NoGoError); ok {
			return nil, false
		}
		t.Fatalf("load %s: %v", dir, err)
	}
	return pkg, true
}

// packageImports returns every import of the package, including test imports.
func packageImports(pkg *build.Package) map[string]bool {
	imports := make(map[string]bool)
	add := func(paths []string) {
		for _, path := range paths {
			imports[path] = true
		}
	}
	add(pkg.Imports)
	add(pkg.TestImports)
	add(pkg.XTestImports)
	return imports
}

// hasInternalSegment reports whether the path below internal/command contains
// Go's "internal" visibility segment.
func hasInternalSegment(rel string) bool {
	rest := strings.TrimPrefix(rel, "internal/command/")
	for _, segment := range strings.Split(rest, "/") {
		if segment == "internal" {
			return true
		}
	}
	return false
}

// isFixture reports whether the path is ignored by the go tool: testdata
// directories and directories whose name starts with "_" or ".".
func isFixture(rel string) bool {
	for _, segment := range strings.Split(rel, "/") {
		if segment == "testdata" || strings.HasPrefix(segment, "_") || strings.HasPrefix(segment, ".") {
			return true
		}
	}
	return false
}

func hasGoFiles(pkg *build.Package) bool {
	return len(pkg.GoFiles) > 0
}

// allGoFiles returns every Go file of the package, including tests.
func allGoFiles(pkg *build.Package) []string {
	files := append([]string{}, pkg.GoFiles...)
	files = append(files, pkg.TestGoFiles...)
	files = append(files, pkg.XTestGoFiles...)
	return files
}

// countFunc counts top-level functions with the given name across files.
func countFunc(t *testing.T, dir string, files []string, name string) int {
	t.Helper()
	count := 0
	tokens := token.NewFileSet()
	for _, file := range files {
		parsed, err := parser.ParseFile(tokens, filepath.Join(dir, file), nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", file, err)
		}
		for _, decl := range parsed.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && fn.Recv == nil && fn.Name.Name == name {
				count++
			}
		}
	}
	return count
}

func relSlash(t *testing.T, root, dir string) string {
	t.Helper()
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		t.Fatalf("relative path of %s: %v", dir, err)
	}
	return filepath.ToSlash(rel)
}
