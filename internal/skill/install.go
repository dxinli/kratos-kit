package skill

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/snapshot"
)

// Deterministic install actions reported in plans and results.
const (
	ActionCreate    = "create"
	ActionUpdate    = "update"
	ActionRemove    = "remove"
	ActionUnchanged = "unchanged"
)

// Options configures one non-interactive skill installation.
type Options struct {
	Scope  string
	Agent  string
	Dir    string
	Force  bool
	DryRun bool
}

// Root describes one agent installation root and its manifest path.
type Root struct {
	Agent    string `json:"agent"`
	Root     string `json:"root"`
	Manifest string `json:"manifest"`
}

// FileAction is one deterministic file action. Path is relative to the scope
// root (the workspace root or $HOME) using slash separators.
type FileAction struct {
	Agent  string `json:"agent"`
	Path   string `json:"path"`
	Action string `json:"action"`
}

// Result is the stable success object of skills install.
type Result struct {
	OK       bool         `json:"ok"`
	Scope    string       `json:"scope"`
	Agent    string       `json:"agent"`
	Roots    []Root       `json:"roots"`
	Files    []FileAction `json:"files"`
	Manifest []string     `json:"manifest"`
}

type plannedAction struct {
	path    string
	action  string
	content []byte
}

type agentPlan struct {
	agent           string
	agentDir        string
	manifestPath    string
	actions         []plannedAction
	manifest        Manifest
	manifestBytes   []byte
	manifestChanged bool
}

// Install plans and (unless DryRun) atomically applies the skill assets for
// the requested scope and agent. It never touches project metadata, docs or
// AGENTS.md; only files under the selected .claude/.agents roots.
func Install(opts Options) (*Result, error) {
	if opts.Scope == "" {
		opts.Scope = ScopeWorkspace
	}
	if opts.Agent == "" {
		opts.Agent = AgentAll
	}
	if err := validateScope(opts.Scope); err != nil {
		return nil, err
	}
	agents, err := selectedAgents(opts.Agent)
	if err != nil {
		return nil, err
	}
	root, err := resolveScopeRoot(opts.Scope, opts.Dir)
	if err != nil {
		return nil, err
	}
	assets, err := Assets()
	if err != nil {
		return nil, Fail("install_failed", "%v", err)
	}

	plans := make([]*agentPlan, 0, len(agents))
	var conflicts []Detail
	for _, agent := range agents {
		plan, agentConflicts, err := planAgent(root, agent, assets, opts.Force)
		if err != nil {
			return nil, err
		}
		plans = append(plans, plan)
		conflicts = append(conflicts, agentConflicts...)
	}
	if len(conflicts) > 0 {
		slices.SortFunc(conflicts, func(a, b Detail) int {
			return strings.Compare(a.Path, b.Path)
		})
		details := conflicts
		paths := make([]string, 0, len(details))
		for _, detail := range details {
			paths = append(paths, detail.Path)
		}
		return nil, &Error{
			Code:    "install_conflict",
			Message: fmt.Sprintf("target files already exist and are not managed by kratos-kit: %s; review them or rerun with --force to claim and overwrite them", strings.Join(paths, ", ")),
			Details: details,
		}
	}

	result := buildResult(opts, plans)
	if opts.DryRun {
		return result, nil
	}

	needsWrite := false
	dirNames := make([]string, 0, len(plans))
	for _, plan := range plans {
		dirNames = append(dirNames, "."+plan.agent)
		if plan.manifestChanged {
			needsWrite = true
		}
		for _, action := range plan.actions {
			if action.action != ActionUnchanged {
				needsWrite = true
			}
		}
	}
	if !needsWrite {
		return result, nil
	}

	// Snapshot both agent roots (including manifests and any user files in
	// the same directories) so a partial failure restores the previous tree.
	snap := snapshot.Take(root, dirNames, nil)
	failRestore := func(format string, args ...any) error {
		base := Fail("install_failed", format, args...)
		if restoreErr := snap.Restore(); restoreErr != nil {
			base.Message = fmt.Sprintf("%s (rollback failed: %v)", base.Message, restoreErr)
		}
		return base
	}

	// Write all files first, then remove stale files, and finally write the
	// manifests last so a failed run never records files it did not finish.
	for _, plan := range plans {
		for _, action := range plan.actions {
			if action.action != ActionCreate && action.action != ActionUpdate {
				continue
			}
			full := filepath.Join(plan.agentDir, filepath.FromSlash(action.path))
			if err := writeAtomic(full, action.content, 0o644); err != nil {
				return nil, failRestore("write skill asset %s: %v", displayPath(root, full), err)
			}
		}
	}
	for _, plan := range plans {
		for _, action := range plan.actions {
			if action.action != ActionRemove {
				continue
			}
			full := filepath.Join(plan.agentDir, filepath.FromSlash(action.path))
			if err := os.Remove(full); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, failRestore("remove stale skill asset %s: %v", displayPath(root, full), err)
			}
		}
	}
	for _, plan := range plans {
		if !plan.manifestChanged {
			continue
		}
		if err := os.MkdirAll(plan.agentDir, 0o755); err != nil {
			return nil, failRestore("create skill root %s: %v", displayPath(root, plan.agentDir), err)
		}
		if err := writeAtomic(plan.manifestPath, plan.manifestBytes, 0o644); err != nil {
			return nil, failRestore("write skill manifest %s: %v", displayPath(root, plan.manifestPath), err)
		}
	}
	return result, nil
}

func validateScope(scope string) error {
	switch scope {
	case ScopeGlobal, ScopeWorkspace:
		return nil
	default:
		return Fail("invalid_scope", "invalid --scope %q: must be global or workspace", scope)
	}
}

func resolveScopeRoot(scope, dir string) (string, error) {
	switch scope {
	case ScopeGlobal:
		if dir != "" {
			return "", Fail("invalid_input", "--dir is only valid with --scope workspace")
		}
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return "", Fail("home_unavailable", "resolve user home directory for --scope global: %v", err)
		}
		abs, err := filepath.Abs(home)
		if err != nil {
			return "", Fail("home_unavailable", "resolve user home directory %q: %v", home, err)
		}
		info, err := os.Stat(abs)
		if err != nil {
			return "", Fail("home_unavailable", "home directory %s is not accessible: %v", abs, err)
		}
		if !info.IsDir() {
			return "", Fail("home_unavailable", "home directory %s is not a directory", abs)
		}
		return abs, nil
	case ScopeWorkspace:
		if dir != "" {
			abs, err := filepath.Abs(dir)
			if err != nil {
				return "", Fail("invalid_input", "resolve workspace --dir %q: %v", dir, err)
			}
			info, err := os.Stat(abs)
			if err != nil {
				return "", Fail("invalid_input", "workspace --dir %s is not accessible: %v", dir, err)
			}
			if !info.IsDir() {
				return "", Fail("invalid_input", "workspace --dir %s is not a directory", dir)
			}
			return abs, nil
		}
		cwd, err := os.Getwd()
		if err != nil {
			return "", Fail("invalid_input", "resolve working directory: %v", err)
		}
		root, ok := findWorkspaceRoot(cwd)
		if !ok {
			return "", Fail("project_root_not_found", "no kratos-kit project root (%s or go.mod) found in %s or any parent directory; run inside a project, pass --dir <workspace-root>, or use --scope global", meta.FileName, cwd)
		}
		return root, nil
	default:
		return "", Fail("invalid_scope", "invalid --scope %q: must be global or workspace", scope)
	}
}

func findWorkspaceRoot(start string) (string, bool) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", false
	}
	for {
		for _, name := range []string{meta.FileName, "go.mod"} {
			if info, err := os.Stat(filepath.Join(dir, name)); err == nil && !info.IsDir() {
				return dir, true
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

func planAgent(root, agent string, assets []Asset, force bool) (*agentPlan, []Detail, error) {
	agentDir := filepath.Join(root, "."+agent)
	manifestPath := filepath.Join(agentDir, ManifestName)
	oldManifest, manifestExisted, oldBytes, err := loadManifest(manifestPath)
	if err != nil {
		return nil, nil, err
	}
	desiredAssets, err := assetsForAgent(agent, assets)
	if err != nil {
		return nil, nil, err
	}

	plan := &agentPlan{
		agent:        agent,
		agentDir:     agentDir,
		manifestPath: manifestPath,
		manifest:     Manifest{Schema: ManifestSchema, Files: map[string]string{}},
	}
	desiredSet := make(map[string]bool, len(desiredAssets))
	var conflicts []Detail

	for _, asset := range desiredAssets {
		desiredSet[asset.Path] = true
		plan.manifest.Files[asset.Path] = hashContent(asset.Content)
		full := filepath.Join(agentDir, filepath.FromSlash(asset.Path))
		display := displayPath(root, full)
		info, statErr := os.Lstat(full)
		if statErr != nil {
			if errors.Is(statErr, os.ErrNotExist) {
				plan.actions = append(plan.actions, plannedAction{path: asset.Path, action: ActionCreate, content: asset.Content})
				continue
			}
			return nil, nil, Fail("install_failed", "inspect target %s: %v", display, statErr)
		}
		owned := false
		if _, ok := oldManifest.Files[asset.Path]; ok {
			owned = true
		}
		if info.IsDir() {
			conflicts = append(conflicts, Detail{
				Path:    display,
				Code:    "install_conflict",
				Message: "target path is a directory; remove it manually before installing",
			})
			continue
		}
		if !owned && !force && info.Size() > 0 {
			conflicts = append(conflicts, Detail{
				Path:    display,
				Code:    "install_conflict",
				Message: "existing file is not managed by kratos-kit; rerun with --force to claim and overwrite it",
			})
			continue
		}
		existing, readErr := os.ReadFile(full)
		if readErr != nil {
			return nil, nil, Fail("install_failed", "read target %s: %v", display, readErr)
		}
		action := ActionUpdate
		if owned && bytes.Equal(existing, asset.Content) {
			action = ActionUnchanged
		}
		plan.actions = append(plan.actions, plannedAction{path: asset.Path, action: action, content: asset.Content})
	}

	// Manifest-recorded files removed from the embedded asset set are
	// removed on update; files absent from disk need no file action.
	stalePaths := make([]string, 0)
	for rel := range oldManifest.Files {
		if !desiredSet[rel] {
			stalePaths = append(stalePaths, rel)
		}
	}
	slices.Sort(stalePaths)
	for _, rel := range stalePaths {
		full := filepath.Join(agentDir, filepath.FromSlash(rel))
		display := displayPath(root, full)
		info, statErr := os.Lstat(full)
		if statErr != nil {
			if errors.Is(statErr, os.ErrNotExist) {
				continue
			}
			return nil, nil, Fail("install_failed", "inspect stale skill asset %s: %v", display, statErr)
		}
		if info.IsDir() {
			conflicts = append(conflicts, Detail{
				Path:    display,
				Code:    "install_conflict",
				Message: "manifest-recorded path is now a directory; remove it manually before reinstalling",
			})
			continue
		}
		plan.actions = append(plan.actions, plannedAction{path: rel, action: ActionRemove})
	}

	manifestBytes, err := encodeManifest(plan.manifest)
	if err != nil {
		return nil, nil, Fail("install_failed", "encode skill manifest: %v", err)
	}
	plan.manifestBytes = manifestBytes
	plan.manifestChanged = !manifestExisted || !bytes.Equal(oldBytes, manifestBytes)

	slices.SortFunc(plan.actions, func(a, b plannedAction) int {
		return strings.Compare(a.path, b.path)
	})
	return plan, conflicts, nil
}

func buildResult(opts Options, plans []*agentPlan) *Result {
	result := &Result{
		OK:       true,
		Scope:    opts.Scope,
		Agent:    opts.Agent,
		Roots:    make([]Root, 0, len(plans)),
		Files:    make([]FileAction, 0),
		Manifest: make([]string, 0, len(plans)),
	}
	for _, plan := range plans {
		result.Roots = append(result.Roots, Root{
			Agent:    plan.agent,
			Root:     plan.agentDir,
			Manifest: plan.manifestPath,
		})
		result.Manifest = append(result.Manifest, plan.manifestPath)
		for _, action := range plan.actions {
			result.Files = append(result.Files, FileAction{
				Agent:  plan.agent,
				Path:   path.Join("."+plan.agent, action.path),
				Action: action.action,
			})
		}
	}
	return result
}

func displayPath(root, full string) string {
	rel, err := filepath.Rel(root, full)
	if err != nil {
		return filepath.ToSlash(full)
	}
	return filepath.ToSlash(rel)
}

func writeAtomic(target string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kratos-kit-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, target); err != nil {
		return err
	}
	cleanup = false
	return nil
}
