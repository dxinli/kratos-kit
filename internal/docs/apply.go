package docs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/preset"
	"github.com/dxinli/kratos-kit/internal/rulepack"
	"github.com/dxinli/kratos-kit/internal/snapshot"
)

// DerivePacks computes the active capability packs from the authoritative
// metadata (installed components and app layers) plus the resolved preset's
// explicit extra packs.
func DerivePacks(apps []meta.App, presetResult *preset.Result, catalog component.Catalog) ([]string, error) {
	var componentPacks []string
	var layers []string
	seenComponents := map[string]bool{}
	for _, app := range apps {
		layers = append(layers, app.Layer)
		for _, comp := range app.Components {
			if seenComponents[comp.Name] {
				continue
			}
			seenComponents[comp.Name] = true
			if catalog == nil {
				return nil, fmt.Errorf("component catalog is unavailable")
			}
			manifest, err := catalog.Manifest(comp.Name)
			if err != nil {
				return nil, fmt.Errorf("load component %q: %w", comp.Name, err)
			}
			componentPacks = append(componentPacks, manifest.RulePacks...)
		}
	}
	var extra []string
	if presetResult != nil {
		extra = presetResult.ExtraPacks
	}
	packs, err := rulepack.Derive(componentPacks, layers, extra)
	if err != nil {
		return nil, err
	}
	if packs == nil {
		packs = []string{}
	}
	return packs, nil
}

// WriteFiles writes the given files and removes the given paths atomically:
// the docs tree and every affected managed file are snapshotted first and
// restored if any write or removal fails. Skip-existing files are simply not
// included by the caller.
func WriteFiles(root string, files []FileWrite, remove []string) error {
	if len(files) == 0 && len(remove) == 0 {
		return nil
	}
	affected := make([]string, 0, len(files)+len(remove))
	for _, file := range files {
		affected = append(affected, file.Path)
	}
	affected = append(affected, remove...)
	snap := snapshot.Take(root, []string{"docs"}, affected)
	fail := func(err error) error {
		if restoreErr := snap.Restore(); restoreErr != nil {
			return fmt.Errorf("%w (rollback failed: %v)", err, restoreErr)
		}
		return err
	}
	for _, file := range files {
		full := filepath.Join(root, filepath.FromSlash(file.Path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return fail(fmt.Errorf("create directory for %s: %w", file.Path, err))
		}
		if err := os.WriteFile(full, file.Content, 0o644); err != nil {
			return fail(fmt.Errorf("write %s: %w", file.Path, err))
		}
	}
	for _, rel := range remove {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.Remove(full); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fail(fmt.Errorf("remove %s: %w", rel, err))
		}
	}
	return nil
}

// SortPaths returns paths in deterministic sorted order.
func SortPaths(paths []string) []string {
	out := slices.Clone(paths)
	slices.Sort(out)
	return out
}

// NormalizeContent converts CRLF/CR to LF and guarantees one trailing newline.
func NormalizeContent(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	value = strings.TrimRight(value, "\n")
	if value == "" {
		return "\n"
	}
	return value + "\n"
}
