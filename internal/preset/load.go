package preset

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/gitsource"
	"github.com/dxinli/kratos-kit/internal/rulepack"
)

const maxExtendsDepth = 8

type presetDir struct {
	identity     string
	fsys         fs.FS
	osRoot       string
	embedBase    string
	fileLabel    string
	expectedName string
}

func (d *presetDir) fileDisplay() string { return d.fileLabel }

type loader struct {
	rootRef  string
	catalog  component.Catalog
	cleanups []func() error
}

// ListBuiltins resolves the embedded builtin presets sorted by name.
func ListBuiltins(catalog component.Catalog) ([]Result, error) {
	names, err := builtinNames()
	if err != nil {
		e := newError("invalid_preset", "list builtin presets")
		e.add("", "", "builtin_unavailable", "%v", err)
		return nil, e
	}
	results := make([]Result, 0, len(names))
	for _, name := range names {
		res, err := Resolve(name, "", catalog)
		if err != nil {
			return nil, err
		}
		results = append(results, *res)
	}
	return results, nil
}

// Resolve loads, validates and merges a preset reference. A git URL source is
// cloned into a temporary directory; callers must call Close on the result.
func Resolve(ref, refPin string, catalog component.Catalog) (*Result, error) {
	if ref == "" {
		e := newError("invalid_preset", "preset reference is required")
		e.add("", "ref", "invalid_reference", "preset reference must not be empty")
		return nil, e
	}
	if refPin != "" && !gitsource.LooksLikeURL(ref) {
		e := newError("invalid_preset", "invalid preset %q", ref)
		e.add("", "preset-ref", "ref_not_allowed", "--preset-ref is only valid for git URL presets; %q is not a git URL", ref)
		return nil, e
	}
	l := &loader{rootRef: ref, catalog: catalog}
	dir, source, err := l.resolveRoot(ref, refPin)
	if err != nil {
		l.cleanup()
		return nil, err
	}
	merged, err := l.loadResolved(dir, 0, map[string]bool{})
	if err != nil {
		l.cleanup()
		return nil, err
	}
	apps := resolveApps(merged.apps, merged.profiles)
	def := Definition{
		Name:            merged.name,
		Description:     merged.description,
		Extends:         merged.extends,
		Profiles:        merged.profiles,
		Apps:            apps,
		ExtraPacks:      merged.extraPacks,
		Policies:        merged.policies,
		DocTemplate:     merged.docTemplate,
		DocTemplatePath: merged.docTemplatePath,
	}
	packs, err := derivePacks(def, catalog)
	if err != nil {
		l.cleanup()
		e := newError("invalid_preset", "invalid preset %q", ref)
		e.add("", "packs", "unknown_rule_pack", "%v", err)
		return nil, e
	}
	chain := merged.extendsChain
	if chain == nil {
		chain = []string{}
	}
	return &Result{
		Definition:   def,
		Source:       source,
		ExtendsChain: chain,
		Packs:        packs,
		cleanups:     l.cleanups,
	}, nil
}

func (l *loader) cleanup() {
	for _, cleanup := range slices.Backward(l.cleanups) {
		_ = cleanup()
	}
	l.cleanups = nil
}

func isBuiltinRef(ref string) bool {
	return ref != "" && !strings.ContainsAny(ref, `/\`) && !strings.HasPrefix(ref, ".") && !filepath.IsAbs(ref)
}

func (l *loader) resolveRoot(ref, refPin string) (*presetDir, Source, error) {
	if gitsource.LooksLikeURL(ref) {
		clone, err := gitsource.CloneRepo(gitsource.CloneOptions{
			URL:     ref,
			Ref:     refPin,
			Kind:    "preset",
			RefFlag: "--preset-ref",
		})
		if err != nil {
			e := newError("preset_not_found", "preset %q could not be loaded", ref)
			e.add("", "", "clone_failed", "%v", err)
			return nil, Source{}, e
		}
		l.cleanups = append(l.cleanups, clone.Cleanup)
		dir := &presetDir{
			identity:  "git:" + ref + "@" + refPin,
			fsys:      os.DirFS(clone.Root),
			osRoot:    clone.Root,
			fileLabel: filepath.Join(clone.Root, "preset.toml"),
		}
		return dir, Source{Kind: "git", Value: ref, Ref: refPin, Commit: clone.Commit}, nil
	}
	if isBuiltinRef(ref) {
		dir, err := l.builtinDir(ref, "", "ref")
		if err != nil {
			return nil, Source{}, err
		}
		return dir, Source{Kind: "builtin", Value: ref}, nil
	}
	abs, err := filepath.Abs(ref)
	if err != nil {
		e := newError("preset_not_found", "preset %q not found", ref)
		e.add("", "", "not_found", "invalid path %q: %v", ref, err)
		return nil, Source{}, e
	}
	info, err := os.Stat(abs)
	if err != nil {
		e := newError("preset_not_found", "preset %q not found", ref)
		e.add("", "", "not_found", "path %q: %v", ref, err)
		return nil, Source{}, e
	}
	if !info.IsDir() {
		e := newError("invalid_preset", "invalid preset %q", ref)
		e.add("", "", "not_a_directory", "path %q is not a directory", ref)
		return nil, Source{}, e
	}
	canonical := gitsource.CanonicalPath(abs)
	if err := requirePresetFile(canonical); err != nil {
		e := newError("preset_not_found", "preset %q not found", ref)
		e.add("", "", "not_found", "path %q: %v", ref, err)
		return nil, Source{}, e
	}
	dir := &presetDir{
		identity:  "path:" + canonical,
		fsys:      os.DirFS(canonical),
		osRoot:    canonical,
		fileLabel: filepath.Join(canonical, "preset.toml"),
	}
	return dir, Source{Kind: "path", Value: canonical}, nil
}

func requirePresetFile(dir string) error {
	info, err := os.Stat(filepath.Join(dir, "preset.toml"))
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("directory does not contain preset.toml")
		}
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("preset.toml is not a file")
	}
	return nil
}

func (l *loader) builtinDir(name, pathPrefix, sourceField string) (*presetDir, error) {
	if !builtinExists(name) {
		e := newError("preset_not_found", "preset %q not found", l.rootRef)
		e.add("", sourceField, "not_found", "unknown builtin preset %q", name)
		return nil, e
	}
	sub, err := builtinSubFS(name)
	if err != nil {
		e := newError("invalid_preset", "invalid preset %q", l.rootRef)
		e.add("builtin:"+name+"/preset.toml", "", "invalid_preset", "open builtin preset: %v", err)
		return nil, e
	}
	base := path.Join("builtin", name)
	if pathPrefix != "" {
		base = pathPrefix
	}
	return &presetDir{
		identity:     "builtin:" + base,
		fsys:         sub,
		embedBase:    base,
		fileLabel:    "builtin:" + base + "/preset.toml",
		expectedName: name,
	}, nil
}

type mergedPreset struct {
	name            string
	description     string
	extends         string
	docTemplateSet  bool
	docTemplate     string
	docTemplatePath string
	profiles        map[string]Profile
	extraPacks      []string
	policies        map[string]any
	apps            []appDraft
	extendsChain    []string
}

func (l *loader) loadResolved(dir *presetDir, depth int, stack map[string]bool) (*mergedPreset, error) {
	if depth > maxExtendsDepth {
		e := newError("invalid_preset", "invalid preset %q", l.rootRef)
		e.add(dir.fileDisplay(), "extends", "extends_depth", "inheritance depth exceeds maximum of %d", maxExtendsDepth)
		return nil, e
	}
	if stack[dir.identity] {
		e := newError("invalid_preset", "invalid preset %q", l.rootRef)
		e.add(dir.fileDisplay(), "extends", "extends_cycle", "inheritance cycle detected")
		return nil, e
	}
	stack[dir.identity] = true
	defer delete(stack, dir.identity)

	data, err := fs.ReadFile(dir.fsys, "preset.toml")
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			e := newError("preset_not_found", "preset %q not found", l.rootRef)
			e.add(dir.fileDisplay(), "", "not_found", "preset.toml not found")
			return nil, e
		}
		e := newError("invalid_preset", "invalid preset %q", l.rootRef)
		e.add(dir.fileDisplay(), "", "schema_invalid", "read preset.toml: %v", err)
		return nil, e
	}

	parsed, perr := parseLayer(data, dir, l.catalog, l.rootRef)
	if perr != nil {
		return nil, perr
	}
	if dir.expectedName != "" && parsed.name != dir.expectedName {
		e := newError("invalid_preset", "invalid preset %q", l.rootRef)
		e.add(dir.fileDisplay(), "name", "invalid_name", "builtin preset %q manifest name %q must match its directory", dir.expectedName, parsed.name)
		return nil, e
	}

	var parent *mergedPreset
	if parsed.extends != "" {
		parentDir, err := l.resolveParentDir(parsed.extends, dir)
		if err != nil {
			return nil, err
		}
		parent, err = l.loadResolved(parentDir, depth+1, stack)
		if err != nil {
			return nil, err
		}
	}

	merged := &mergedPreset{
		name:         parsed.name,
		description:  parsed.description,
		extends:      parsed.extends,
		profiles:     defaultProfiles(),
		extraPacks:   []string{},
		policies:     map[string]any{},
		apps:         []appDraft{},
		extendsChain: []string{},
	}
	if parent != nil {
		merged.profiles = cloneProfiles(parent.profiles)
		merged.extraPacks = slices.Clone(parent.extraPacks)
		merged.policies = clonePolicies(parent.policies)
		merged.apps = parent.apps
		merged.docTemplateSet = parent.docTemplateSet
		merged.docTemplate = parent.docTemplate
		merged.docTemplatePath = parent.docTemplatePath
		merged.extendsChain = append([]string{parent.name}, parent.extendsChain...)
	}
	for layer, override := range parsed.profiles {
		profile := merged.profiles[layer]
		if override.port != nil {
			profile.Port = *override.port
		}
		if override.components != nil {
			profile.Components = slices.Clone(*override.components)
		} else if profile.Components == nil {
			profile.Components = []string{}
		}
		merged.profiles[layer] = profile
	}
	allPacks := append(slices.Clone(merged.extraPacks), parsed.extraPacks...)
	merged.extraPacks = rulepack.Sort(allPacks)
	for key, value := range parsed.policies {
		if old, ok := merged.policies[key]; ok && policyKind(old) != policyKind(value) {
			e := newError("invalid_preset", "invalid preset %q", l.rootRef)
			e.add(dir.fileDisplay(), "policies."+key, "policy_type_mismatch", "policy %q type %s does not match parent type %s", key, policyKind(value), policyKind(old))
			return nil, e
		}
		merged.policies[key] = value
	}
	if len(parsed.apps) > 0 {
		merged.apps = parsed.apps
	}
	if parsed.docTemplateSet {
		merged.docTemplateSet = true
		merged.docTemplate = parsed.docTemplate
		merged.docTemplatePath = parsed.docTemplatePath
	}
	if merged.extraPacks == nil {
		merged.extraPacks = []string{}
	}
	return merged, nil
}

func (l *loader) resolveParentDir(extends string, current *presetDir) (*presetDir, error) {
	childFile := current.fileDisplay()
	if gitsource.LooksLikeURL(extends) {
		clone, err := gitsource.CloneRepo(gitsource.CloneOptions{
			URL:     extends,
			Kind:    "preset",
			RefFlag: "--preset-ref",
		})
		if err != nil {
			e := newError("preset_not_found", "preset %q: parent preset could not be loaded", l.rootRef)
			e.add(childFile, "extends", "extends_not_found", "extends %q: %v", extends, err)
			return nil, e
		}
		l.cleanups = append(l.cleanups, clone.Cleanup)
		return &presetDir{
			identity:  "git:" + extends + "@",
			fsys:      os.DirFS(clone.Root),
			osRoot:    clone.Root,
			fileLabel: filepath.Join(clone.Root, "preset.toml"),
		}, nil
	}
	if isBuiltinRef(extends) {
		if builtinExists(extends) {
			return l.builtinDir(extends, "", "extends")
		}
		if dir, ok := localParentCandidate(extends, current); ok {
			return dir, nil
		}
		return l.builtinDir(extends, "", "extends")
	}
	if filepath.IsAbs(extends) || strings.HasPrefix(extends, "/") || strings.HasPrefix(extends, "\\") {
		e := newError("invalid_preset", "invalid preset %q", l.rootRef)
		e.add(childFile, "extends", "path_escape", "extends %q must be relative to the preset directory", extends)
		return nil, e
	}
	if current.osRoot == "" {
		rel := path.Clean(strings.ReplaceAll(extends, "\\", "/"))
		if rel == ".." || strings.HasPrefix(rel, "../") || strings.HasPrefix(rel, "/") {
			e := newError("invalid_preset", "invalid preset %q", l.rootRef)
			e.add(childFile, "extends", "path_escape", "extends %q escapes the preset directory", extends)
			return nil, e
		}
		candidate := path.Join(current.embedBase, rel)
		sub, err := fs.Sub(builtinFS, candidate)
		if err != nil {
			return nil, l.parentNotFound(childFile, extends, err)
		}
		if _, err := fs.Stat(sub, "preset.toml"); err != nil {
			return nil, l.parentNotFound(childFile, extends, err)
		}
		return &presetDir{
			identity:  "embedded:" + candidate,
			fsys:      sub,
			embedBase: candidate,
			fileLabel: "builtin:" + candidate + "/preset.toml",
		}, nil
	}
	candidate := filepath.Join(current.osRoot, filepath.FromSlash(extends))
	if !pathWithin(current.osRoot, candidate) {
		e := newError("invalid_preset", "invalid preset %q", l.rootRef)
		e.add(childFile, "extends", "path_escape", "extends %q escapes the preset directory", extends)
		return nil, e
	}
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return nil, l.parentNotFound(childFile, extends, err)
	}
	if !pathWithin(current.osRoot, resolved) {
		e := newError("invalid_preset", "invalid preset %q", l.rootRef)
		e.add(childFile, "extends", "path_escape", "extends %q escapes the preset directory", extends)
		return nil, e
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return nil, l.parentNotFound(childFile, extends, err)
	}
	if !info.IsDir() {
		return nil, l.parentNotFound(childFile, extends, fmt.Errorf("not a directory"))
	}
	if err := requirePresetFile(resolved); err != nil {
		return nil, l.parentNotFound(childFile, extends, err)
	}
	return &presetDir{
		identity:  "path:" + resolved,
		fsys:      os.DirFS(resolved),
		osRoot:    resolved,
		fileLabel: filepath.Join(resolved, "preset.toml"),
	}, nil
}

// localParentCandidate resolves a preset-relative local parent directory that
// happens to look like a builtin name (for example extends = "base"). Builtin
// names take precedence; this fallback only serves a nested preset directory
// that actually exists inside current.
func localParentCandidate(extends string, current *presetDir) (*presetDir, bool) {
	if !isBuiltinRef(extends) {
		return nil, false
	}
	if current.osRoot == "" {
		candidate := path.Join(current.embedBase, extends)
		sub, err := fs.Sub(builtinFS, candidate)
		if err != nil {
			return nil, false
		}
		info, err := fs.Stat(sub, "preset.toml")
		if err != nil || info.IsDir() {
			return nil, false
		}
		return &presetDir{
			identity:  "embedded:" + candidate,
			fsys:      sub,
			embedBase: candidate,
			fileLabel: "builtin:" + candidate + "/preset.toml",
		}, true
	}
	candidate := filepath.Join(current.osRoot, extends)
	if !pathWithin(current.osRoot, candidate) {
		return nil, false
	}
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil || !pathWithin(current.osRoot, resolved) {
		return nil, false
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() || requirePresetFile(resolved) != nil {
		return nil, false
	}
	return &presetDir{
		identity:  "path:" + resolved,
		fsys:      os.DirFS(resolved),
		osRoot:    resolved,
		fileLabel: filepath.Join(resolved, "preset.toml"),
	}, true
}

func (l *loader) parentNotFound(childFile, extends string, err error) *Error {
	e := newError("preset_not_found", "preset %q: parent preset %q not found", l.rootRef, extends)
	e.add(childFile, "extends", "extends_not_found", "extends %q: %v", extends, err)
	return e
}

func resolveApps(drafts []appDraft, profiles map[string]Profile) []App {
	out := make([]App, 0, len(drafts))
	for _, draft := range drafts {
		profile := profiles[draft.layer]
		if profile.Port == 0 {
			profile = defaultProfile(draft.layer)
		}
		port := profile.Port
		if draft.port != nil {
			port = *draft.port
		}
		components := slices.Clone(profile.Components)
		if draft.components != nil {
			components = slices.Clone(*draft.components)
		}
		if components == nil {
			components = []string{}
		}
		deps := slices.Clone(draft.dependsOn)
		if deps == nil {
			deps = []string{}
		}
		out = append(out, App{
			Name:           draft.name,
			Layer:          draft.layer,
			Port:           port,
			Components:     components,
			DependsOn:      deps,
			Responsibility: draft.responsibility,
		})
	}
	return out
}

func derivePacks(def Definition, catalog component.Catalog) ([]string, error) {
	var componentPacks []string
	seen := make(map[string]bool)
	addComponent := func(name string) error {
		if seen[name] {
			return nil
		}
		seen[name] = true
		if catalog == nil {
			return fmt.Errorf("component catalog is unavailable")
		}
		m, err := catalog.Manifest(name)
		if err != nil {
			return fmt.Errorf("load component %q: %v", name, err)
		}
		componentPacks = append(componentPacks, m.RulePacks...)
		return nil
	}
	layers := make([]string, 0, len(validLayers))
	for _, layer := range validLayers {
		profile := def.Profiles[layer]
		if len(profile.Components) == 0 {
			continue
		}
		layers = append(layers, layer)
		for _, comp := range profile.Components {
			if err := addComponent(comp); err != nil {
				return nil, err
			}
		}
	}
	for _, app := range def.Apps {
		layers = append(layers, app.Layer)
		for _, comp := range app.Components {
			if err := addComponent(comp); err != nil {
				return nil, err
			}
		}
	}
	return rulepack.Derive(componentPacks, layers, def.ExtraPacks)
}
