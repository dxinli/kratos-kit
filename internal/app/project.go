package app

import (
	"fmt"
	"os"
	"path"
	"path/filepath"

	"github.com/dxinli/kratos-kit/internal/gomod"
)

// findProjectRoot walks up from start until it finds the nearest directory
// containing a go.mod file. The project root is that directory.
func findProjectRoot(start string) (string, error) {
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

// readModule reads the module path from the go.mod at root.
func readModule(root string) (string, error) {
	gomodPath := filepath.Join(root, "go.mod")
	data, err := os.ReadFile(gomodPath)
	if err != nil {
		return "", fmt.Errorf("read %s: %v", gomodPath, err)
	}
	file, err := gomod.Parse(gomodPath, data)
	if err != nil {
		return "", fmt.Errorf("parse %s: %v", gomodPath, err)
	}
	modulePath := gomod.ModulePath(file)
	if modulePath == "" {
		return "", fmt.Errorf("%s has no module directive", gomodPath)
	}
	return modulePath, nil
}

// moduleImagePrefix returns the last path segment of a module path, used as the
// default container image prefix.
func moduleImagePrefix(modulePath string) string {
	return path.Base(modulePath)
}

// checkAvailable fails when any output root for the application already exists.
// Application names are globally unique: app/<layer>/<name>, api/<name>, and the
// Compose fragment must all be free, regardless of layer.
func checkAvailable(root, name string) error {
	for _, rel := range appOutputRoots(name) {
		target := filepath.Join(root, filepath.FromSlash(rel))
		_, err := os.Lstat(target)
		switch {
		case err == nil:
			return fmt.Errorf("app %q already exists: %s exists; application names must be globally unique", name, rel)
		case !os.IsNotExist(err):
			return fmt.Errorf("check %s: %v", rel, err)
		}
	}
	return nil
}

// appOutputRoots lists every path that must be absent before generating name.
func appOutputRoots(name string) []string {
	service := newAppPaths(layerService, name)
	other := newAppPaths(layerInterface, name)
	return []string{
		service.appDir(),
		other.appDir(),
		service.apiDir(),
		service.composeFile(),
	}
}
