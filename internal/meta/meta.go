// Package meta reads and writes the project registry: the project-root
// kratos-kit.toml that records project identity (layout source) and every
// application (name, layer, port, image, installed components). Kit is the
// sole writer; humans and agents read. Writes are deterministic: fixed field
// order, sorted apps and components, no timestamps, so repeated runs are
// byte-identical.
package meta

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/dxinli/kratos-kit/internal/gitsource"
	"github.com/dxinli/kratos-kit/internal/gomod"
)

// FileName is the project-root metadata file name.
const FileName = "kratos-kit.toml"

// Schema is the metadata format version; Parse rejects anything else.
const Schema = 1

// ErrMetadataMissing is wrapped by Load when the registry file does not
// exist, so app commands can hint at project init.
var ErrMetadataMissing = errors.New("project metadata is missing")

// Project records the project identity: the layout source and, for git URLs,
// the pinned ref and resolved commit. module is deliberately not recorded:
// go.mod is authoritative.
type Project struct {
	Name         string `toml:"name"`
	Layout       string `toml:"layout"` // local path relative to project root (forward slashes); git URL as-is; builtin as "builtin"
	Ref          string `toml:"ref"`    // git URL only
	Commit       string `toml:"commit"` // git URL only, resolved
	Preset       string `toml:"preset"` // optional preset source: builtin name, local path relative to project root, or git URL
	PresetRef    string `toml:"preset_ref"`
	PresetCommit string `toml:"preset_commit"`
}

// Component records one installed component. v1 writes Source "embedded";
// Source/Ref/Commit are reserved for external components.
type Component struct {
	Name   string
	Source string
	// Ref and Commit are reserved for external components: v1 omits them.
	Ref    string
	Commit string
}

// App records one application: its layer, port, container image and the
// components installed into it. Components start empty for project init and
// grow as components are installed.
type App struct {
	Name       string
	Layer      string // "service", "admin" or "interface"
	Port       int
	Image      string
	Components []Component `toml:"component"`
}

// Record is the whole registry. Ordered rendering lives in Marshal.
type Record struct {
	Schema  int
	Project Project `toml:"project"`
	Apps    []App   `toml:"app"`
}

// AppByName returns the app with the given name, or nil. Looks at the record
// as a whole, so it also detects a name registered under two layers.
func (r Record) AppByName(name string) *App {
	for i := range r.Apps {
		if r.Apps[i].Name == name {
			return &r.Apps[i]
		}
	}
	return nil
}

// Equal reports whether two records describe the same registry. It is the
// comparison helper commands use after loading metadata, since Records hold
// slices and are not directly comparable.
func Equal(a, b Record) bool {
	if a.Schema != b.Schema || a.Project != b.Project || len(a.Apps) != len(b.Apps) {
		return false
	}
	for i := range a.Apps {
		if !appEqual(a.Apps[i], b.Apps[i]) {
			return false
		}
	}
	return true
}

func appEqual(a, b App) bool {
	if a.Name != b.Name || a.Layer != b.Layer || a.Port != b.Port || a.Image != b.Image || len(a.Components) != len(b.Components) {
		return false
	}
	for i := range a.Components {
		if a.Components[i] != b.Components[i] {
			return false
		}
	}
	return true
}

// ParseBytes parses kratos-kit.toml content and validates it against the
// format: schema 1, known keys only, project name present, app shape well
// formed.
func ParseBytes(data []byte) (Record, error) {
	var rec Record
	md, err := toml.NewDecoder(bytes.NewReader(data)).Decode(&rec)
	if err != nil {
		return Record{}, fmt.Errorf("parse kratos-kit.toml: %w", err)
	}
	if undecoded := undecodedKeys(md); len(undecoded) > 0 {
		return Record{}, fmt.Errorf("parse kratos-kit.toml: unknown key %s", strings.Join(undecoded, ", "))
	}
	if err := rec.validate(); err != nil {
		return Record{}, err
	}
	return rec, nil
}

// undecodedKeys lists the keys TOML left undecoded, i.e. keys the format does
// not know.
func undecodedKeys(md toml.MetaData) []string {
	var keys []string
	for _, k := range md.Undecoded() {
		keys = append(keys, k.String())
	}
	slices.Sort(keys)
	return keys
}

// validate checks the record shape: schema 1, a named project, and every app
// well formed with a unique name.
func (r Record) validate() error {
	if r.Schema != Schema {
		return fmt.Errorf("unsupported metadata schema %d, want %d", r.Schema, Schema)
	}
	if strings.TrimSpace(r.Project.Name) == "" {
		return fmt.Errorf("metadata project has no name")
	}
	if r.Project.Preset == "" {
		if r.Project.PresetRef != "" || r.Project.PresetCommit != "" {
			return fmt.Errorf("metadata project has preset_ref/preset_commit without preset")
		}
	} else if !gitsource.LooksLikeURL(r.Project.Preset) {
		if r.Project.PresetRef != "" || r.Project.PresetCommit != "" {
			return fmt.Errorf("metadata project preset_ref/preset_commit are only valid for git URL presets")
		}
	}
	seen := make(map[string]struct{}, len(r.Apps))
	for i, app := range r.Apps {
		if app.Name == "" {
			return fmt.Errorf("metadata app %d has no name", i+1)
		}
		if app.Layer != "service" && app.Layer != "admin" && app.Layer != "interface" {
			return fmt.Errorf("app %q has invalid layer %q, want service, admin, or interface", app.Name, app.Layer)
		}
		if app.Port < 0 {
			return fmt.Errorf("app %q has negative port %d", app.Name, app.Port)
		}
		if app.Image == "" {
			return fmt.Errorf("app %q has no image", app.Name)
		}
		if _, dup := seen[app.Name]; dup {
			return fmt.Errorf("app %q is recorded twice", app.Name)
		}
		seen[app.Name] = struct{}{}
		for j, c := range app.Components {
			if c.Name == "" {
				return fmt.Errorf("app %q component %d has no name", app.Name, j+1)
			}
			if c.Source == "" {
				return fmt.Errorf("app %q component %q has no source", app.Name, c.Name)
			}
		}
	}
	return nil
}

// fileHeader is the generated preamble that states the registry's role
// relative to the layout documents: the docs describe the complete target
// architecture while this file records what is actually generated.
const fileHeader = `# kratos-kit 项目元数据：由 kratos-kit 唯一写入，人与 agent 只读，不要手工编辑。
# 本文件记录项目当前已生成的应用与已安装的组件；未登记的组件尚未安装。
# docs/ 描述当前项目文档（生成后在显式渲染时更新）；组件相关的目录、配置与规则仅在对应组件安装后适用。
# 查看现状：kratos-kit app list / kratos-kit app component list [<app>]
`

// Marshal renders the record as deterministic TOML: schema, project, then
// apps sorted by name with their components sorted by name. Empty optional
// fields (layout, ref, commit, components) are omitted, so re-writing the
// same record is byte-identical.
func Marshal(rec Record) ([]byte, error) {
	if rec.Schema == 0 {
		rec.Schema = Schema
	}
	var b strings.Builder
	b.Grow(len(fileHeader) + 128 + len(rec.Apps)*96)
	b.WriteString(fileHeader)
	b.WriteString("schema = ")
	b.WriteString(strconv.Itoa(rec.Schema))
	b.WriteString("\n\n[project]\n")
	writeStringField(&b, "name", rec.Project.Name)
	if rec.Project.Layout != "" {
		writeStringField(&b, "layout", rec.Project.Layout)
	}
	if rec.Project.Ref != "" {
		writeStringField(&b, "ref", rec.Project.Ref)
	}
	if rec.Project.Commit != "" {
		writeStringField(&b, "commit", rec.Project.Commit)
	}
	if rec.Project.Preset != "" {
		writeStringField(&b, "preset", rec.Project.Preset)
	}
	if rec.Project.PresetRef != "" {
		writeStringField(&b, "preset_ref", rec.Project.PresetRef)
	}
	if rec.Project.PresetCommit != "" {
		writeStringField(&b, "preset_commit", rec.Project.PresetCommit)
	}

	sorted := slices.Clone(rec.Apps)
	slices.SortStableFunc(sorted, func(a, b App) int { return strings.Compare(a.Name, b.Name) })
	for _, app := range sorted {
		b.WriteString("\n[[app]]\n")
		writeStringField(&b, "name", app.Name)
		writeStringField(&b, "layer", app.Layer)
		b.WriteString("port = ")
		b.WriteString(strconv.Itoa(app.Port))
		b.WriteByte('\n')
		writeStringField(&b, "image", app.Image)
		comps := slices.Clone(app.Components)
		slices.SortStableFunc(comps, func(a, b Component) int { return strings.Compare(a.Name, b.Name) })
		for _, c := range comps {
			b.WriteString("\n[[app.component]]\n")
			writeStringField(&b, "name", c.Name)
			writeStringField(&b, "source", c.Source)
			if c.Ref != "" {
				writeStringField(&b, "ref", c.Ref)
			}
			if c.Commit != "" {
				writeStringField(&b, "commit", c.Commit)
			}
		}
	}
	return []byte(b.String()), nil
}

// writeStringField renders one TOML string key/value line.
func writeStringField(b *strings.Builder, key, value string) {
	b.WriteString(key)
	b.WriteString(" = ")
	b.WriteString(strconv.Quote(value))
	b.WriteByte('\n')
}

// WriteFile writes the record at path, creating parent directories.
func WriteFile(path string, rec Record) error {
	data, err := Marshal(rec)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create directory for %s: %v", path, err)
	}
	// Write through a temporary file in the same directory and rename, so a
	// failed write never truncates the existing registry.
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("write %s: %v", path, err)
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write %s: %v", path, err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write %s: %v", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write %s: %v", path, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("write %s: %v", path, err)
	}
	return nil
}

// ReadFile parses the registry at path without the missing-file special case.
func ReadFile(path string) (Record, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Record{}, fmt.Errorf("read %s: %w", path, err)
	}
	rec, err := ParseBytes(data)
	if err != nil {
		return Record{}, err
	}
	return rec, nil
}

// Load reads the registry at path, wrapping a missing file in
// ErrMetadataMissing so commands can hint at project init.
func Load(path string) (Record, error) {
	rec, err := ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Record{}, fmt.Errorf("read %s: %w; run `kratos-kit project init` to register this project", path, ErrMetadataMissing)
		}
		return Record{}, err
	}
	return rec, nil
}

// ProjectRoot returns the path of the registry file for a project root.
func ProjectRoot(projectRoot string) string {
	return filepath.Join(projectRoot, FileName)
}

// FindProjectRoot walks up from start for the nearest directory containing
// kratos-kit.toml. It returns "" when the path cannot be resolved or no
// registry file is found.
func FindProjectRoot(start string) string {
	dir, err := filepath.Abs(start)
	if err != nil {
		return ""
	}
	for {
		info, err := os.Stat(filepath.Join(dir, FileName))
		if err == nil && !info.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// LoadApp locates the project root from the current directory, loads the
// registry and returns the named application. A missing registry keeps Load's
// project-init hint; an unknown app reports the standard app-list hint.
func LoadApp(name string) (root string, app *App, err error) {
	root, err = gomod.FindProjectRoot(".")
	if err != nil {
		return "", nil, err
	}
	rec, err := Load(ProjectRoot(root))
	if err != nil {
		return "", nil, err
	}
	app = rec.AppByName(name)
	if app == nil {
		return "", nil, fmt.Errorf("app %q is not registered in %s; run `kratos-kit app list` to see registered apps", name, FileName)
	}
	return root, app, nil
}
