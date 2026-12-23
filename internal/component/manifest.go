package component

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/dxinli/kratos-kit/internal/rulepack"
)

// Schema is the component.toml format version; Parse rejects anything else.
const Schema = 1

// ValidCategories is the manifest category vocabulary.
var ValidCategories = []string{"data", "codegen", "client", "contrib"}

// ValidLayers is the layer vocabulary a manifest may declare.
var ValidLayers = []string{"service", "admin", "interface"}

// Module is a Go module the component may install, with its default and
// minimum versions. Tools lists package paths (inside this module) that are
// added to the project's go.mod tool directive, letting the library and its
// tool share one version.
type Module struct {
	Path    string
	Default string
	Min     string
	Tools   []string
}

// Tool is a non-Go tool the component may install through mise, with its
// command name, exact mise tool key (spec, backend-qualified) and default and
// minimum versions.
type Tool struct {
	Name    string `toml:"name"`
	Manager string
	Spec    string
	Default string
	Min     string
}

// File is one rendered file: a component-relative template source mapped to
// an app-relative destination.
type File struct {
	Src string
	Dst string
}

// ProtoFile is the component-owned config proto: a source template mapped to
// the app-relative conf_<component>.proto destination.
type ProtoFile struct {
	Src string
	Dst string
}

// ProtoField is one field a component adds to a shared config message.
type ProtoField struct {
	Message string
	Name    string
	Type    string
	Number  int
}

// Seam is one assembly-seam fragment: an app-relative target file, the
// kratos-kit marker to insert at, and the component-relative template.
// Layers narrows the seam to some of the component's layers; empty means
// every layer the component allows. Server files differ by layer, so a
// domain/interface component declares one seam per target with its layer.
type Seam struct {
	Target   string
	Marker   string
	Template string
	Layers   []string
}

// AppliesTo reports whether the seam targets the app layer. An empty Layers
// list applies to every layer the component declares.
func (s Seam) AppliesTo(layer string) bool {
	if len(s.Layers) == 0 {
		return true
	}
	return slices.Contains(s.Layers, layer)
}

// Dev declares the project-level local development infrastructure a component
// contributes when installed. Each value is a component-relative template path
// rendered to deploy/compose/dev/<name>.{yml,env,sh}; layout keeps only the
// generic compose entry and lifecycle targets.
type Dev struct {
	Compose string `toml:"compose"`
	Env     string `toml:"env"`
	Script  string `toml:"script"`
}

// Gen declares component-owned generation contributions: an optional hook
// script installed to script/gen.d/<name>.sh and optional project-root files
// (for example a buf generation template or client package manifest).
type Gen struct {
	Script string `toml:"script"`
	Files  []File `toml:"files"`
}

// Setup declares an optional component setup hook installed to
// script/setup.d/<name>.sh and run by `make setup` / `make tools.install`.
type Setup struct {
	Script string `toml:"script"`
}

// Manifest is the parsed component.toml of one component. Fields with
// no v1 content are empty; validation reports them missing only where the
// spec requires presence (name, category, layers, description, paths).
type Manifest struct {
	Schema int
	Name   string
	// Source, Ref and Commit describe where the component comes from. v1
	// components are embedded (Source defaults to "embedded"); the fields are
	// reserved for the external component protocol.
	Source      string
	Ref         string
	Commit      string
	Category    string
	Layers      []string
	Requires    []string
	Description string
	Generator   string
	RulePacks   []string `toml:"rule_packs"`
	Modules     []Module
	Tools       []Tool
	Files       []File
	ProtoFiles  []ProtoFile  `toml:"proto_files"`
	ProtoFields []ProtoField `toml:"proto_fields"`
	Seams       []Seam
	Dev         Dev   `toml:"dev"`
	Gen         Gen   `toml:"gen"`
	Setup       Setup `toml:"setup"`
}

// ParseManifest parses component.toml content and enforces the format
// version and the known-key set; shape checks are Validate's job, so a
// caller can parse first and validate against a directory later. Optional
// list fields normalize to nil when empty, so an absent list and an
// explicitly empty one decode identically.
func ParseManifest(data []byte) (Manifest, error) {
	var m Manifest
	md, err := toml.NewDecoder(bytes.NewReader(data)).Decode(&m)
	if err != nil {
		return Manifest{}, fmt.Errorf("parse component.toml: %w", err)
	}
	if undecoded := manifestUndecoded(md); len(undecoded) > 0 {
		return Manifest{}, fmt.Errorf("parse component.toml: unknown key %s", strings.Join(undecoded, ", "))
	}
	if m.Schema != Schema {
		return Manifest{}, fmt.Errorf("unsupported component manifest schema %d, want %d", m.Schema, Schema)
	}
	if m.Source == "" {
		m.Source = "embedded"
	}
	m.Requires = normalizeNil(m.Requires)
	m.RulePacks = normalizeNil(m.RulePacks)
	m.Files = normalizeNil(m.Files)
	m.ProtoFiles = normalizeNil(m.ProtoFiles)
	m.ProtoFields = normalizeNil(m.ProtoFields)
	m.Seams = normalizeNil(m.Seams)
	m.Gen.Files = normalizeNil(m.Gen.Files)
	m.Modules = normalizeNil(m.Modules)
	for i := range m.Modules {
		m.Modules[i].Tools = normalizeNil(m.Modules[i].Tools)
	}
	m.Tools = normalizeNil(m.Tools)
	return m, nil
}

// normalizeNil collapses an empty optional list to nil.
func normalizeNil[T any](list []T) []T {
	if len(list) == 0 {
		return nil
	}
	return list
}

// manifestUndecoded lists the keys TOML left undecoded, i.e. keys the format
// does not know.
func manifestUndecoded(md toml.MetaData) []string {
	var keys []string
	for _, k := range md.Undecoded() {
		keys = append(keys, k.String())
	}
	slices.Sort(keys)
	return keys
}

// validateShape checks the manifest fields themselves. It is the pure
// validation entry point: contains no I/O, so unit tests drive it directly.
func (m Manifest) validateShape() error {
	if m.Schema != Schema {
		return fmt.Errorf("unsupported component manifest schema %d, want %d", m.Schema, Schema)
	}
	if strings.TrimSpace(m.Name) == "" {
		return fmt.Errorf("component manifest has no name")
	}
	if !slices.Contains(ValidCategories, m.Category) {
		return fmt.Errorf("component %q has invalid category %q, want one of %s", m.Name, m.Category, strings.Join(ValidCategories, ", "))
	}
	if len(m.Layers) == 0 {
		return fmt.Errorf("component %q has no layers", m.Name)
	}
	for _, layer := range m.Layers {
		if !slices.Contains(ValidLayers, layer) {
			return fmt.Errorf("component %q has invalid layer %q, want one of %s", m.Name, layer, strings.Join(ValidLayers, ", "))
		}
	}
	if strings.TrimSpace(m.Description) == "" {
		return fmt.Errorf("component %q has no description", m.Name)
	}
	if m.Generator != "" && m.Generator != "data" {
		return fmt.Errorf("component %q has invalid generator %q, want empty or %q", m.Name, m.Generator, "data")
	}
	if err := m.validateRulePacks(); err != nil {
		return err
	}
	if err := m.validateTools(); err != nil {
		return err
	}
	if err := m.validatePaths(); err != nil {
		return err
	}
	if err := m.validateDevPaths(); err != nil {
		return err
	}
	if err := m.validateGenAndSetup(); err != nil {
		return err
	}
	return m.validateProtoFields()
}

// validateGenAndSetup checks the optional generation and setup contributions.
func (m Manifest) validateGenAndSetup() error {
	for _, entry := range []struct {
		what string
		path string
	}{
		{"gen script template", m.Gen.Script},
		{"setup script template", m.Setup.Script},
	} {
		if entry.path == "" {
			continue
		}
		if err := checkRelativePath(m.Name, entry.what, entry.path); err != nil {
			return err
		}
	}
	for _, file := range m.Gen.Files {
		if strings.TrimSpace(file.Src) == "" {
			return fmt.Errorf("component %q gen file has no src", m.Name)
		}
		if err := checkRelativePath(m.Name, "gen file dst", file.Dst); err != nil {
			return err
		}
	}
	return nil
}

// validateDevPaths checks the optional dev contribution template paths.
func (m Manifest) validateDevPaths() error {
	for _, entry := range []struct {
		what string
		path string
	}{
		{"dev compose template", m.Dev.Compose},
		{"dev env template", m.Dev.Env},
		{"dev script template", m.Dev.Script},
	} {
		if entry.path == "" {
			continue
		}
		if err := checkRelativePath(m.Name, entry.what, entry.path); err != nil {
			return err
		}
	}
	return nil
}

// validateRulePacks checks that every declared rule pack is a known capability
// pack and appears at most once.
func (m Manifest) validateRulePacks() error {
	seen := make(map[string]struct{}, len(m.RulePacks))
	for _, pack := range m.RulePacks {
		if !rulepack.Known(pack) {
			return fmt.Errorf("component %q declares unknown capability rule pack %q", m.Name, pack)
		}
		if _, dup := seen[pack]; dup {
			return fmt.Errorf("component %q declares duplicate capability rule pack %q", m.Name, pack)
		}
		seen[pack] = struct{}{}
	}
	return nil
}

// validateTools pins the tool declaration contract: Go tools are package
// paths inside a declared module (sharing that module's version), and non-Go
// tools go through mise with an explicit backend-qualified spec key.
func (m Manifest) validateTools() error {
	for _, module := range m.Modules {
		if strings.TrimSpace(module.Path) == "" {
			return fmt.Errorf("component %q has a module with no path", m.Name)
		}
		for _, tool := range module.Tools {
			tool = strings.TrimSpace(tool)
			if tool == "" {
				return fmt.Errorf("component %q module %q has an empty tool path", m.Name, module.Path)
			}
			if tool != module.Path && !strings.HasPrefix(tool, module.Path+"/") {
				return fmt.Errorf("component %q tool %q is not inside module %q", m.Name, tool, module.Path)
			}
			name := tool[strings.LastIndex(tool, "/")+1:]
			if name == "" {
				return fmt.Errorf("component %q tool %q has no command name", m.Name, tool)
			}
		}
	}
	for _, tool := range m.Tools {
		if strings.TrimSpace(tool.Name) == "" {
			return fmt.Errorf("component %q has a tool with no name", m.Name)
		}
		if tool.Manager != "mise" {
			return fmt.Errorf("component %q tool %q has invalid manager %q, want %q", m.Name, tool.Name, tool.Manager, "mise")
		}
		backend, pkg, ok := strings.Cut(tool.Spec, ":")
		if !ok || strings.TrimSpace(backend) == "" || strings.TrimSpace(pkg) == "" {
			return fmt.Errorf("component %q tool %q spec %q must be backend-qualified (<backend>:<package>)", m.Name, tool.Name, tool.Spec)
		}
	}
	return nil
}

// validatePaths rejects any declared path that escapes the app directory:
// absolute paths, backtracking segments, and bare ".." or ".".
func (m Manifest) validatePaths() error {
	for _, file := range m.Files {
		if err := checkRelativePath(m.Name, "file dst", file.Dst); err != nil {
			return err
		}
		if strings.TrimSpace(file.Src) == "" {
			return fmt.Errorf("component %q file has no src", m.Name)
		}
	}
	for _, pf := range m.ProtoFiles {
		if err := checkRelativePath(m.Name, "proto file dst", pf.Dst); err != nil {
			return err
		}
	}
	for _, seam := range m.Seams {
		if err := checkRelativePath(m.Name, "seam target", seam.Target); err != nil {
			return err
		}
		if strings.TrimSpace(seam.Marker) == "" {
			return fmt.Errorf("component %q seam %q has no marker", m.Name, seam.Target)
		}
		if strings.TrimSpace(seam.Template) == "" {
			return fmt.Errorf("component %q seam %q has no template", m.Name, seam.Target)
		}
		for _, layer := range seam.Layers {
			if !slices.Contains(ValidLayers, layer) {
				return fmt.Errorf("component %q seam %q has invalid layer %q, want one of %s", m.Name, seam.Target, layer, strings.Join(ValidLayers, ", "))
			}
			if !slices.Contains(m.Layers, layer) {
				return fmt.Errorf("component %q seam %q declares layer %q outside the component layers %s", m.Name, seam.Target, layer, strings.Join(m.Layers, ", "))
			}
		}
	}
	return nil
}

// checkRelativePath rejects one declared app-relative path that escapes.
func checkRelativePath(component, what, p string) error {
	if p == "" || strings.TrimSpace(p) == "" {
		return fmt.Errorf("component %q declares an empty %s", component, what)
	}
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, "\\") {
		return fmt.Errorf("component %q %s %q is absolute, want app-relative", component, what, p)
	}
	for seg := range strings.SplitSeq(p, "/") {
		if seg == ".." {
			return fmt.Errorf("component %q %s %q escapes the app directory", component, what, p)
		}
	}
	return nil
}

// validateProtoFields pins the config proto contract: a field is inserted
// into Data or Bootstrap, a Data field starts at 1 and a Bootstrap field at
// 3 (1 and 2 are reserved for server and data). Cross-component field
// number conflicts are checked at catalog load instead.
func (m Manifest) validateProtoFields() error {
	for _, field := range m.ProtoFields {
		if field.Message != "Data" && field.Message != "Bootstrap" {
			return fmt.Errorf("component %q proto field %q targets unknown message %q, want Data or Bootstrap", m.Name, field.Name, field.Message)
		}
		if field.Message == "Bootstrap" && field.Number < 3 {
			return fmt.Errorf("component %q Bootstrap field %q has number %d, want >= 3 (1 and 2 are reserved)", m.Name, field.Name, field.Number)
		}
		if field.Number < 1 {
			return fmt.Errorf("component %q proto field %q has number %d, want >= 1", m.Name, field.Name, field.Number)
		}
	}
	return nil
}

// Validate checks the manifest against the directory name it was read
// from: a manifest names the directory it lives in.
func (m Manifest) Validate(dir string) error {
	if err := m.validateShape(); err != nil {
		return err
	}
	if m.Name != dir {
		return fmt.Errorf("component %q manifest is read from %q, want its name to match the directory", m.Name, dir)
	}
	return nil
}

// Service is the manifest-aware catalog service: it loads every
// component.toml under a catalog root, validates the whole set (including
// requires resolution and field-number conflicts), and exposes lookup by
// name plus a sorted listing. It also serves the component directories
// themselves, so one service is the whole seam install and list commands
// need.
type Service struct {
	vfs       fs.FS
	manifests map[string]Manifest
	names     []string
}

// LoadCatalog loads and validates every component.toml under fsys, which is
// rooted at the catalog root: one subdirectory per component. A single
// invalid manifest rejects the whole catalog, so a command never serves a
// half-broken set.
func LoadCatalog(fsys fs.FS) (*Service, error) {
	s := &Service{vfs: fsys, manifests: make(map[string]Manifest)}
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read component catalog: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		data, err := fs.ReadFile(fsys, path.Join(entry.Name(), "component.toml"))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path.Join(entry.Name(), "component.toml"), err)
		}
		m, err := ParseManifest(data)
		if err != nil {
			return nil, fmt.Errorf("load component %q: %w", entry.Name(), err)
		}
		if err := m.Validate(entry.Name()); err != nil {
			return nil, fmt.Errorf("load component %q: %w", entry.Name(), err)
		}
		s.manifests[m.Name] = m
	}
	if err := s.resolveRequires(); err != nil {
		return nil, err
	}
	if err := s.checkFieldNumbers(); err != nil {
		return nil, err
	}
	s.names = make([]string, 0, len(s.manifests))
	for name := range s.manifests {
		s.names = append(s.names, name)
	}
	slices.Sort(s.names)
	return s, nil
}

// resolveRequires checks every require names a component of the same catalog.
func (s *Service) resolveRequires() error {
	for name, m := range s.manifests {
		for _, req := range m.Requires {
			if _, ok := s.manifests[req]; !ok {
				return fmt.Errorf("component %q requires %q which is not in the component catalog", name, req)
			}
		}
	}
	return nil
}

// checkFieldNumbers rejects two components claiming the same field number
// inside one shared config message.
func (s *Service) checkFieldNumbers() error {
	claimed := make(map[string]map[int]string) // message -> number -> component
	for _, m := range s.manifests {
		for _, field := range m.ProtoFields {
			owners, ok := claimed[field.Message]
			if !ok {
				owners = make(map[int]string)
				claimed[field.Message] = owners
			}
			if prev, dup := owners[field.Number]; dup {
				return fmt.Errorf("field number %d of message %q is claimed by both %q and %q", field.Number, field.Message, prev, m.Name)
			}
			owners[field.Number] = m.Name
		}
	}
	return nil
}

// Available returns every component of the catalog, sorted by name.
func (s *Service) Available() []Manifest {
	out := make([]Manifest, 0, len(s.names))
	for _, name := range s.names {
		out = append(out, s.manifests[name])
	}
	return out
}

// Manifest returns the manifest of the named component.
func (s *Service) Manifest(name string) (Manifest, error) {
	m, ok := s.manifests[name]
	if !ok {
		return Manifest{}, fmt.Errorf("component %q is not in the component catalog", name)
	}
	return m, nil
}

// Known reports whether the catalog provides the named component.
func (s *Service) Known(name string) (bool, error) {
	_, ok := s.manifests[name]
	return ok, nil
}

// Components returns the sorted names of the components the catalog
// provides.
func (s *Service) Components() []string {
	return slices.Clone(s.names)
}

// Open returns the embedded filesystem of one component directory, rooted
// at that directory, reporting a descriptive error for an unknown name.
func (s *Service) Open(name string) (fs.FS, error) {
	if err := validateComponentName(name); err != nil {
		return nil, err
	}
	if _, ok := s.manifests[name]; !ok {
		return nil, fmt.Errorf("unknown component %q", name)
	}
	return fs.Sub(s.vfs, name)
}
