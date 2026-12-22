package install

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/gomod"
	"golang.org/x/mod/modfile"
)

// moduleDecl is one Go module requirement after merging the declarations of
// every component in a run. The requirement version is also the version of
// every tool listed in tools, so a library and its tool cannot drift apart.
type moduleDecl struct {
	path       string
	defaultVer string
	min        string
	component  string
	tools      []string
}

// toolDecl is one non-Go mise tool after merging the declarations of every
// component in a run.
type toolDecl struct {
	name       string
	spec       string
	defaultVer string
	min        string
	component  string
}

// depChanges applies the version policy across all resolved manifests:
//
//   - Go modules live in go.mod; a module's require version is also its tools'
//     version, and missing tool directives are added for that same module.
//   - Non-Go tools live in mise.toml under their exact backend-qualified spec.
//   - Existing entries stand verbatim; missing ones are written at the merged
//     component default; an entry below the merged minimum is an error carrying
//     an upgrade command.
func (r *run) depChanges(manifests []component.Manifest, ch *changes) error {
	modules := mergeModules(manifests)
	tools := mergeTools(manifests)

	existing, err := readGoMod(r.root)
	if err != nil {
		return err
	}
	for _, module := range modules {
		current := gomod.RequireVersion(existing, module.path)
		switch {
		case current == "":
			ch.addDep(module.component, "go.mod", "require", module.path, "", module.defaultVer, true)
		case compareVersions(current, module.min) < 0:
			return fmt.Errorf("component %q requires %s >= %s but go.mod records %s; run `go get %s@%s` first", module.component, module.path, module.min, current, module.path, module.defaultVer)
		default:
			ch.addDep(module.component, "go.mod", "require", module.path, current, current, false)
		}
		toolVersion := current
		if toolVersion == "" {
			toolVersion = module.defaultVer
		}
		for _, tool := range module.tools {
			if gomod.HasTool(existing, tool) {
				ch.addDep(module.component, "go.mod", "tool", tool, toolVersion, toolVersion, false)
				continue
			}
			ch.addDep(module.component, "go.mod", "tool", tool, "", toolVersion, true)
		}
	}

	if len(tools) > 0 {
		content := readMiseContent(r.root)
		for _, tool := range tools {
			current := miseToolVersion(content, tool.spec)
			switch {
			case current == "":
				ch.addDep(tool.component, "mise.toml", "mise", tool.spec, "", tool.defaultVer, true)
			case compareVersions(current, tool.min) < 0:
				return fmt.Errorf("component %q requires tool %s >= %s but mise.toml records %s; run `mise use -g %s@%s` first", tool.component, tool.spec, tool.min, current, tool.spec, tool.defaultVer)
			default:
				ch.addDep(tool.component, "mise.toml", "mise", tool.spec, current, current, false)
			}
		}
	}
	return nil
}

// mergeModules folds every manifest's Go modules together by module path:
// defaults and minimums take the highest declared version and tool package
// lists are unioned, so one go.mod require serves every component.
func mergeModules(manifests []component.Manifest) []moduleDecl {
	byPath := map[string]*moduleDecl{}
	var order []string
	for _, manifest := range manifests {
		for _, module := range manifest.Modules {
			decl, ok := byPath[module.Path]
			if !ok {
				decl = &moduleDecl{
					path:       module.Path,
					defaultVer: module.Default,
					min:        module.Min,
					component:  manifest.Name,
				}
				byPath[module.Path] = decl
				order = append(order, module.Path)
			} else {
				if compareVersions(module.Default, decl.defaultVer) > 0 {
					decl.defaultVer = module.Default
				}
				if compareVersions(module.Min, decl.min) > 0 {
					decl.min = module.Min
				}
			}
			for _, tool := range module.Tools {
				if !slices.Contains(decl.tools, tool) {
					decl.tools = append(decl.tools, tool)
				}
			}
		}
	}
	slices.Sort(order)
	out := make([]moduleDecl, 0, len(order))
	for _, path := range order {
		decl := byPath[path]
		slices.Sort(decl.tools)
		out = append(out, *decl)
	}
	return out
}

// mergeTools folds every manifest's mise tools together by exact spec key and
// takes the highest declared default and minimum.
func mergeTools(manifests []component.Manifest) []toolDecl {
	bySpec := map[string]*toolDecl{}
	var order []string
	for _, manifest := range manifests {
		for _, tool := range manifest.Tools {
			if tool.Manager == "" {
				continue
			}
			decl, ok := bySpec[tool.Spec]
			if !ok {
				decl = &toolDecl{
					name:       tool.Name,
					spec:       tool.Spec,
					defaultVer: tool.Default,
					min:        tool.Min,
					component:  manifest.Name,
				}
				bySpec[tool.Spec] = decl
				order = append(order, tool.Spec)
			} else {
				if compareVersions(tool.Default, decl.defaultVer) > 0 {
					decl.defaultVer = tool.Default
				}
				if compareVersions(tool.Min, decl.min) > 0 {
					decl.min = tool.Min
				}
			}
		}
	}
	slices.Sort(order)
	out := make([]toolDecl, 0, len(order))
	for _, spec := range order {
		out = append(out, *bySpec[spec])
	}
	return out
}

// readGoMod reads the project go.mod.
func readGoMod(root string) (*modfile.File, error) {
	path := filepath.Join(root, "go.mod")
	file, err := gomod.Read(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%s does not exist; install needs a go.mod", path)
		}
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return file, nil
}

// writeGoMod writes the go.mod requirements and tool directives the install
// plan recorded.
func (r *run) writeGoMod(ch *changes) error {
	file, err := readGoMod(r.root)
	if err != nil {
		return err
	}
	changed := false
	for _, entry := range ch.entries {
		if entry.kind != changeDep || entry.Dep == nil || entry.Dep.Kind != "go.mod" || !entry.Dep.Added {
			continue
		}
		switch entry.Dep.Directive {
		case "tool":
			if gomod.HasTool(file, entry.Dep.Path) {
				continue
			}
			if err := file.AddTool(entry.Dep.Path); err != nil {
				return fmt.Errorf("add tool %s to go.mod: %w", entry.Dep.Path, err)
			}
		default:
			if gomod.HasRequire(file, entry.Dep.Path) {
				continue
			}
			if err := file.AddRequire(entry.Dep.Path, entry.Dep.To); err != nil {
				return fmt.Errorf("add %s to go.mod: %w", entry.Dep.Path, err)
			}
		}
		changed = true
	}
	if !changed {
		return nil
	}
	data := modfile.Format(file.Syntax)
	if err := os.WriteFile(filepath.Join(r.root, "go.mod"), data, 0o644); err != nil {
		return fmt.Errorf("write go.mod: %w", err)
	}
	return nil
}

// readMiseContent reads the project mise.toml, returning "" when absent.
func readMiseContent(root string) string {
	data, err := os.ReadFile(filepath.Join(root, "mise.toml"))
	if err != nil {
		return ""
	}
	return string(data)
}

// miseToolVersion reads the recorded version of one exact mise tool key from
// mise.toml content, or "" when the entry is absent.
func miseToolVersion(content, spec string) string {
	for line := range strings.SplitSeq(content, "\n") {
		if name, version, ok := parseMiseToolLine(line); ok && name == spec {
			return version
		}
	}
	return ""
}

// writeMiseTools writes the tool entries the install plan added to the
// project mise.toml: an existing [tools] section gains the missing entries,
// and a mise.toml without one gains a [tools] section. Existing entries are
// never rewritten; the policy already kept them verbatim.
func (r *run) writeMiseTools(ch *changes) error {
	var added []depChange
	for _, entry := range ch.entries {
		if entry.kind != changeDep || entry.Dep == nil || entry.Dep.Kind != "mise.toml" || !entry.Dep.Added {
			continue
		}
		added = append(added, *entry.Dep)
	}
	if len(added) == 0 {
		return nil
	}
	slices.SortFunc(added, func(a, b depChange) int { return strings.Compare(a.Path, b.Path) })
	path := filepath.Join(r.root, "mise.toml")
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read mise.toml: %w", err)
	}
	lines := strings.Split(string(data), "\n")
	// A trailing newline the split keeps as a final empty element must not
	// gain a section after it.
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	toolsIndex, toolsEnd := -1, len(lines)
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "[tools]" {
			toolsIndex = i
			// The section ends at the next table header (tools entries
			// carry no brackets), or at end of file.
			for j := i + 1; j < len(lines); j++ {
				if next := strings.TrimSpace(lines[j]); strings.HasPrefix(next, "[") && strings.HasSuffix(next, "]") {
					toolsEnd = j
					break
				}
			}
			break
		}
	}
	entries := make([]string, 0, len(added))
	for _, dep := range added {
		entries = append(entries, strconv.Quote(dep.Path)+" = "+strconv.Quote(dep.To))
	}
	switch {
	case toolsIndex < 0:
		lines = append(lines, "[tools]")
		lines = append(lines, entries...)
	default:
		next := make([]string, 0, len(lines)+len(entries))
		next = append(next, lines[:toolsEnd]...)
		next = append(next, entries...)
		next = append(next, lines[toolsEnd:]...)
		lines = next
	}
	out := strings.Join(lines, "\n")
	if !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
		return fmt.Errorf("write mise.toml: %w", err)
	}
	return nil
}

// parseMiseToolLine parses one mise.toml entry line such as
// `"sqlc" = "v1.30.0"` (quoted or bare key) into its key and version.
func parseMiseToolLine(line string) (name, version string, ok bool) {
	trim := strings.TrimSpace(line)
	quoted := strings.HasPrefix(trim, `"`)
	if quoted {
		trim = trim[1:]
	}
	eq := strings.IndexByte(trim, '=')
	if eq < 0 {
		return "", "", false
	}
	key := strings.TrimSpace(trim[:eq])
	if quoted {
		key = strings.Trim(key, `"`)
	}
	if key == "" || (quoted && strings.ContainsAny(key, `"=`)) {
		return "", "", false
	}
	rest := strings.TrimSpace(trim[eq+1:])
	if !strings.HasPrefix(rest, `"`) {
		return "", "", false
	}
	version = strings.Trim(strings.TrimPrefix(rest, `"`), `"`)
	if version == "" {
		return "", "", false
	}
	return key, version, true
}

// compareVersions compares two semver-ish versions such as "v5.7.1".
// It returns <0, 0 or >0.
func compareVersions(a, b string) int {
	as := versionSegments(a)
	bs := versionSegments(b)
	for i := range 3 {
		if as[i] != bs[i] {
			if as[i] < bs[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

// versionSegments parses the first three numeric segments of a version such as
// "v5.7.1" without allocating.
func versionSegments(version string) [3]int {
	version = strings.TrimPrefix(version, "v")
	var out [3]int
	i := 0
	for part := range strings.SplitSeq(version, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			continue
		}
		if i < len(out) {
			out[i] = n
			i++
		}
	}
	return out
}
