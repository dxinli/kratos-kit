package skill

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// Supported install scopes, agents and manifest constants.
const (
	ScopeGlobal    = "global"
	ScopeWorkspace = "workspace"

	AgentClaude = "claude"
	AgentAgents = "agents"
	AgentAll    = "all"

	// ManifestName is the kit-owned manifest file stored at the root of each
	// agent directory (.claude or .agents).
	ManifestName   = ".kratos-kit-manifest.json"
	ManifestSchema = 1

	// SkillDir is the install-relative directory of the init-project skill.
	SkillDir = "skills/init-project"
	// SkillFile is the install-relative path of SKILL.md.
	SkillFile = SkillDir + "/SKILL.md"
)

// Embedded assets keep the same install-relative tree they are installed as:
// skills/init-project/** under both agent roots, commands/init-project.md
// under .claude only.
//
//go:embed all:assets/**
var assetFS embed.FS

// Asset is one embedded skill file with its install-relative slash path.
type Asset struct {
	Path    string
	Content []byte
}

// Assets returns every embedded skill asset sorted by install-relative path.
func Assets() ([]Asset, error) {
	var assets []Asset
	err := fs.WalkDir(assetFS, "assets", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel := strings.TrimPrefix(p, "assets/")
		data, err := assetFS.ReadFile(p)
		if err != nil {
			return err
		}
		assets = append(assets, Asset{Path: rel, Content: data})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read embedded skill assets: %w", err)
	}
	slices.SortFunc(assets, func(a, b Asset) int {
		return strings.Compare(a.Path, b.Path)
	})
	return assets, nil
}

// ReadAsset returns one embedded asset by its install-relative path.
func ReadAsset(rel string) ([]byte, error) {
	if rel == "" || rel != path.Clean(rel) || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, "../") || rel == "." || rel == ".." {
		return nil, fmt.Errorf("invalid skill asset path %q", rel)
	}
	data, err := assetFS.ReadFile("assets/" + rel)
	if err != nil {
		return nil, fmt.Errorf("read skill asset %q: %w", rel, err)
	}
	return data, nil
}

// assetsForAgent filters the embedded assets for one agent target. Claude
// receives the whole tree (skill + slash command); generic agents receive only
// the portable skill tree.
func assetsForAgent(agent string, assets []Asset) ([]Asset, error) {
	switch agent {
	case AgentClaude:
		return assets, nil
	case AgentAgents:
		out := make([]Asset, 0, len(assets))
		for _, asset := range assets {
			if strings.HasPrefix(asset.Path, "skills/") {
				out = append(out, asset)
			}
		}
		return out, nil
	default:
		return nil, Fail("invalid_agent", "invalid --agent %q: must be claude, agents or all", agent)
	}
}

func selectedAgents(agent string) ([]string, error) {
	switch agent {
	case AgentClaude:
		return []string{AgentClaude}, nil
	case AgentAgents:
		return []string{AgentAgents}, nil
	case AgentAll:
		return []string{AgentClaude, AgentAgents}, nil
	default:
		return nil, Fail("invalid_agent", "invalid --agent %q: must be claude, agents or all", agent)
	}
}
