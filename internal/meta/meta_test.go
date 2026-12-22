package meta

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// goldenRecord is the canonical metadata shape from REQUIREMENTS ﾧ3.1.
const wantHeader = `# kratos-kit 项目元数据：由 kratos-kit 唯一写入，人与 agent 只读，不要手工编辑。
# 本文件记录项目当前已生成的应用与已安装的组件；未登记的组件尚未安装。
# docs/ 描述当前项目文档（生成后在显式渲染时更新）；组件相关的目录、配置与规则仅在对应组件安装后适用。
# 查看现状：kratos-kit app list / kratos-kit app component list [<app>]
`

const goldenRecord = `schema = 1

[project]
name = "xianke"
layout = "../xianke/layout"

[[app]]
name = "fulfillment"
layer = "service"
port = 9004
image = "layout/fulfillment"
`

func mustParse(t *testing.T, data string) Record {
	t.Helper()
	rec, err := ParseBytes([]byte(data))
	if err != nil {
		t.Fatalf("parse %q: %v", data, err)
	}
	return rec
}

func TestParseGoldenRecord(t *testing.T) {
	rec := mustParse(t, goldenRecord)
	want := Record{
		Schema: 1,
		Project: Project{
			Name:   "xianke",
			Layout: "../xianke/layout",
		},
		Apps: []App{{
			Name:  "fulfillment",
			Layer: "service",
			Port:  9004,
			Image: "layout/fulfillment",
		}},
	}
	if !Equal(rec, want) {
		t.Errorf("parsed record =\n%#v\nwant\n%#v", rec, want)
	}
}

func TestParseWithComponentsAndGitIdentity(t *testing.T) {
	rec := mustParse(t, `schema = 1

[project]
name = "xianke"
layout = "https://example.com/xianke/layout"
ref = "main"
commit = "0123456789abcdef0123456789abcdef01234567"

[[app]]
name = "staff"
layer = "interface"
port = 8081
image = "layout/staff"

[[app.component]]
name = "grpc-client"
source = "embedded"
`)
	if rec.Project.Ref != "main" || rec.Project.Commit != "0123456789abcdef0123456789abcdef01234567" {
		t.Errorf("git identity not recorded: %+v", rec.Project)
	}
	app := rec.AppByName("staff")
	if app == nil {
		t.Fatalf("app staff not found: %#v", rec.Apps)
	}
	if len(app.Components) != 1 || app.Components[0].Name != "grpc-client" || app.Components[0].Source != "embedded" {
		t.Errorf("components not recorded: %#v", app.Components)
	}
}

func TestParseRejectsUnknownSchema(t *testing.T) {
	if _, err := ParseBytes([]byte("schema = 2\n")); err == nil {
		t.Fatal("schema 2 parsed, want error")
	}
}

func TestParseRejectsUnknownTopLevelKeys(t *testing.T) {
	_, err := ParseBytes([]byte("schema = 1\nunexpected = 5\n"))
	if err == nil || !strings.Contains(err.Error(), "unexpected") {
		t.Fatalf("unknown key error = %v, want name in message", err)
	}
}

func TestParseRejectsUnknownProjectKeys(t *testing.T) {
	_, err := ParseBytes([]byte("schema = 1\n\n[project]\nname = \"x\"\nmodule = \"example.com/x\"\n"))
	if err == nil || !strings.Contains(err.Error(), "module") {
		t.Fatalf("unknown project key error = %v, want module in message", err)
	}
}

func TestParseRejectsUnknownAppKeys(t *testing.T) {
	_, err := ParseBytes([]byte("schema = 1\n\n[[app]]\nname = \"a\"\nlayer = \"service\"\nport = 9000\nimage = \"x/a\"\ntimestamps = \"now\"\n"))
	if err == nil || !strings.Contains(err.Error(), "timestamps") {
		t.Fatalf("unknown app key error = %v, want timestamps in message", err)
	}
}

func TestParseRejectsUnknownComponentKeys(t *testing.T) {
	_, err := ParseBytes([]byte("schema = 1\n\n[[app]]\nname = \"a\"\nlayer = \"service\"\nport = 9000\nimage = \"x/a\"\n\n[[app.component]]\nname = \"redis\"\nsource = \"embedded\"\nversion = \"1.2.3\"\n"))
	if err == nil || !strings.Contains(err.Error(), "version") {
		t.Fatalf("unknown component key error = %v, want version in message", err)
	}
}

func TestParseRejectsBadShape(t *testing.T) {
	for _, data := range []string{
		"schema = 1\n", // no project name
		"schema = 1\n\n[project]\nname = \"\"\n",
		"schema = 1\n\n[[app]]\nname = \"b\"\nlayer = \"worker\"\nport = 1\nimage = \"i\"\n",
		"schema = 1\n\n[[app]]\nname = \"\"\nlayer = \"service\"\n",
		"schema = 1\n\n[[app]]\nname = \"c\"\nport = 1\nimage = \"i\"\n",
		"schema = 1\n\n[[app]]\nname = \"c\"\nlayer = \"service\"\nport = -1\nimage = \"i\"\n",
		"schema = 1\n\n[[app]]\nname = \"c\"\nlayer = \"service\"\nport = 1\n",
		"schema = 1\n\n[[app]]\nname = \"e\"\nlayer = \"service\"\nport = 1\nimage = \"x/e\"\n\n[[app]]\nname = \"e\"\nlayer = \"service\"\nport = 1\nimage = \"x/e\"\n",
		"schema = 1\n\n[[app]]\nname = \"f\"\nlayer = \"service\"\nport = 1\nimage = \"x/f\"\n\n[[app.component]]\nname = \"redis\"\nsource = \"\"\n",
		"schema = 1\n\n[[app]]\nname = \"g\"\nlayer = \"service\"\nport = 1\nimage = \"x/g\"\n\n[[app.component]]\nname = \"redis\"\n\n[[app.component]]\nname = \"redis\"\nsource = \"embedded\"\n",
	} {
		if _, err := ParseBytes([]byte(data)); err == nil {
			t.Fatalf("bad record parsed without error:\n%s", data)
		}
	}
}

func TestMarshalIsDeterministic(t *testing.T) {
	rec := Record{
		Schema: 1,
		Project: Project{
			Name:   "xianke",
			Layout: "../xianke/layout",
		},
		Apps: []App{{
			Name:       "animal",
			Layer:      "interface",
			Port:       9090,
			Image:      "layout/animal",
			Components: []Component{{Name: "grpc-client", Source: "embedded"}},
		}, {
			Name:  "fulfillment",
			Layer: "service",
			Port:  9004,
			Image: "layout/fulfillment",
		}},
	}
	first, err := Marshal(rec)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	second, err := Marshal(rec)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !bytes.Equal(first, second) {
		t.Fatalf("repeated writes differ:\n%s\n--- vs ---\n%s", first, second)
	}

	want := wantHeader + `schema = 1

[project]
name = "xianke"
layout = "../xianke/layout"

[[app]]
name = "animal"
layer = "interface"
port = 9090
image = "layout/animal"

[[app.component]]
name = "grpc-client"
source = "embedded"

[[app]]
name = "fulfillment"
layer = "service"
port = 9004
image = "layout/fulfillment"
`
	if string(first) != want {
		t.Errorf("marshal =\n%s\nwant\n%s", first, want)
	}
}

func TestMarshalOmitsEmptyFields(t *testing.T) {
	rec := Record{Schema: 1, Project: Project{Name: "x"}}
	out, err := Marshal(rec)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	want := wantHeader + "schema = 1\n\n[project]\nname = \"x\"\n"
	if string(out) != want {
		t.Errorf("marshal =\n%s\nwant\n%s", out, want)
	}
}

func TestMarshalSortsAppsAndComponentsDeterministically(t *testing.T) {
	rec := Record{
		Schema:  1,
		Project: Project{Name: "x"},
		Apps: []App{
			{Name: "zzz", Layer: "service", Port: 1, Image: "i"},
			{Name: "aaa", Layer: "service", Port: 1, Image: "i"},
			{Name: "mmm", Layer: "service", Port: 1, Image: "i",
				Components: []Component{{Name: "redis", Source: "embedded"}, {Name: "postgres", Source: "embedded"}}},
		},
	}
	out, err := Marshal(rec)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	want := wantHeader + `schema = 1

[project]
name = "x"

[[app]]
name = "aaa"
layer = "service"
port = 1
image = "i"

[[app]]
name = "mmm"
layer = "service"
port = 1
image = "i"

[[app.component]]
name = "postgres"
source = "embedded"

[[app.component]]
name = "redis"
source = "embedded"

[[app]]
name = "zzz"
layer = "service"
port = 1
image = "i"
`
	if string(out) != want {
		t.Errorf("marshal =\n%s\nwant\n%s", out, want)
	}
}

func TestWriteFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "kratos-kit.toml")
	rec := Record{Schema: 1, Project: Project{Name: "x"}, Apps: []App{{Name: "a", Layer: "service", Port: 9000, Image: "x/a"}}}
	if err := WriteFile(path, rec); err != nil {
		t.Fatalf("write: %v", err)
	}
	loaded, err := ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !Equal(loaded, rec) {
		t.Errorf("round trip =\n%#v\nwant\n%#v", loaded, rec)
	}
}

func TestLoadRequiresExistingFile(t *testing.T) {
	dir := t.TempDir()
	_, err := Load(filepath.Join(dir, "kratos-kit.toml"))
	if err == nil {
		t.Fatal("missing metadata loaded without error")
	}
	if !strings.Contains(err.Error(), "project init") {
		t.Errorf("missing-metadata error = %v, want a project init hint", err)
	}
	if !errors.Is(err, ErrMetadataMissing) {
		t.Errorf("error does not wrap ErrMetadataMissing: %v", err)
	}
}

func TestLoadRejectsMalformedMetadata(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "kratos-kit.toml")
	if err := os.WriteFile(path, []byte("schema = 2\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "schema") {
		t.Fatalf("malformed metadata error = %v, want schema mention", err)
	}
}

// TestComponentReservedFieldsRoundTrip pins the external-component protocol
// fields: ref and commit parse and render when set, and are omitted when
// empty, keeping v1 metadata byte-identical.
func TestComponentReservedFieldsRoundTrip(t *testing.T) {
	with := `schema = 1

[project]
name = "x"

[[app]]
name = "demo"
layer = "service"
port = 9000
image = "x/demo"

[[app.component]]
name = "postgres"
source = "embedded"
ref = "main"
commit = "abc123"
`
	rec, err := ParseBytes([]byte(with))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(rec.Apps) != 1 || len(rec.Apps[0].Components) != 1 {
		t.Fatalf("record shape = %#v", rec)
	}
	c := rec.Apps[0].Components[0]
	if c.Ref != "main" || c.Commit != "abc123" {
		t.Errorf("component = %#v, want ref/commit preserved", c)
	}
	rendered, err := Marshal(rec)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, want := range []string{`ref = "main"`, `commit = "abc123"`} {
		if !strings.Contains(string(rendered), want) {
			t.Errorf("metadata lacks %q:\n%s", want, rendered)
		}
	}

	// Empty reserved fields are omitted.
	rec.Apps[0].Components[0].Ref = ""
	rec.Apps[0].Components[0].Commit = ""
	rendered, err = Marshal(rec)
	if err != nil {
		t.Fatalf("marshal without reserved fields: %v", err)
	}
	if strings.Contains(string(rendered), "ref =") || strings.Contains(string(rendered), "commit =") {
		t.Errorf("empty reserved fields are rendered:\n%s", rendered)
	}

	// Unknown component keys are still rejected.
	if _, err := ParseBytes([]byte(strings.Replace(with, `ref = "main"`, `bogus = "x"`, 1))); err == nil {
		t.Fatal("unknown component key parsed, want rejection")
	}
}

func TestParseAcceptsAdminLayer(t *testing.T) {
	rec, err := ParseBytes([]byte("schema = 1\n\n[project]\nname = \"x\"\n\n[[app]]\nname = \"ops\"\nlayer = \"admin\"\nport = 9000\nimage = \"x/ops\"\n"))
	if err != nil {
		t.Fatalf("parse admin app: %v", err)
	}
	if len(rec.Apps) != 1 || rec.Apps[0].Layer != "admin" {
		t.Fatalf("record = %#v, want one admin app", rec)
	}
}

// TestPresetSourceRoundTripAndValidation pins the optional preset source fields:
// builtin names, project-root-relative local paths and git URLs with resolved
// ref/commit round-trip, while legacy schema=1 metadata without preset stays
// valid and byte-compatible.
func TestPresetSourceRoundTripAndValidation(t *testing.T) {
	cases := []struct {
		name    string
		project Project
		want    []string
	}{
		{
			name:    "builtin",
			project: Project{Name: "x", Layout: "builtin", Preset: "default"},
			want:    []string{`preset = "default"`},
		},
		{
			name:    "local path",
			project: Project{Name: "x", Layout: "builtin", Preset: "../presets/default"},
			want:    []string{`preset = "../presets/default"`},
		},
		{
			name: "git",
			project: Project{
				Name:         "x",
				Layout:       "builtin",
				Preset:       "https://example.com/presets.git",
				PresetRef:    "main",
				PresetCommit: "0123456789abcdef0123456789abcdef01234567",
			},
			want: []string{
				`preset = "https://example.com/presets.git"`,
				`preset_ref = "main"`,
				`preset_commit = "0123456789abcdef0123456789abcdef01234567"`,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := Record{Schema: 1, Project: tc.project}
			data, err := Marshal(rec)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			for _, want := range tc.want {
				if !strings.Contains(string(data), want) {
					t.Errorf("metadata lacks %q:\n%s", want, data)
				}
			}
			loaded, err := ParseBytes(data)
			if err != nil {
				t.Fatalf("parse rendered metadata: %v", err)
			}
			if !Equal(loaded, rec) {
				t.Errorf("round trip = %#v, want %#v", loaded, rec)
			}
		})
	}

	for _, bad := range []string{
		"schema = 1\n\n[project]\nname = \"x\"\npreset_ref = \"main\"\n",
		"schema = 1\n\n[project]\nname = \"x\"\npreset_commit = \"abc\"\n",
		"schema = 1\n\n[project]\nname = \"x\"\npreset = \"default\"\npreset_ref = \"main\"\n",
		"schema = 1\n\n[project]\nname = \"x\"\npreset = \"../local\"\npreset_commit = \"abc\"\n",
	} {
		if _, err := ParseBytes([]byte(bad)); err == nil {
			t.Fatalf("invalid preset metadata parsed without error:\n%s", bad)
		}
	}

	legacy := "schema = 1\n\n[project]\nname = \"x\"\nlayout = \"builtin\"\n"
	rec, err := ParseBytes([]byte(legacy))
	if err != nil {
		t.Fatalf("legacy metadata without preset rejected: %v", err)
	}
	if rec.Project.Preset != "" || rec.Project.PresetRef != "" || rec.Project.PresetCommit != "" {
		t.Errorf("legacy metadata gained preset fields: %+v", rec.Project)
	}
}

func TestFindProjectRootWalksUp(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ProjectRoot(root), []byte("schema = 1\n\n[project]\nname = \"x\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := FindProjectRoot(nested); got != root {
		t.Errorf("FindProjectRoot(%q) = %q, want %q", nested, got, root)
	}
	if got := FindProjectRoot(root); got != root {
		t.Errorf("FindProjectRoot(root) = %q, want %q", got, root)
	}
	empty := t.TempDir()
	if got := FindProjectRoot(filepath.Join(empty, "child")); got != "" {
		t.Errorf("FindProjectRoot(no registry) = %q, want empty", got)
	}
}
