package app

import (
	"fmt"
	"os"
	"path"
	"path/filepath"

	"github.com/dxinli/kratos-kit/internal/gomod"
)

// findProjectRoot walks up from start to the nearest directory containing a
// go.mod; that directory is the project root.
func findProjectRoot(start string) (string, error) {
	return gomod.FindProjectRoot(start)
}

// readModule reads the module path from the go.mod at root.
func readModule(root string) (string, error) {
	return gomod.Module(root)
}

// readGoVersion reads the major.minor Go version the project's go.mod
// declares, for the Dockerfile build stage.
func readGoVersion(root string) (string, error) {
	gomodPath := filepath.Join(root, "go.mod")
	data, err := os.ReadFile(gomodPath)
	if err != nil {
		return "", fmt.Errorf("read %s: %v", gomodPath, err)
	}
	file, err := gomod.Parse(gomodPath, data)
	if err != nil {
		return "", fmt.Errorf("parse %s: %v", gomodPath, err)
	}
	if file.Go == nil || file.Go.Version == "" {
		return "", fmt.Errorf("%s declares no go version; the Dockerfile build stage needs one", gomodPath)
	}
	// Docker tags carry major.minor only (golang:1.27), not a patch level.
	return majorMinor(file.Go.Version), nil
}

// majorMinor trims a go directive version to its major.minor prefix.
func majorMinor(version string) string {
	for i := 0; i < len(version); i++ {
		if version[i] == '.' {
			return version[:i+3]
		}
	}
	return version
}

// moduleImagePrefix returns the last path segment of a module path, used as the
// default container image prefix.
func moduleImagePrefix(modulePath string) string {
	return path.Base(modulePath)
}

// checkAvailable fails when any output root for the application already exists.
// Application names are globally unique: app/<layer>/<name>, api/<name>, the
// Compose fragment and the Dockerfile must all be free, regardless of layer.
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
		service.dockerFile(),
	}
}
