package new

import (
	"path"

	"github.com/dxinli/kratos-kit/internal/gomod"
)

// readGoVersion reads the major.minor Go version the project's go.mod
// declares, for the Dockerfile build stage.
func readGoVersion(root string) (string, error) {
	version, err := gomod.GoVersion(root)
	if err != nil {
		return "", err
	}
	// Docker tags carry major.minor only (golang:1.27), not a patch level.
	return majorMinor(version), nil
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
