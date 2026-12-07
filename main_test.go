package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRootRegistersNewCommand(t *testing.T) {
	root := newRootCmd(&bytes.Buffer{}, &bytes.Buffer{})
	for _, cmd := range root.Commands() {
		if cmd.Name() == "new" {
			return
		}
	}
	t.Fatalf("new command is not registered on the root command")
}

func TestExecuteHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := execute([]string{"--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("execute --help exit code = %d, want 0; stderr:\n%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "new") {
		t.Errorf("help output does not list new:\n%s", stdout.String())
	}
}

func TestExecuteNewHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := execute([]string{"new", "--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("execute new --help exit code = %d, want 0; stderr:\n%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "--layout") {
		t.Errorf("new help output does not list --layout:\n%s", stdout.String())
	}
}

func TestExecuteUnknownCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := execute([]string{"nope"}, &stdout, &stderr); code != 1 {
		t.Fatalf("execute nope exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "Error:") {
		t.Errorf("stderr does not contain the error line:\n%s", stderr.String())
	}
}
