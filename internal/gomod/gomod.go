// Package gomod reads and queries Go module files.
package gomod

import (
	"fmt"
	"os"
	"path/filepath"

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

// FindProjectRoot walks up from start until it finds the nearest directory
// containing a go.mod file; that directory is the project root.
func FindProjectRoot(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", fmt.Errorf("resolve working directory %q: %v", start, err)
	}
	for {
		info, err := os.Stat(filepath.Join(dir, "go.mod"))
		switch {
		case err == nil && !info.IsDir():
			return dir, nil
		case err != nil && !os.IsNotExist(err):
			return "", fmt.Errorf("check %s: %v", filepath.Join(dir, "go.mod"), err)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no go.mod found in %s or any parent directory", start)
		}
		dir = parent
	}
}

// Module reads the module path from the go.mod at root, wrapping a missing
// file so the caller reports the path it tried to read.
func Module(root string) (string, error) {
	path := filepath.Join(root, "go.mod")
	file, err := Read(path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	if modulePath := ModulePath(file); modulePath != "" {
		return modulePath, nil
	}
	return "", fmt.Errorf("%s has no module directive", path)
}

// GoVersion reads the go directive's version from the go.mod at root,
// returning the version exactly as declared (for example 1.27.4).
func GoVersion(root string) (string, error) {
	path := filepath.Join(root, "go.mod")
	file, err := Read(path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	if file.Go == nil || file.Go.Version == "" {
		return "", fmt.Errorf("%s declares no go version; the Dockerfile build stage needs one", path)
	}
	return file.Go.Version, nil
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

// HasRequire reports whether the go.mod requires path.
func HasRequire(file *modfile.File, path string) bool {
	if file == nil {
		return false
	}
	for _, require := range file.Require {
		if require.Mod.Path == path {
			return true
		}
	}
	return false
}

// RequireVersion returns the version go.mod records for path, or "" when the
// module is not required.
func RequireVersion(file *modfile.File, path string) string {
	if file == nil {
		return ""
	}
	for _, require := range file.Require {
		if require.Mod.Path == path {
			return require.Mod.Version
		}
	}
	return ""
}
