// Package gomod reads and queries Go module files.
package gomod

import (
	"os"

	"golang.org/x/mod/modfile"
)

// Read reads and parses the go.mod file at path. A missing or unreadable file
// returns the underlying os error (so callers can test os.IsNotExist); a
// malformed file returns the modfile parse error.
func Read(path string) (*modfile.File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(path, data)
}

// Parse parses go.mod content. name labels any parse error.
func Parse(name string, data []byte) (*modfile.File, error) {
	return modfile.Parse(name, data, nil)
}

// ModulePath returns the module directive's path, or "" when the file has no
// module directive.
func ModulePath(file *modfile.File) string {
	if file == nil || file.Module == nil {
		return ""
	}
	return file.Module.Mod.Path
}

// HasTool reports whether the go.mod declares path in a tool directive.
func HasTool(file *modfile.File, path string) bool {
	if file == nil {
		return false
	}
	for _, tool := range file.Tool {
		if tool.Path == path {
			return true
		}
	}
	return false
}
