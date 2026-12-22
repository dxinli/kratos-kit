// Package docs owns the managed documentation output contract shared by
// blueprint planning, project creation and docs rendering. The path list is
// the single source of truth for which files kit renders.
package docs

import (
	"slices"

	"github.com/dxinli/kratos-kit/internal/rulepack"
)

// managedBase is the fixed managed output set from docs-render.md, excluding
// the active capability rule pack files that depend on the project.
var managedBase = []string{
	"AGENTS.md",
	"CLAUDE.md",
	"GLOSSARY.md",
	"README.md",
	"docs/adr/README.md",
	"docs/adr/_template.md",
	"docs/agents/rules/adr.md",
	"docs/agents/rules/coding.md",
	"docs/agents/rules/engineering.md",
	"docs/spec/README.md",
	"docs/spec/architecture.md",
	"docs/spec/project-management.md",
}

// ManagedPaths returns the deterministic, sorted list of managed render
// outputs for the given active capability rule packs.
func ManagedPaths(packs []string) []string {
	active := rulepack.Sort(packs)
	paths := make([]string, 0, len(managedBase)+len(active))
	paths = append(paths, managedBase...)
	for _, pack := range active {
		paths = append(paths, "docs/agents/rules/packs/"+pack+".md")
	}
	slices.Sort(paths)
	return paths
}
