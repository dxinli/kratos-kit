package preset

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/naming"
	"github.com/dxinli/kratos-kit/internal/policy"
	"github.com/dxinli/kratos-kit/internal/rulepack"
)

var (
	validLayers     = []string{"service", "admin", "interface"}
	policyKeyRegexp = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z][a-z0-9_]*)+$`)
)

type rawManifest struct {
	Schema      int                   `toml:"schema"`
	Name        string                `toml:"name"`
	Description string                `toml:"description"`
	Extends     string                `toml:"extends"`
	DocTemplate *string               `toml:"doc_template"`
	ExtraPacks  []string              `toml:"extra_packs"`
	Profiles    map[string]rawProfile `toml:"profiles"`
	Policies    map[string]any        `toml:"policies"`
	Apps        []rawApp              `toml:"apps"`
}

type rawProfile struct {
	Port       *int      `toml:"port"`
	Components *[]string `toml:"components"`
}

type rawApp struct {
	Name           string    `toml:"name"`
	Layer          string    `toml:"layer"`
	Port           *int      `toml:"port"`
	Components     *[]string `toml:"components"`
	DependsOn      *[]string `toml:"depends_on"`
	Responsibility string    `toml:"responsibility"`
}

type profileOverride struct {
	port       *int
	components *[]string
}

type appDraft struct {
	name              string
	layer             string
	port              *int
	components        *[]string
	dependsOn         []string
	dependsOnDeclared bool
	responsibility    string
}

type layerParsed struct {
	name               string
	description        string
	descriptionSet     bool
	extends            string
	docTemplateSet     bool
	docTemplate        string
	docTemplateContent []byte
	profiles           map[string]profileOverride
	extraPacks         []string
	policies           map[string]any
	apps               []appDraft
	appsDeclared       bool
}

func defaultPort(layer string) int {
	if layer == "interface" {
		return 8080
	}
	return 9000
}

func defaultProfile(layer string) Profile {
	return Profile{Port: defaultPort(layer), Components: []string{}}
}

func defaultProfiles() map[string]Profile {
	out := make(map[string]Profile, len(validLayers))
	for _, layer := range validLayers {
		out[layer] = defaultProfile(layer)
	}
	return out
}

// parseLayer decodes and validates one preset.toml against the component
// catalog and its preset directory.
func parseLayer(data []byte, dir *presetDir, catalog component.Catalog, rootRef string) (*layerParsed, *Error) {
	file := dir.fileDisplay()
	fail := newError("invalid_preset", "invalid preset %q", rootRef)
	var raw rawManifest
	md, err := toml.NewDecoder(bytes.NewReader(data)).Decode(&raw)
	if err != nil {
		fail.add(file, "", "schema_invalid", "parse preset.toml: %v", err)
		return nil, fail
	}
	if keys := undecodedKeys(md); len(keys) > 0 {
		for _, key := range keys {
			fail.add(file, key, "unknown_field", "unknown field")
		}
	}

	if raw.Schema != 1 {
		fail.add(file, "schema", "schema_invalid", "unsupported preset schema %d, want 1", raw.Schema)
	}
	if !naming.ValidName(raw.Name) {
		fail.add(file, "name", "invalid_name", "name %q must match %s", raw.Name, naming.NamePattern)
	}
	descriptionSet := md.IsDefined("description")
	switch {
	case !descriptionSet && raw.Extends != "":
		// A child preset with extends inherits the parent description when it
		// omits the field; it may still override it explicitly.
	case strings.TrimSpace(raw.Description) == "":
		fail.add(file, "description", "invalid_description", "description is required")
	case strings.ContainsAny(raw.Description, "\r\n"):
		fail.add(file, "description", "invalid_description", "description must be a single-line string")
	}

	parsed := &layerParsed{
		name:           raw.Name,
		description:    raw.Description,
		descriptionSet: descriptionSet,
		extends:        raw.Extends,
		profiles:       map[string]profileOverride{},
		extraPacks:     []string{},
		policies:       map[string]any{},
		apps:           []appDraft{},
	}

	parsed.extraPacks = validateExtraPacks(raw.ExtraPacks, file, fail)
	parsed.policies = validatePolicies(raw.Policies, file, fail)
	validateProfiles(raw.Profiles, catalog, file, parsed, fail)
	validateApps(raw.Apps, catalog, file, parsed, fail)

	if raw.DocTemplate != nil {
		display, content, err := validateDocTemplate(dir, *raw.DocTemplate)
		if err != nil {
			fail.add(file, "doc_template", "invalid_doc_template", "%v", err)
		} else {
			parsed.docTemplateSet = true
			parsed.docTemplate = display
			parsed.docTemplateContent = content
		}
	}

	if len(fail.Details) > 0 {
		sortDetails(fail)
		return nil, fail
	}
	return parsed, nil
}

func undecodedKeys(md toml.MetaData) []string {
	var keys []string
	for _, key := range md.Undecoded() {
		keys = append(keys, key.String())
	}
	slices.Sort(keys)
	return keys
}

func sortDetails(e *Error) {
	slices.SortStableFunc(e.Details, func(a, b Detail) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		if c := strings.Compare(a.Code, b.Code); c != 0 {
			return c
		}
		return strings.Compare(a.Message, b.Message)
	})
}

func validateExtraPacks(packs []string, file string, e *Error) []string {
	seen := make(map[string]int, len(packs))
	for i, pack := range packs {
		path := fmt.Sprintf("extra_packs[%d]", i)
		if !rulepack.Known(pack) {
			e.add(file, path, "unknown_rule_pack", "%q is not a known capability rule pack", pack)
			continue
		}
		if prev, dup := seen[pack]; dup {
			e.add(file, path, "duplicate_rule_pack", "rule pack %q is already listed at extra_packs[%d]", pack, prev)
			continue
		}
		seen[pack] = i
	}
	return rulepack.Sort(packs)
}

func validatePolicies(raw map[string]any, file string, e *Error) map[string]any {
	out := make(map[string]any, len(raw))
	keys := make([]string, 0, len(raw))
	for key := range raw {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		path := "policies." + key
		if !policyKeyRegexp.MatchString(key) {
			e.add(file, path, "invalid_policy_key", "policy key %q must match %s", key, policyKeyRegexp.String())
			continue
		}
		value, ok := policy.NormalizeValue(raw[key])
		if !ok {
			e.add(file, path, "invalid_policy_value", "policy %q must be a string, integer or boolean", key)
			continue
		}
		out[key] = value
	}
	return out
}

func validateProfiles(raw map[string]rawProfile, catalog component.Catalog, file string, parsed *layerParsed, e *Error) {
	layers := make([]string, 0, len(raw))
	for layer := range raw {
		layers = append(layers, layer)
	}
	sort.Strings(layers)
	for _, layer := range layers {
		profile := raw[layer]
		layerPath := "profiles." + layer
		if !slices.Contains(validLayers, layer) {
			e.add(file, layerPath, "invalid_layer", "unknown profile layer %q, want one of %s", layer, strings.Join(validLayers, ", "))
			continue
		}
		override := profileOverride{}
		if profile.Port != nil {
			if *profile.Port < 1 || *profile.Port > 65535 {
				e.add(file, layerPath+".port", "invalid_port", "port %d must be within 1..65535", *profile.Port)
			}
			port := *profile.Port
			override.port = &port
		}
		if profile.Components != nil {
			components := slices.Clone(*profile.Components)
			validateComponentList(catalog, file, layerPath+".components", layer, components, e)
			override.components = &components
		}
		parsed.profiles[layer] = override
	}
}

func validateApps(rawApps []rawApp, catalog component.Catalog, file string, parsed *layerParsed, e *Error) {
	if len(rawApps) == 0 {
		return
	}
	parsed.appsDeclared = true
	names := make(map[string]int, len(rawApps))
	drafts := make([]appDraft, len(rawApps))
	for i, raw := range rawApps {
		base := fmt.Sprintf("apps[%d]", i)
		if raw.Name == "" {
			e.add(file, base+".name", "invalid_app", "app name is required")
		} else if !naming.ValidName(raw.Name) {
			e.add(file, base+".name", "invalid_app", "app name %q must match %s", raw.Name, naming.NamePattern)
		} else if slices.Contains(validLayers, raw.Name) {
			e.add(file, base+".name", "invalid_app", "app name %q conflicts with a profile layer key", raw.Name)
		} else if prev, dup := names[raw.Name]; dup {
			e.add(file, base+".name", "duplicate_app", "app %q is already declared at apps[%d]", raw.Name, prev)
		} else {
			names[raw.Name] = i
		}

		layerValid := slices.Contains(validLayers, raw.Layer)
		if raw.Layer == "" {
			e.add(file, base+".layer", "invalid_layer", "app layer is required")
		} else if !layerValid {
			e.add(file, base+".layer", "invalid_layer", "invalid layer %q, want one of %s", raw.Layer, strings.Join(validLayers, ", "))
		}
		draft := appDraft{
			name:           raw.Name,
			layer:          raw.Layer,
			responsibility: raw.Responsibility,
		}
		if raw.DependsOn != nil {
			draft.dependsOn = slices.Clone(*raw.DependsOn)
			draft.dependsOnDeclared = true
		}
		if draft.dependsOn == nil {
			draft.dependsOn = []string{}
		}
		if raw.Port != nil {
			if *raw.Port < 1 || *raw.Port > 65535 {
				e.add(file, base+".port", "invalid_port", "port %d must be within 1..65535", *raw.Port)
			}
			port := *raw.Port
			draft.port = &port
		}
		if raw.Components != nil {
			components := slices.Clone(*raw.Components)
			if layerValid {
				validateComponentList(catalog, file, base+".components", raw.Layer, components, e)
			}
			draft.components = &components
		}
		drafts[i] = draft
	}

	for i, draft := range drafts {
		seen := make(map[string]int, len(draft.dependsOn))
		for j, dep := range draft.dependsOn {
			path := fmt.Sprintf("apps[%d].depends_on[%d]", i, j)
			if dep == draft.name {
				e.add(file, path, "invalid_app", "app %q cannot depend on itself", draft.name)
				continue
			}
			if prev, dup := seen[dep]; dup {
				e.add(file, path, "duplicate_dependency", "dependency %q is already listed at depends_on[%d]", dep, prev)
				continue
			}
			seen[dep] = j
			if _, ok := names[dep]; !ok {
				e.add(file, path, "dangling_reference", "depends_on references unknown preset app %q", dep)
			}
		}
	}
	parsed.apps = drafts
}

func validateComponentList(catalog component.Catalog, file, fieldPath, layer string, comps []string, e *Error) {
	seen := make(map[string]int, len(comps))
	for i, name := range comps {
		path := fmt.Sprintf("%s[%d]", fieldPath, i)
		if prev, dup := seen[name]; dup {
			e.add(file, path, "duplicate_component", "component %q is already listed at %s[%d]", name, fieldPath, prev)
			continue
		}
		seen[name] = i
		if catalog == nil {
			e.add(file, path, "catalog_unavailable", "component catalog is unavailable")
			continue
		}
		m, err := catalog.Manifest(name)
		if err != nil {
			e.add(file, path, "unknown_component", "component %q is not in the component catalog", name)
			continue
		}
		if !slices.Contains(m.Layers, layer) {
			e.add(file, path, "component_layer_mismatch", "component %q is not allowed in layer %q (allowed: %s)", name, layer, strings.Join(m.Layers, ", "))
		}
	}
}

// validateDocTemplate checks that raw is a relative path inside dir pointing
// at a readable regular file, without .. or symlink escapes, and returns the
// display path plus the loaded template content. Loading through the preset
// filesystem makes embedded builtin presets render like local directories.
func validateDocTemplate(dir *presetDir, raw string) (string, []byte, error) {
	if raw == "" {
		return "", nil, fmt.Errorf("doc_template must not be empty")
	}
	if filepath.IsAbs(raw) || strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "\\") {
		return "", nil, fmt.Errorf("doc_template %q must be relative to the preset directory", raw)
	}
	segments := strings.FieldsFunc(raw, func(r rune) bool { return r == '/' || r == '\\' })
	if slices.Contains(segments, "..") {
		return "", nil, fmt.Errorf("doc_template %q must not contain parent-directory segments", raw)
	}
	if dir.osRoot == "" {
		if !fs.ValidPath(raw) {
			return "", nil, fmt.Errorf("doc_template %q is not a valid preset-relative path", raw)
		}
		info, err := fs.Stat(dir.fsys, raw)
		if err != nil {
			return "", nil, fmt.Errorf("doc_template %q does not exist in the preset directory", raw)
		}
		if !info.Mode().IsRegular() {
			return "", nil, fmt.Errorf("doc_template %q is not a regular file", raw)
		}
		content, err := fs.ReadFile(dir.fsys, raw)
		if err != nil {
			return "", nil, fmt.Errorf("read doc_template %q: %v", raw, err)
		}
		return raw, content, nil
	}
	base := dir.osRoot
	candidate := filepath.Join(base, filepath.FromSlash(raw))
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil, fmt.Errorf("doc_template %q does not exist in the preset directory", raw)
		}
		return "", nil, fmt.Errorf("resolve doc_template %q: %v", raw, err)
	}
	if !pathWithin(base, resolved) {
		return "", nil, fmt.Errorf("doc_template %q escapes the preset directory", raw)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", nil, fmt.Errorf("stat doc_template %q: %v", raw, err)
	}
	if !info.Mode().IsRegular() {
		return "", nil, fmt.Errorf("doc_template %q is not a regular file", raw)
	}
	content, err := os.ReadFile(resolved)
	if err != nil {
		return "", nil, fmt.Errorf("read doc_template %q: %v", raw, err)
	}
	return raw, content, nil
}

func pathWithin(base, candidate string) bool {
	rel, err := filepath.Rel(base, candidate)
	if err != nil {
		return false
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return false
	}
	return true
}
