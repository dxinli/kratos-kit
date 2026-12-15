package install

import (
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/meta"
)

// TestInstallSqlcFresh installs sqlc into a service app and asserts the whole
// write set: postgres is installed first (requires edge), the sqlc-owned
// sqlc.yaml / migrations / queries scaffolding, the go.mod require/tool
// entries for sqlc and goose, the metadata recording both components, and the
// tool step order preflight → conf → tidy → wire → build (sqlc install never
// runs sqlc generate).
func TestInstallSqlcFresh(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	var order []string
	seen := map[string]bool{}
	catalog := &recordingCatalog{EmbeddedCatalog: &component.EmbeddedCatalog{}, onOpen: func(name string) {
		if !seen[name] {
			seen[name] = true
			order = append(order, name)
		}
	}}
	runner := &recordingRunner{t: t}
	opts := installOptions(root, "fulfillment", runner, "sqlc")
	opts.Catalog = catalog
	if err := Run(opts); err != nil {
		t.Fatalf("install sqlc: %v", err)
	}

	// The requires edge resolves and installs postgres before sqlc.
	if len(order) < 2 || order[0] != "postgres" || order[1] != "sqlc" {
		t.Fatalf("component order = %v, want postgres first", order)
	}

	// postgres-owned files come with it.
	assertFileExists(t, root, "app/service/fulfillment/internal/conf/conf_postgres.proto")
	assertFileExists(t, root, "app/service/fulfillment/internal/data/postgres.go")

	// sqlc-owned scaffolding: one goose migration file, not split up/down.
	assertFileExists(t, root, "app/service/fulfillment/sqlc.yaml")
	assertFileExists(t, root, "app/service/fulfillment/migrations/00001_init.sql")
	assertFileExists(t, root, "app/service/fulfillment/internal/data/queries/dummy.sql")
	assertMissing(t, root, "app/service/fulfillment/migrations/00001_init.up.sql")
	assertMissing(t, root, "app/service/fulfillment/migrations/00001_init.down.sql")
	migration := mustRead(t, root, "app/service/fulfillment/migrations/00001_init.sql")
	for _, want := range []string{"-- +goose Up", "-- +goose Down", "00002_<topic>.sql"} {
		if !strings.Contains(migration, want) {
			t.Errorf("00001_init.sql lacks %q:\n%s", want, migration)
		}
	}
	yaml := mustRead(t, root, "app/service/fulfillment/sqlc.yaml")
	if first, _, _ := strings.Cut(yaml, "\n"); strings.TrimSpace(first) == "" {
		t.Errorf("sqlc.yaml starts with a blank line (a template comment must not leave its newline):\n%q", yaml)
	}
	for _, want := range []string{
		"version: \"2\"",
		"schema: migrations",
		"queries: internal/data/queries",
		"engine: postgresql",
		"package: sqlcgen",
		"out: internal/data/sqlcgen",
		"sql_package: pgx/v5",
		"emit_pointers_for_null_types: true",
	} {
		if !strings.Contains(yaml, want) {
			t.Errorf("sqlc.yaml lacks %q:\n%s", want, yaml)
		}
	}

	// sqlc and goose land in go.mod as module requirements + tool directives;
	// no mise binary entry is written for Go tools.
	goMod := mustRead(t, root, "go.mod")
	for _, want := range []string{
		"github.com/sqlc-dev/sqlc v1.31.1",
		"github.com/pressly/goose/v3 v3.30.2",
		"github.com/sqlc-dev/sqlc/cmd/sqlc",
		"github.com/pressly/goose/v3/cmd/goose",
	} {
		if !strings.Contains(goMod, want) {
			t.Errorf("go.mod lacks %q:\n%s", want, goMod)
		}
	}
	if strings.Contains(goMod, `"sqlc" =`) {
		t.Errorf("go.mod unexpectedly records a mise-style sqlc entry:\n%s", goMod)
	}
	assertMissing(t, root, "mise.toml")

	// Metadata records both components, postgres first.
	recorded := mustRead(t, root, "kratos-kit.toml")
	if !strings.Contains(recorded, "name = \"postgres\"") {
		t.Errorf("metadata lacks postgres:\n%s", recorded)
	}
	if !strings.Contains(recorded, "name = \"sqlc\"") {
		t.Errorf("metadata lacks sqlc:\n%s", recorded)
	}
	if i := strings.Index(recorded, "name = \"postgres\""); strings.Index(recorded, "name = \"sqlc\"") <= i {
		t.Errorf("metadata records sqlc before postgres:\n%s", recorded)
	}

	// Tool steps: preflight, conf, tidy, wire, build — never schema.
	wantSteps := []string{"preflight", "conf", "tidy", "wire", "build"}
	if len(runner.steps) != len(wantSteps) {
		t.Fatalf("tool steps = %v, want %v", runner.steps, wantSteps)
	}
	for i, step := range wantSteps {
		if runner.steps[i] != step {
			t.Fatalf("tool steps = %v, want %v", runner.steps, wantSteps)
		}
	}
}

// TestInstallSqlcIdempotent installs sqlc twice and asserts the second run
// writes nothing and leaves the tree byte-identical, including go.mod.
func TestInstallSqlcIdempotent(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "sqlc")); err != nil {
		t.Fatalf("first install: %v", err)
	}
	before := treeSnapshot(t, root)
	runner := &recordingRunner{t: t}
	if err := Run(installOptions(root, "fulfillment", runner, "sqlc")); err != nil {
		t.Fatalf("second install: %v", err)
	}
	if after := treeSnapshot(t, root); before != after {
		t.Errorf("reinstall changed the tree:\n%s\n--\n%s", before, after)
	}
	if len(runner.steps) != 0 {
		t.Errorf("second install ran tool steps though nothing changed: %v", runner.steps)
	}
}

// TestInstallSqlcRejectsInterfaceLayer proves sqlc is service-only.
func TestInstallSqlcRejectsInterfaceLayer(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	runner := &recordingRunner{t: t}
	opts := installOptions(root, "fulfillment", runner, "sqlc")
	opts.App = meta.App{Name: "fulfillment", Layer: "interface", Port: 8080, Image: "fixture/fulfillment"}
	err := Run(opts)
	if err == nil || !strings.Contains(err.Error(), "does not allow the interface layer") {
		t.Fatalf("install sqlc into interface app error = %v, want layer refusal", err)
	}
	if len(runner.steps) != 0 {
		t.Fatalf("tool steps ran despite layer refusal: %v", runner.steps)
	}
}

// TestInstallSqlcKeepsExistingGoModVersion proves the version policy keeps an
// existing go.mod requirement verbatim while adding any missing tool directive
// for that same module.
func TestInstallSqlcKeepsExistingGoModVersion(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	writeFixtureFile(t, root, "go.mod", `module `+fixtureModule+`

go 1.27.4

require github.com/sqlc-dev/sqlc v1.33.0

tool github.com/sqlc-dev/sqlc/cmd/sqlc
`)
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "sqlc")); err != nil {
		t.Fatalf("install: %v", err)
	}
	goMod := mustRead(t, root, "go.mod")
	if !strings.Contains(goMod, "github.com/sqlc-dev/sqlc v1.33.0") {
		t.Errorf("version policy rewrote the sqlc requirement:\n%s", goMod)
	}
	if strings.Contains(goMod, "github.com/sqlc-dev/sqlc v1.31.1") {
		t.Errorf("install added a second sqlc requirement:\n%s", goMod)
	}
	if strings.Count(goMod, "github.com/sqlc-dev/sqlc/cmd/sqlc") != 1 {
		t.Errorf("go.mod should have exactly one sqlc tool directive:\n%s", goMod)
	}
	if !strings.Contains(goMod, "github.com/pressly/goose/v3/cmd/goose") {
		t.Errorf("missing goose tool directive:\n%s", goMod)
	}
}

// TestInstallSqlcRejectsVersionBelowMin proves a go.mod requirement below the
// component minimum fails before any file is written and names the upgrade
// command.
func TestInstallSqlcRejectsVersionBelowMin(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	writeFixtureFile(t, root, "go.mod", "module "+fixtureModule+"\n\ngo 1.27.4\n\nrequire github.com/sqlc-dev/sqlc v1.20.0\n")
	err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "sqlc"))
	if err == nil || !strings.Contains(err.Error(), "go get github.com/sqlc-dev/sqlc@v1.31.1") {
		t.Fatalf("install error = %v, want a sqlc upgrade hint", err)
	}
	assertMissing(t, root, "app/service/fulfillment/sqlc.yaml")
	assertMissing(t, root, "app/service/fulfillment/internal/data/postgres.go")
}

// TestInstallSqlcAdoptsExistingSqlc registers sqlc files the user already
// wrote: metadata gains both entries, the seams are filled, and no leaf file
// is rewritten (in particular sqlc.yaml and the fake queries).
func TestInstallSqlcAdoptsExistingSqlc(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	writeFixtureFile(t, root, "app/service/fulfillment/sqlc.yaml", "version: \"2\"\n")
	writeFixtureFile(t, root, "app/service/fulfillment/internal/data/queries/dummy.sql", "-- hand-written\n")
	opts := installOptions(root, "fulfillment", &recordingRunner{t: t}, "sqlc")
	opts.Adopt = true
	if err := Run(opts); err != nil {
		t.Fatalf("adopt install: %v", err)
	}
	if got := mustRead(t, root, "app/service/fulfillment/sqlc.yaml"); got != "version: \"2\"\n" {
		t.Errorf("adopt rewrote the user's sqlc.yaml:\n%s", got)
	}
	if got := mustRead(t, root, "app/service/fulfillment/internal/data/queries/dummy.sql"); got != "-- hand-written\n" {
		t.Errorf("adopt rewrote the user's dummy.sql:\n%s", got)
	}
	recorded := mustRead(t, root, "kratos-kit.toml")
	if !strings.Contains(recorded, "name = \"sqlc\"") || !strings.Contains(recorded, "name = \"postgres\"") {
		t.Errorf("adopt did not register both components:\n%s", recorded)
	}
}

// TestInstallSqlcRollsBackGoModOnToolFailure proves a failing tool step rolls
// go.mod back together with the component files.
func TestInstallSqlcRollsBackGoModOnToolFailure(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	runner := &recordingRunner{t: t, failAt: "wire"}
	err := Run(installOptions(root, "fulfillment", runner, "sqlc"))
	if err == nil {
		t.Fatalf("wire failure did not fail the install")
	}
	goMod := mustRead(t, root, "go.mod")
	if strings.Contains(goMod, "github.com/sqlc-dev/sqlc") || strings.Contains(goMod, "github.com/pressly/goose/v3") {
		t.Errorf("rollback left sqlc/goose entries in go.mod:\n%s", goMod)
	}
	if recorded := mustRead(t, root, "kratos-kit.toml"); strings.Contains(recorded, "sqlc") {
		t.Errorf("failed install wrote metadata:\n%s", recorded)
	}
}

// TestInstallSqlcInsertsGoModEntriesIntoExistingFile proves the writer keeps
// existing require/tool blocks intact and appends the missing entries.
func TestInstallSqlcInsertsGoModEntriesIntoExistingFile(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	writeFixtureFile(t, root, "go.mod", `module `+fixtureModule+`

go 1.27.4

require github.com/google/wire v0.7.0

tool github.com/google/wire/cmd/wire
`)
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "sqlc")); err != nil {
		t.Fatalf("install: %v", err)
	}
	got := mustRead(t, root, "go.mod")
	for _, want := range []string{
		"github.com/google/wire v0.7.0",
		"github.com/google/wire/cmd/wire",
		"github.com/sqlc-dev/sqlc v1.31.1",
		"github.com/pressly/goose/v3 v3.30.2",
		"github.com/sqlc-dev/sqlc/cmd/sqlc",
		"github.com/pressly/goose/v3/cmd/goose",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("go.mod lacks %q:\n%s", want, got)
		}
	}
}

// TestInstallSqlcDownstreamReportsGenerator reports that the sqlc manifest
// declares generator = "data" so gen data can dispatch on it, and that the
// catalog exposes exactly one such component.
func TestInstallSqlcDownstreamReportsGenerator(t *testing.T) {
	catalog := &component.EmbeddedCatalog{}
	manifest, err := catalog.Manifest("sqlc")
	if err != nil {
		t.Fatalf("load sqlc manifest: %v", err)
	}
	if manifest.Generator != "data" {
		t.Errorf("sqlc generator = %q, want data", manifest.Generator)
	}
	if manifest.Category != "codegen" {
		t.Errorf("sqlc category = %q, want codegen", manifest.Category)
	}
	var generators []string
	for _, name := range catalog.Components() {
		m, err := catalog.Manifest(name)
		if err != nil {
			t.Fatalf("load %s: %v", name, err)
		}
		if m.Generator == "data" {
			generators = append(generators, name)
		}
	}
	if len(generators) != 1 || generators[0] != "sqlc" {
		t.Errorf("generator=data components = %v, want exactly [sqlc]", generators)
	}
}
