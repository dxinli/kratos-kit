package gomod

import (
	"os"
	"path/filepath"
	"testing"
)

func writeMod(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "go.mod")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	return path
}

func TestReadParsesModulePath(t *testing.T) {
	path := writeMod(t, "module example.com/demo\n\ngo 1.27.4\n")

	file, err := Read(path)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if got := ModulePath(file); got != "example.com/demo" {
		t.Errorf("ModulePath = %q, want example.com/demo", got)
	}
}

func TestReadMissingFileReturnsNotExist(t *testing.T) {
	_, err := Read(filepath.Join(t.TempDir(), "go.mod"))
	if err == nil {
		t.Fatal("Read succeeded, want error")
	}
	if !os.IsNotExist(err) {
		t.Errorf("error = %v, want os.IsNotExist", err)
	}
}

func TestReadMalformedReturnsParseError(t *testing.T) {
	path := writeMod(t, "module \"unterminated\n")

	_, err := Read(path)
	if err == nil {
		t.Fatal("Read succeeded, want parse error")
	}
	if os.IsNotExist(err) {
		t.Errorf("error = %v, want a parse error, not a missing-file error", err)
	}
}

func TestParse(t *testing.T) {
	file, err := Parse("go.mod", []byte("module example.com/demo\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := ModulePath(file); got != "example.com/demo" {
		t.Errorf("ModulePath = %q, want example.com/demo", got)
	}
}

func TestModulePathWithoutModuleDirective(t *testing.T) {
	file, err := Parse("go.mod", []byte("go 1.27.4\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := ModulePath(file); got != "" {
		t.Errorf("ModulePath = %q, want empty", got)
	}
}

func TestModulePathNilFile(t *testing.T) {
	if got := ModulePath(nil); got != "" {
		t.Errorf("ModulePath(nil) = %q, want empty", got)
	}
}

func TestHasTool(t *testing.T) {
	file, err := Parse("go.mod", []byte("module example.com/demo\n\ngo 1.27.4\n\ntool github.com/google/wire/cmd/wire\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !HasTool(file, "github.com/google/wire/cmd/wire") {
		t.Error("HasTool(wire) = false, want true")
	}
	if HasTool(file, "github.com/google/wire/cmd/unused") {
		t.Error("HasTool(unused) = true, want false")
	}
}

func TestHasToolNilFile(t *testing.T) {
	if HasTool(nil, "github.com/google/wire/cmd/wire") {
		t.Error("HasTool(nil) = true, want false")
	}
}
