// Package docs owns the managed documentation output contract shared by
// blueprint planning, project creation, docs rendering and docs checks. The
// path list is the single source of truth for which files kit renders.
package docs

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dxinli/kratos-kit/internal/rulepack"
)

// OwnershipHeader is the fixed first line of every managed render output from
// docs-render.md. It carries no timestamp or version.
const OwnershipHeader = "<!-- kratos-kit 生成文档：创建后归项目所有，可自由编辑；仅显式 `kratos-kit docs render --force` 会重新渲染。 -->"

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

// packAssetsAvailable is the hook for the capability rule pack assets.
// Ticket #74 adds internal/rulepack pack content and flips this to true;
// until then pack outputs are omitted so plans and writes never reference
// dangling files. ManagedPaths keeps its packs parameter so #74 can restore
// the pack paths without changing callers.
const packAssetsAvailable = false

// ManagedPaths returns the deterministic, sorted list of managed render
// outputs for the given active capability rule packs.
func ManagedPaths(packs []string) []string {
	active := rulepack.Sort(packs)
	paths := make([]string, 0, len(managedBase)+len(active))
	paths = append(paths, managedBase...)
	if packAssetsAvailable {
		for _, pack := range active {
			paths = append(paths, PackPath(pack))
		}
	}
	slices.Sort(paths)
	return paths
}

// PackPath returns the managed path of one capability rule pack.
func PackPath(pack string) string {
	return "docs/agents/rules/packs/" + pack + ".md"
}

// HasOwnershipHeader reports whether data starts with the exact ownership
// header line.
func HasOwnershipHeader(data []byte) bool {
	line, _, _ := strings.Cut(string(data), "\n")
	return strings.TrimSuffix(line, "\r") == OwnershipHeader
}

// StalePackFiles lists known capability rule pack files under
// docs/agents/rules/packs/ that belong to pack names not in active. Files for
// unknown pack names are never reported or removed.
func StalePackFiles(root string, active []string) ([]string, error) {
	dir := filepath.Join(root, "docs", "agents", "rules", "packs")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	activeSet := make(map[string]bool, len(active))
	for _, pack := range active {
		activeSet[pack] = true
	}
	var stale []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		pack := strings.TrimSuffix(entry.Name(), ".md")
		if !rulepack.Known(pack) || activeSet[pack] {
			continue
		}
		stale = append(stale, "docs/agents/rules/packs/"+entry.Name())
	}
	slices.Sort(stale)
	return stale, nil
}
