package component

import (
	"strings"
	"testing"
	"testing/fstest"
)

// validManifest renders a minimal-but-valid component.toml for the given
// component directory name, so validation tests start from a known-good
// manifest and mutate one field per case.
func validManifest(name string) string {
	return `schema = 1
name = "` + name + `"
category = "data"
layers = ["service"]
requires = []
description = "A component used by validation tests."
generator = ""
modules = []
tools = []
`
}

// TestParseManifestAcceptsCompleteManifest pins the happy path: a manifest
// declaring every documented field parses into the Manifest struct.
func TestParseManifestAcceptsCompleteManifest(t *testing.T) {
	data := `schema = 1
name = "postgres"
category = "data"
layers = ["service"]
description = "Postgres integration."
generator = "data"
modules = [{ path = "github.com/jackc/pgx/v5", default = "v5.7.1", min = "v5.5.0" }, { path = "github.com/google/wire", default = "v0.7.0", min = "v0.7.0", tools = ["github.com/google/wire/cmd/wire"] }]
tools = [{ name = "shellcheck", manager = "mise", spec = "aqua:koalaman/shellcheck", default = "0.12.0", min = "0.10.0" }]
files = [{ src = "files/internal/data/postgres.go.tmpl", dst = "internal/data/postgres.go" }]
proto_files = [{ src = "proto/postgres.proto.tmpl", dst = "internal/conf/conf_postgres.proto" }]
proto_fields = [{ message = "Data", name = "database", type = "Database", number = 1 }]
seams = [{ target = "internal/data/data.go", marker = "providers", template = "seams/providers.txt.tmpl" }]
`
	m, err := ParseManifest([]byte(data))
	if err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if m.Schema != 1 || m.Name != "postgres" || m.Category != "data" {
		t.Errorf("manifest = %#v", m)
	}
	if len(m.Layers) != 1 || m.Layers[0] != "service" {
		t.Errorf("layers = %v", m.Layers)
	}
	if len(m.Modules) != 2 || m.Modules[0].Path != "github.com/jackc/pgx/v5" {
		t.Errorf("modules = %#v", m.Modules)
	}
	if len(m.Modules) == 2 && (len(m.Modules[1].Tools) != 1 || m.Modules[1].Tools[0] != "github.com/google/wire/cmd/wire") {
		t.Errorf("module tools = %#v", m.Modules[1].Tools)
	}
	if len(m.Tools) != 1 || m.Tools[0].Name != "shellcheck" || m.Tools[0].Manager != "mise" || m.Tools[0].Spec != "aqua:koalaman/shellcheck" {
		t.Errorf("tools = %#v", m.Tools)
	}
	if len(m.Files) != 1 || m.Files[0].Dst != "internal/data/postgres.go" {
		t.Errorf("files = %#v", m.Files)
	}
	if len(m.ProtoFields) != 1 || m.ProtoFields[0].Number != 1 || m.ProtoFields[0].Message != "Data" {
		t.Errorf("proto_fields = %#v", m.ProtoFields)
	}
	if len(m.Seams) != 1 || m.Seams[0].Marker != "providers" {
		t.Errorf("seams = %#v", m.Seams)
	}
}

// TestValidateSeamLayers pins the layer narrowing contract: a seam may only
// name layers the component allows, and an empty list applies to all of them.
func TestValidateSeamLayers(t *testing.T) {
	base := strings.Replace(validManifest("auth"), `layers = ["service"]`, `layers = ["service", "interface"]`, 1)

	scoped := base + `seams = [{ target = "internal/server/http.go", marker = "middleware", template = "seams/middleware.txt.tmpl", layers = ["interface"] }]`
	m, err := ParseManifest([]byte(scoped))
	if err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if err := m.Validate("auth"); err != nil {
		t.Fatalf("validate manifest: %v", err)
	}
	if !m.Seams[0].AppliesTo("interface") {
		t.Error("interface seam does not apply to interface")
	}
	if m.Seams[0].AppliesTo("service") {
		t.Error("interface seam applies to service")
	}

	unscoped := base + `seams = [{ target = "internal/server/server.go", marker = "providers", template = "seams/providers.txt.tmpl" }]`
	m, err = ParseManifest([]byte(unscoped))
	if err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if !m.Seams[0].AppliesTo("service") || !m.Seams[0].AppliesTo("interface") {
		t.Error("seam without layers does not apply to every component layer")
	}

	for _, tc := range []struct {
		name string
		body string
	}{
		{"invalid layer", base + `seams = [{ target = "x.go", marker = "m", template = "t", layers = ["worker"] }]`},
		{"layer outside component", strings.Replace(validManifest("auth"), `layers = ["service"]`, `layers = ["service"]`, 1) + `seams = [{ target = "x.go", marker = "m", template = "t", layers = ["interface"] }]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := ParseManifest([]byte(tc.body))
			if err != nil {
				t.Fatalf("parse manifest: %v", err)
			}
			if err := m.Validate("auth"); err == nil {
				t.Fatal("manifest with an invalid seam layer validated")
			}
		})
	}
}

// TestParseManifestRejectsUnknownKeys pins strictness: a manifest with a key
// the format does not know is an error, not silently ignored.
func TestParseManifestRejectsUnknownKeys(t *testing.T) {
	_, err := ParseManifest([]byte(validManifest("postgres") + "bogus = true\n"))
	if err == nil {
		t.Fatal("manifest with unknown key parsed, want an error")
	}
	if !strings.Contains(err.Error(), "unknown key") {
		t.Errorf("error = %v, want an unknown-key error", err)
	}
}

// TestParseManifestRejectsUnknownSchema pins schema enforcement: kit does not
// recognize a manifest format version it did not write.
func TestParseManifestRejectsUnknownSchema(t *testing.T) {
	for _, schema := range []int{0, 2, 99} {
		data := strings.Replace(validManifest("postgres"), "schema = 1", "schema = "+itoa(schema), 1)
		_, err := ParseManifest([]byte(data))
		if err == nil {
			t.Fatalf("manifest with schema %d parsed, want an error", schema)
		}
		if !strings.Contains(err.Error(), "schema") {
			t.Errorf("schema %d error = %v, want a schema error", schema, err)
		}
	}
}

// TestValidateRejectsNameMismatch pins name/directory agreement: the manifest
// must name the directory it lives in, so a manifest cannot be renamed.
func TestValidateRejectsNameMismatch(t *testing.T) {
	if err := (Manifest{}).Validate("postgres"); err == nil {
		t.Fatal("empty manifest validated, want a name error")
	}
	m, err := ParseManifest([]byte(validManifest("other")))
	if err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if err := m.Validate("postgres"); err == nil {
		t.Fatal("manifest named other validated for postgres, want a name-mismatch error")
	}
}

// TestValidateRejectsBadCategory pins the category vocabulary.
func TestValidateRejectsBadCategory(t *testing.T) {
	for _, category := range []string{"", "database", "storage", "Service"} {
		data := strings.Replace(validManifest("postgres"), `category = "data"`, "category = "+tomlQuote(category), 1)
		m, err := ParseManifest([]byte(data))
		if err != nil {
			t.Fatalf("parse manifest for category %q: %v", category, err)
		}
		if err := m.Validate("postgres"); err == nil {
			t.Fatalf("category %q validated, want an error", category)
		}
	}
}

// TestValidateRejectsBadLayers pins the layer vocabulary: layers must be a
// non-empty subset of service/admin/interface.
func TestValidateRejectsBadLayers(t *testing.T) {
	cases := []struct {
		name   string
		layers string
	}{
		{"no layers", "layers = []"},
		{"unknown layer", `layers = ["worker"]`},
		{"mixed layer", `layers = ["service", "worker"]`},
		{"case-sensitive layer", `layers = ["Service"]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := validManifest("postgres")
			if tc.layers == "layers = []" {
				data = strings.Replace(data, `layers = ["service"]`, tc.layers, 1)
			} else {
				data += tc.layers + "\n"
			}
			m, err := ParseManifest([]byte(data))
			if err != nil {
				t.Fatalf("parse manifest: %v", err)
			}
			if err := m.Validate("postgres"); err == nil {
				t.Fatalf("%s validated, want a layer error", tc.name)
			}
		})
	}
}

// TestValidateRejectsBadGenerator pins the generator vocabulary: only the
// data generation capability is expressible in v1.
func TestValidateRejectsBadGenerator(t *testing.T) {
	for _, generator := range []string{"api", "wire", "schema"} {
		data := strings.Replace(validManifest("postgres"), "generator = \"\"", "generator = "+tomlQuote(generator), 1)
		m, err := ParseManifest([]byte(data))
		if err != nil {
			t.Fatalf("parse manifest: %v", err)
		}
		if err := m.Validate("postgres"); err == nil {
			t.Fatalf("generator %q validated, want an error", generator)
		}
	}
}

// TestValidateRejectsPathEscapes pins the escape check: a declared path must
// stay inside the app directory, so a component cannot write anywhere.
func TestValidateRejectsPathEscapes(t *testing.T) {
	cases := []struct {
		name string
		mut  func(string) string
	}{
		{
			"file dst escapes",
			func(s string) string {
				return s + `files = [{ src = "files/x.go.tmpl", dst = "../../etc/passwd" }]` + "\n"
			},
		},
		{
			"file dst is absolute",
			func(s string) string {
				return s + `files = [{ src = "files/x.go.tmpl", dst = "/etc/passwd" }]` + "\n"
			},
		},
		{
			"file dst is dotdot",
			func(s string) string {
				return s + `files = [{ src = "files/x.go.tmpl", dst = ".." }]` + "\n"
			},
		},
		{
			"seam target escapes",
			func(s string) string {
				return s + `seams = [{ target = "../cmd/main.go", marker = "providers", template = "seams/providers.txt.tmpl" }]` + "\n"
			},
		},
		{
			"seam target is absolute",
			func(s string) string {
				return s + `seams = [{ target = "/app/main.go", marker = "providers", template = "seams/providers.txt.tmpl" }]` + "\n"
			},
		},
		{
			"proto file dst escapes",
			func(s string) string {
				return s + `proto_files = [{ src = "proto/x.proto.tmpl", dst = "../../../conf.proto" }]` + "\n"
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, err := ParseManifest([]byte(tc.mut(validManifest("postgres"))))
			if err != nil {
				t.Fatalf("parse manifest: %v", err)
			}
			if err := m.Validate("postgres"); err == nil {
				t.Fatalf("%s validated, want a path-escape error", tc.name)
			}
		})
	}
}

// TestValidateRejectsBadProtoFields pins the config proto contract: fields are
// inserted into Data or Bootstrap, numbers start at 1 (Bootstrap reserves 1
// and 2), and the message vocabulary is fixed.
func TestValidateRejectsBadProtoFields(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"unknown message", `proto_fields = [{ message = "Server", name = "x", type = "X", number = 1 }]`},
		{"bootstrap reserved number", `proto_fields = [{ message = "Bootstrap", name = "clients", type = "Clients", number = 2 }]`},
		{"bootstrap number zero", `proto_fields = [{ message = "Bootstrap", name = "clients", type = "Clients", number = 0 }]`},
		{"data number zero", `proto_fields = [{ message = "Data", name = "x", type = "X", number = 0 }]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, err := ParseManifest([]byte(validManifest("postgres") + tc.body + "\n"))
			if err != nil {
				t.Fatalf("parse manifest: %v", err)
			}
			if err := m.Validate("postgres"); err == nil {
				t.Fatalf("%s validated, want a proto-field error", tc.name)
			}
		})
	}
}

// TestValidateRejectsBadTools pins the tool declaration contract: Go tools
// must live inside a declared module (sharing its version), and non-Go tools
// use mise with an explicit backend-qualified spec.
func TestValidateRejectsBadTools(t *testing.T) {
	cases := []struct {
		name string
		mut  func(string) string
	}{
		{"module tool outside module", func(s string) string {
			return strings.Replace(s, "modules = []", `modules = [{ path = "github.com/example/lib", default = "v1.0.0", min = "v1.0.0", tools = ["github.com/other/lib/cmd/tool"] }]`, 1)
		}},
		{"empty module tool", func(s string) string {
			return strings.Replace(s, "modules = []", `modules = [{ path = "github.com/example/lib", default = "v1.0.0", min = "v1.0.0", tools = [""] }]`, 1)
		}},
		{"bad tool manager", func(s string) string {
			return strings.Replace(s, "tools = []", `tools = [{ name = "sqlc", manager = "go-tool", spec = "go:github.com/sqlc-dev/sqlc/cmd/sqlc", default = "v1.31.1", min = "v1.27.0" }]`, 1)
		}},
		{"bare mise spec", func(s string) string {
			return strings.Replace(s, "tools = []", `tools = [{ name = "shellcheck", manager = "mise", spec = "shellcheck", default = "0.12.0", min = "0.10.0" }]`, 1)
		}},
		{"empty mise package", func(s string) string {
			return strings.Replace(s, "tools = []", `tools = [{ name = "shellcheck", manager = "mise", spec = "aqua:", default = "0.12.0", min = "0.10.0" }]`, 1)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, err := ParseManifest([]byte(tc.mut(validManifest("postgres"))))
			if err != nil {
				t.Fatalf("parse manifest: %v", err)
			}
			if err := m.Validate("postgres"); err == nil {
				t.Fatalf("%s validated, want a tool declaration error", tc.name)
			}
		})
	}
}

// TestLoadCatalogValidatesAllComponents pins catalog loading: every
// component.toml under the catalog root is parsed and validated, and the
// service exposes a sorted listing with the manifest metadata.
func TestLoadCatalogValidatesAllComponents(t *testing.T) {
	fsys := fstest.MapFS{
		"postgres/component.toml":      &fstest.MapFile{Data: []byte(validManifest("postgres"))},
		"redis/component.toml":         &fstest.MapFile{Data: []byte(validManifest("redis"))},
		"redis/proto/redis.proto.tmpl": &fstest.MapFile{Data: []byte("message Redis {}")},
	}
	svc, err := LoadCatalog(fsys)
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	got := svc.Available()
	if len(got) != 2 {
		t.Fatalf("available = %d components, want 2", len(got))
	}
	if got[0].Name != "postgres" || got[1].Name != "redis" {
		t.Errorf("available = %v, want sorted [postgres redis]", got)
	}
	if got[0].Category != "data" || len(got[0].Layers) != 1 {
		t.Errorf("postgres metadata = %#v", got[0])
	}

	m, err := svc.Manifest("redis")
	if err != nil {
		t.Fatalf("manifest redis: %v", err)
	}
	if m.Name != "redis" {
		t.Errorf("manifest = %#v", m)
	}
	if _, err := svc.Manifest("mysql"); err == nil {
		t.Fatal("manifest mysql succeeded, want an error")
	}
	if known, err := svc.Known("postgres"); err != nil || !known {
		t.Errorf("known postgres = %v, %v", known, err)
	}
	if known, err := svc.Known("mysql"); err != nil || known {
		t.Errorf("known mysql = %v, %v, want false, nil", known, err)
	}
	if components := svc.Components(); len(components) != 2 || components[0] != "postgres" || components[1] != "redis" {
		t.Errorf("components = %v", components)
	}
}

// TestLoadCatalogRejectsOneBadManifest pins fail-fast loading: one invalid
// manifest rejects the whole catalog instead of serving the valid ones.
func TestLoadCatalogRejectsOneBadManifest(t *testing.T) {
	fsys := fstest.MapFS{
		"postgres/component.toml": &fstest.MapFile{Data: []byte(validManifest("postgres"))},
		"sqlc/component.toml":     &fstest.MapFile{Data: []byte(validManifest("sqlc") + `generator = "api"` + "\n")},
	}
	if _, err := LoadCatalog(fsys); err == nil {
		t.Fatal("catalog with one invalid manifest loaded, want an error")
	}
}

// TestLoadCatalogRejectsUnresolvedRequires pins requires resolution: a
// component may only require components that exist in the same catalog.
func TestLoadCatalogRejectsUnresolvedRequires(t *testing.T) {
	data := validManifest("sqlc")
	data = strings.Replace(data, "requires = []", `requires = ["mysql"]`, 1)
	fsys := fstest.MapFS{
		"sqlc/component.toml": &fstest.MapFile{Data: []byte(data)},
	}
	if _, err := LoadCatalog(fsys); err == nil {
		t.Fatal("catalog with an unresolved require loaded, want an error")
	}
}

// TestLoadCatalogRejectsDuplicateFieldNumbers pins the config proto field
// contract across the catalog: the same field number may not be claimed
// twice within one message.
func TestLoadCatalogRejectsDuplicateFieldNumbers(t *testing.T) {
	pg := validManifest("postgres")
	pg += `proto_fields = [{ message = "Data", name = "database", type = "Database", number = 1 }]` + "\n"
	rd := validManifest("redis")
	rd = strings.Replace(rd, `category = "data"`, `category = "data"`, 1)
	rd += `proto_fields = [{ message = "Data", name = "redis", type = "Redis", number = 1 }]` + "\n"
	fsys := fstest.MapFS{
		"postgres/component.toml": &fstest.MapFile{Data: []byte(pg)},
		"redis/component.toml":    &fstest.MapFile{Data: []byte(rd)},
	}
	_, err := LoadCatalog(fsys)
	if err == nil {
		t.Fatal("catalog with duplicate Data field number 1 loaded, want an error")
	}
	if !strings.Contains(err.Error(), "field number") {
		t.Errorf("error = %v, want a field-number conflict", err)
	}
}

// TestLoadCatalogAcceptsRequiresChain pins sqlc's shape: a codegen component
// requiring postgres resolves when both are present.
func TestLoadCatalogAcceptsRequiresChain(t *testing.T) {
	sqlc := validManifest("sqlc")
	sqlc = strings.Replace(sqlc, `category = "data"`, `category = "codegen"`, 1)
	sqlc = strings.Replace(sqlc, "requires = []", `requires = ["postgres"]`, 1)
	sqlc = strings.Replace(sqlc, "generator = \"\"", `generator = "data"`, 1)
	fsys := fstest.MapFS{
		"postgres/component.toml": &fstest.MapFile{Data: []byte(validManifest("postgres"))},
		"sqlc/component.toml":     &fstest.MapFile{Data: []byte(sqlc)},
	}
	svc, err := LoadCatalog(fsys)
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	m, err := svc.Manifest("sqlc")
	if err != nil {
		t.Fatalf("manifest sqlc: %v", err)
	}
	if len(m.Requires) != 1 || m.Requires[0] != "postgres" || m.Generator != "data" || m.Category != "codegen" {
		t.Errorf("sqlc manifest = %#v", m)
	}
}

// itoa renders an int for schema test tables without pulling strconv twice.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// tomlQuote quotes a string for a TOML manifest body.
func tomlQuote(s string) string {
	return "\"" + strings.ReplaceAll(s, `"`, `\"`) + "\""
}

// TestManifestSourceDefaultsAndReservedFields pins the component source
// protocol: an absent source defaults to embedded, and ref/commit parse when a
// manifest declares them.
func TestManifestSourceDefaultsAndReservedFields(t *testing.T) {
	base := `schema = 1
name = "demo"
category = "data"
layers = ["service"]
description = "demo component"
`
	m, err := ParseManifest([]byte(base))
	if err != nil {
		t.Fatalf("parse default: %v", err)
	}
	if m.Source != "embedded" {
		t.Errorf("default source = %q, want embedded", m.Source)
	}

	withReserved, err := ParseManifest([]byte(base + `source = "git"
ref = "main"
commit = "abc123"
`))
	if err != nil {
		t.Fatalf("parse reserved: %v", err)
	}
	if withReserved.Source != "git" || withReserved.Ref != "main" || withReserved.Commit != "abc123" {
		t.Errorf("manifest = %#v, want source/ref/commit preserved", withReserved)
	}
}

// TestManifestRulePacks pins the component-to-rule-pack mapping declaration:
// known capability packs are accepted, unknown names (including core) and
// duplicate entries are rejected.
func TestManifestRulePacks(t *testing.T) {
	valid := validManifest("postgres") + `rule_packs = ["service-data", "messaging"]
`
	m, err := ParseManifest([]byte(valid))
	if err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if err := m.Validate("postgres"); err != nil {
		t.Fatalf("validate manifest: %v", err)
	}
	if len(m.RulePacks) != 2 || m.RulePacks[0] != "service-data" || m.RulePacks[1] != "messaging" {
		t.Errorf("rule_packs = %v, want [service-data messaging]", m.RulePacks)
	}

	for _, tc := range []struct {
		name string
		line string
	}{
		{"unknown pack", `rule_packs = ["bogus"]`},
		{"core rejected", `rule_packs = ["core"]`},
		{"duplicate pack", `rule_packs = ["service-data", "service-data"]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := ParseManifest([]byte(validManifest("postgres") + tc.line + "\n"))
			if err != nil {
				t.Fatalf("parse manifest: %v", err)
			}
			if err := m.Validate("postgres"); err == nil {
				t.Fatal("manifest with invalid rule_packs validated, want error")
			}
		})
	}
}

func TestParseManifestDevContribution(t *testing.T) {
	data := validManifest("postgres") + `[dev]
compose = "dev/compose.yml.tmpl"
env = "dev/env.tmpl"
script = "dev/script.sh.tmpl"
`
	m, err := ParseManifest([]byte(data))
	if err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if m.Dev.Compose != "dev/compose.yml.tmpl" || m.Dev.Env != "dev/env.tmpl" || m.Dev.Script != "dev/script.sh.tmpl" {
		t.Errorf("dev = %+v", m.Dev)
	}
	if err := m.Validate("postgres"); err != nil {
		t.Fatalf("validate manifest: %v", err)
	}
	for _, bad := range []string{
		`[dev]` + "\n" + `compose = "../escape.yml"`,
		`[dev]` + "\n" + `env = "/abs.env"`,
	} {
		badManifest, err := ParseManifest([]byte(validManifest("postgres") + bad))
		if err != nil {
			t.Fatalf("parse bad dev manifest: %v", err)
		}
		if err := badManifest.Validate("postgres"); err == nil {
			t.Errorf("manifest with bad dev path %q validated", bad)
		}
	}
}

func TestParseManifestGenAndSetupContributions(t *testing.T) {
	data := validManifest("client-contract") + `[gen]
script = "gen/script.sh.tmpl"
files = [
  { src = "files/buf.gen.client.yaml.tmpl", dst = "buf.gen.client.yaml" },
  { src = "files/clients/types/package.json.tmpl", dst = "clients/packages/types/package.json" },
]

[setup]
script = "setup/script.sh.tmpl"
`
	m, err := ParseManifest([]byte(data))
	if err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if m.Gen.Script != "gen/script.sh.tmpl" || len(m.Gen.Files) != 2 || m.Setup.Script != "setup/script.sh.tmpl" {
		t.Errorf("gen/setup = %+v / %+v", m.Gen, m.Setup)
	}
	if err := m.Validate("client-contract"); err != nil {
		t.Fatalf("validate manifest: %v", err)
	}
	for _, bad := range []string{
		`[gen]` + "\n" + `files = [{ src = "a", dst = "../escape" }]`,
		`[gen]` + "\n" + `script = "/abs.sh"`,
		`[setup]` + "\n" + `script = "../escape.sh"`,
	} {
		badManifest, err := ParseManifest([]byte(validManifest("client-contract") + bad))
		if err != nil {
			t.Fatalf("parse bad gen/setup manifest: %v", err)
		}
		if err := badManifest.Validate("client-contract"); err == nil {
			t.Errorf("manifest with bad gen/setup path %q validated", bad)
		}
	}
}
