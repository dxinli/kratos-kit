package install

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/gomod"
	"golang.org/x/mod/modfile"
)

// depChanges applies the version policy for one component: existing go.mod
// entries stand verbatim, missing ones are written at the component default,
// and an entry below the declared minimum is an error carrying an upgrade
// command.
func (r *run) depChanges(manifest component.Manifest, ch *changes) error {
	existing, err := readGoMod(r.root)
	if err != nil {
		return err
	}
	for _, module := range manifest.Modules {
		current := gomod.RequireVersion(existing, module.Path)
		switch {
		case current == "":
			ch.addDep(manifest.Name, "go.mod", module.Path, "", module.Default, true)
		case compareVersions(current, module.Min) < 0:
			return fmt.Errorf("component %q requires %s >= %s but go.mod records %s; run `go get %s@%s` first", manifest.Name, module.Path, module.Min, current, module.Path, module.Default)
		default:
			ch.addDep(manifest.Name, "go.mod", module.Path, current, current, false)
		}
	}

	for _, tool := range manifest.Tools {
		if tool.Manager == "" {
			continue
		}
		current := readMiseTool(r.root, tool.Name)
		switch {
		case current == "":
			ch.addDep(manifest.Name, "mise.toml", tool.Name, "", tool.Default, true)
		case compareVersions(current, tool.Min) < 0:
			return fmt.Errorf("component %q requires tool %s >= %s but mise.toml records %s; run `mise use -g %s@%s` first", manifest.Name, tool.Name, tool.Min, current, tool.Name, tool.Default)
		default:
			ch.addDep(manifest.Name, "mise.toml", tool.Name, current, current, false)
		}
	}
	return nil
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

// writeGoMod writes the go.mod requirements the install plan recorded.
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
		if gomod.HasRequire(file, entry.Dep.Path) {
			continue
		}
		if err := file.AddRequire(entry.Dep.Path, entry.Dep.To); err != nil {
			return fmt.Errorf("add %s to go.mod: %w", entry.Dep.Path, err)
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

// readMiseTool reads the recorded mise.toml version of one tool, or "" when
// the entry is absent.
func readMiseTool(root, tool string) string {
	data, err := os.ReadFile(filepath.Join(root, "mise.toml"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if name, version, ok := parseMiseToolLine(line); ok && name == tool {
			return version
		}
	}
	return ""
}

// parseMiseToolLine parses one mise.toml entry line such as
// `"sqlc" = "v1.30.0"` into its key and version.
func parseMiseToolLine(line string) (name, version string, ok bool) {
	quoted := strings.HasPrefix(strings.TrimSpace(line), `"`)
	trim := strings.TrimSpace(line)
	if quoted {
		trim = strings.TrimPrefix(strings.TrimSpace(line), `"`)
	}
	eq := strings.Index(trim, "=")
	if eq < 0 {
		return "", "", false
	}
	key := strings.TrimSpace(trim[:eq])
	if quoted {
		key = strings.Trim(key, `"`)
	}
	if key == "" || strings.ContainsAny(key, `"=`) {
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
	for i := 0; i < 3; i++ {
		x, y := 0, 0
		if i < len(as) {
			x = as[i]
		}
		if i < len(bs) {
			y = bs[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// versionSegments parses the numeric segments of a version such as "v5.7.1".
func versionSegments(version string) []int {
	version = strings.TrimPrefix(version, "v")
	var out []int
	for _, part := range strings.Split(version, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			continue
		}
		out = append(out, n)
	}
	return out
}
