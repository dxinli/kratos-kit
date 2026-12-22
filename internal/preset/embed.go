package preset

import (
	"embed"
	"fmt"
	"io/fs"
	"slices"
)

//go:embed all:builtin/**
var embeddedBuiltin embed.FS

// builtinFS is the filesystem the builtin presets are read from; tests can
// replace it to exercise embedded preset assets without touching the embed.
var builtinFS fs.FS = embeddedBuiltin

// builtinNames returns the embedded builtin preset directory names, sorted.
func builtinNames() ([]string, error) {
	entries, err := fs.ReadDir(builtinFS, "builtin")
	if err != nil {
		return nil, fmt.Errorf("read builtin presets: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	slices.Sort(names)
	return names, nil
}

func builtinExists(name string) bool {
	info, err := fs.Stat(builtinFS, "builtin/"+name+"/preset.toml")
	return err == nil && !info.IsDir()
}

func builtinSubFS(name string) (fs.FS, error) {
	return fs.Sub(builtinFS, "builtin/"+name)
}
