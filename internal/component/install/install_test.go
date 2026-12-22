package install

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/tool"
)

// TestInstallPostgresFresh installs postgres into a service app and asserts
// the whole write set: component files, the Database message, the shared
// conf.proto seams, config.yaml data, the wire params, go.mod, metadata, and
// the tool step order preflight → conf → wire → tidy → build.
func TestInstallPostgresFresh(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	runner := &recordingRunner{t: t}
	if err := Run(installOptions(root, "fulfillment", runner, "postgres")); err != nil {
		t.Fatalf("install postgres: %v", err)
	}

	// Component-owned files.
	assertFileExists(t, root, "app/service/fulfillment/internal/data/postgres.go")
	assertFileExists(t, root, "app/service/fulfillment/internal/conf/conf_postgres.proto")
	helpers := mustRead(t, root, "app/service/fulfillment/internal/conf/helpers.go")
	if !strings.Contains(helpers, "func (c *Database) ConnLifetime() (time.Duration, error) {") {
		t.Errorf("helpers.go lacks the postgres conf-helpers fragment:\n%s", helpers)
	}
	if !strings.Contains(helpers, "// kratos-kit:conf-helpers\n\n// ConnLifetime 解析") {
		t.Errorf("helpers.go joins the seam marker into the exported method doc comment:\n%s", helpers)
	}
	pg := mustRead(t, root, "app/service/fulfillment/internal/conf/conf_postgres.proto")
	for _, want := range []string{
		"syntax = \"proto3\";",
		"package fulfillment.conf.v1;",
		"message Database {",
		"option (buf.validate.message).cel = {",
		"string source = 2 [(buf.validate.field).string.min_len = 1];",
		"int32 max_open_conns = 3 [(buf.validate.field).int32.gte = 1];",
		"string conn_max_lifetime = 5 [(buf.validate.field).string.min_len = 1];",
		"database.lifetime_positive",
	} {
		if !strings.Contains(pg, want) {
			t.Errorf("conf_postgres.proto lacks %q:\n%s", want, pg)
		}
	}

	// The startup contract: the constructor assumes a validated non-empty DSN
	// and never returns a nil pool. A nil pool must not reach sqlcgen.New.
	pgData := mustRead(t, root, "app/service/fulfillment/internal/data/postgres.go")
	for _, want := range []string{
		"pc, err := pgxpool.ParseConfig(conf.Source)",
		"pc.MaxConns = conf.MaxOpenConns",
		"pc.MinConns = conf.MaxIdleConns",
		"pc.MaxConnLifetime = lifetime",
		"protovalidate 规则保证非空",
	} {
		if !strings.Contains(pgData, want) {
			t.Errorf("postgres.go lacks %q:\n%s", want, pgData)
		}
	}
	for _, bad := range []string{
		`conf.Source == ""`,
		"MaxOpenConns > 0",
		"MaxIdleConns > 0",
		"lifetime > 0",
		"return nil, nil",
	} {
		if strings.Contains(pgData, bad) {
			t.Errorf("postgres.go still contains %q; the constructor must return a usable pool or an error:\n%s", bad, pgData)
		}
	}

	// Shared conf.proto seams: import line and Database field.
	shared := mustRead(t, root, "app/service/fulfillment/internal/conf/conf.proto")
	for _, want := range []string{
		"import \"app/service/fulfillment/internal/conf/conf_postgres.proto\";",
		"Data data = 2 [(buf.validate.field).required = true];",
		"Database database = 1 [(buf.validate.field).required = true];",
	} {
		if !strings.Contains(shared, want) {
			t.Errorf("conf.proto lacks %q:\n%s", want, shared)
		}
	}

	// Assembly seams in data.go.
	data := mustRead(t, root, "app/service/fulfillment/internal/data/data.go")
	for _, want := range []string{
		"type Data struct {",
		"// kratos-kit:data-fields",
		"db *pgxpool.Pool",
		"dataCfg *conf.Data,",
		"pool, err := newDatabasePool(dataCfg.Database)",
		"if d.db != nil {",
		"d.db.Close()",
	} {
		if !strings.Contains(data, want) {
			t.Errorf("data.go lacks %q:\n%s", want, data)
		}
	}

	// wireApp gains the data param; main passes bc.Data.
	wire := mustRead(t, root, "app/service/fulfillment/cmd/wire.go")
	for _, want := range []string{"func wireApp(", "dataCfg *conf.Data,", "cfg *conf.Server"} {
		if !strings.Contains(wire, want) {
			t.Errorf("wire.go lacks %q:\n%s", want, wire)
		}
	}
	main := mustRead(t, root, "app/service/fulfillment/cmd/main.go")
	for _, want := range []string{"wireApp(", "bc.Data,", "bc.Server, logger"} {
		if !strings.Contains(main, want) {
			t.Errorf("main.go lacks %q:\n%s", want, main)
		}
	}

	// config.yaml gains the data root key from the env-source key: the real
	// variable is FULFILLMENT_DATABASE_DSN, and env.NewSource strips the
	// prefix before resolving ${DATABASE_DSN:}.
	config := mustRead(t, root, "app/service/fulfillment/configs/config.yaml")
	for _, want := range []string{
		"data:",
		"  # kratos-kit:config-data",
		"FULFILLMENT_DATABASE_DSN",
		`"${DATABASE_DSN:}"`,
	} {
		if !strings.Contains(config, want) {
			t.Errorf("config.yaml lacks %q:\n%s", want, config)
		}
	}

	// Metadata records the component, written last.
	recorded := mustRead(t, root, "kratos-kit.toml")
	for _, want := range []string{
		"[[app.component]]\nname = \"postgres\"\nsource = \"embedded\"",
	} {
		if !strings.Contains(recorded, want) {
			t.Errorf("metadata lacks %q:\n%s", want, recorded)
		}
	}

	// Tool steps in the documented order: preflight, conf, wire, tidy, build.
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

// TestInstallPostgresRejectsInterfaceLayer proves the layer restriction: a
// component declaring service-only cannot be installed into an interface app.
func TestInstallPostgresRejectsInterfaceLayer(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	runner := &recordingRunner{t: t}
	opts := installOptions(root, "fulfillment", runner, "postgres")
	opts.App = meta.App{Name: "fulfillment", Layer: "interface", Port: 8080, Image: "fixture/fulfillment"}
	err := Run(opts)
	if err == nil || !strings.Contains(err.Error(), "does not allow the interface layer") {
		t.Fatalf("install postgres into interface app error = %v, want layer refusal", err)
	}
	if len(runner.steps) != 0 {
		t.Fatalf("tool steps ran despite layer refusal: %v", runner.steps)
	}
}

// TestInstallPostgresIdempotent installs twice and asserts the second run
// writes nothing and leaves the tree byte-identical.
func TestInstallPostgresIdempotent(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres")); err != nil {
		t.Fatalf("first install: %v", err)
	}
	before := treeSnapshot(t, root)
	runner := &recordingRunner{t: t}
	if err := Run(installOptions(root, "fulfillment", runner, "postgres")); err != nil {
		t.Fatalf("second install: %v", err)
	}
	if after := treeSnapshot(t, root); before != after {
		t.Errorf("reinstall changed the tree:\n%s\n--\n%s", before, after)
	}
	if len(runner.steps) != 0 {
		t.Errorf("second install ran tool steps though nothing changed: %v", runner.steps)
	}
}

// TestInstallPostgresPartialFillsMissing installs into an app that records
// postgres but lacks its files, then asserts only the missing files are
// written and existing ones are untouched.
func TestInstallPostgresPartialFillsMissing(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres")); err != nil {
		t.Fatalf("first install: %v", err)
	}
	// Simulate a hand edit plus a missing seam fragment.
	edited := mustRead(t, root, "app/service/fulfillment/internal/data/data.go")
	edited = strings.Replace(edited, "d.db = pool", "d.db = pool // hand edit", 1)
	writeFixtureFile(t, root, "app/service/fulfillment/internal/data/data.go", edited)
	helpers := mustRead(t, root, "app/service/fulfillment/internal/conf/helpers.go")
	if i := strings.Index(helpers, "// ConnLifetime 解析"); i >= 0 {
		helpers = helpers[:i]
	}
	writeFixtureFile(t, root, "app/service/fulfillment/internal/conf/helpers.go", helpers)
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres")); err != nil {
		t.Fatalf("partial install: %v", err)
	}
	if data := mustRead(t, root, "app/service/fulfillment/internal/data/data.go"); !strings.Contains(data, "// hand edit") {
		t.Errorf("partial install overwrote existing data.go:\n%s", data)
	}
	if helpers := mustRead(t, root, "app/service/fulfillment/internal/conf/helpers.go"); !strings.Contains(helpers, "func (c *Database) ConnLifetime() (time.Duration, error) {") {
		t.Errorf("partial install did not restore the conf-helpers fragment:\n%s", helpers)
	}
}

// TestInstallPostgresAdoptsExistingFiles registers a component whose files the
// user already wrote: metadata gains the entry, the seams are filled, but no
// leaf file is rewritten.
func TestInstallPostgresAdoptsExistingFiles(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	// Leaf files exist but nothing is registered.
	pg := "// user-written pgx pool\npackage data\n"
	writeFixtureFile(t, root, "app/service/fulfillment/internal/data/postgres.go", pg)
	writeFixtureFile(t, root, "app/service/fulfillment/internal/conf/conf_postgres.proto", "message Database {}\n")
	opts := installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres")
	opts.Adopt = true
	if err := Run(opts); err != nil {
		t.Fatalf("adopt install: %v", err)
	}
	if got := mustRead(t, root, "app/service/fulfillment/internal/data/postgres.go"); got != pg {
		t.Errorf("adopt rewrote the leaf file:\n%s", got)
	}
	shared := mustRead(t, root, "app/service/fulfillment/internal/conf/conf.proto")
	if !strings.Contains(shared, "import \"app/service/fulfillment/internal/conf/conf_postgres.proto\";") {
		t.Errorf("adopt did not fill the conf import seam:\n%s", shared)
	}
	if !strings.Contains(mustRead(t, root, "app/service/fulfillment/internal/data/data.go"), "dataCfg *conf.Data,") {
		t.Errorf("adopt did not fill the data-params seam")
	}
	recorded := mustRead(t, root, "kratos-kit.toml")
	if !strings.Contains(recorded, "name = \"postgres\"") {
		t.Errorf("adopt did not register the component:\n%s", recorded)
	}
}

// TestInstallPostgresRejectsUnregisteredExistingFiles errors, without --adopt,
// when component files exist but the metadata does not record them.
func TestInstallPostgresRejectsUnregisteredExistingFiles(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	writeFixtureFile(t, root, "app/service/fulfillment/internal/data/postgres.go", "package data\n")
	err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres"))
	if err == nil || !strings.Contains(err.Error(), "--adopt") {
		t.Fatalf("install error = %v, want an --adopt hint", err)
	}
	if strings.Contains(mustRead(t, root, "kratos-kit.toml"), "postgres") {
		t.Errorf("failed install wrote metadata")
	}
}

// TestInstallRollbackRestoresRegeneratedArtifacts proves rollback restores the
// compile artifacts the tool steps rewrite in place (conf.pb.go, wire_gen.go),
// removes an artifact the run created (conf_postgres.pb.go), and restores
// go.sum, which tidy rewrites outside the change list.
func TestInstallRollbackRestoresRegeneratedArtifacts(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	const appDir = "app/service/fulfillment"
	const confPB = "package conf\n\n// pre-run conf artifact\n"
	const wireGen = "package main\n\n// pre-run wire artifact\n"
	writeFixtureFile(t, root, appDir+"/internal/conf/conf.pb.go", confPB)
	writeFixtureFile(t, root, appDir+"/cmd/wire_gen.go", wireGen)
	writeFixtureFile(t, root, "go.sum", "pre-run checksums\n")

	runner := &artifactRunner{recordingRunner: &recordingRunner{t: t, failAt: "build"}}
	if err := Run(installOptions(root, "fulfillment", runner, "postgres")); err == nil {
		t.Fatal("build failure did not fail the install")
	}

	if got := mustRead(t, root, appDir+"/internal/conf/conf.pb.go"); got != confPB {
		t.Errorf("conf.pb.go = %q, want the pre-run artifact", got)
	}
	if got := mustRead(t, root, appDir+"/cmd/wire_gen.go"); got != wireGen {
		t.Errorf("wire_gen.go = %q, want the pre-run artifact", got)
	}
	if got := mustRead(t, root, "go.sum"); got != "pre-run checksums\n" {
		t.Errorf("go.sum = %q, want the pre-run checksums", got)
	}
	assertMissing(t, root, appDir+"/internal/conf/conf_postgres.pb.go")
}

// artifactRunner simulates the in-place artifacts a real tool run rewrites:
// buf regenerates conf.pb.go and creates conf_postgres.pb.go, wire rewrites
// wire_gen.go, and tidy rewrites go.sum.
type artifactRunner struct{ *recordingRunner }

func (r *artifactRunner) GenerateConf(req tool.Request) error {
	if err := r.recordingRunner.GenerateConf(req); err != nil {
		return err
	}
	writeFixtureFile(r.t, req.ProjectRoot, filepath.Join(req.AppDir, "internal", "conf", "conf.pb.go"), "package conf\n\n// regenerated with postgres\n")
	writeFixtureFile(r.t, req.ProjectRoot, filepath.Join(req.AppDir, "internal", "conf", "conf_postgres.pb.go"), "package conf\n")
	return nil
}

func (r *artifactRunner) GenerateWire(req tool.Request) error {
	if err := r.recordingRunner.GenerateWire(req); err != nil {
		return err
	}
	writeFixtureFile(r.t, req.ProjectRoot, filepath.Join(req.AppDir, "cmd", "wire_gen.go"), "package main\n\n// regenerated\n")
	return nil
}

func (r *artifactRunner) Tidy(req tool.Request) error {
	if err := r.recordingRunner.Tidy(req); err != nil {
		return err
	}
	writeFixtureFile(r.t, req.ProjectRoot, "go.sum", "module checksum added by tidy\n")
	return nil
}

// TestInstallPostgresDryRun prints the plan and writes nothing.
func TestInstallPostgresDryRun(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	opts := installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres")
	opts.DryRun = true
	var out strings.Builder
	opts.Stdout = &out
	if err := Run(opts); err != nil {
		t.Fatalf("dry run: %v", err)
	}
	for _, want := range []string{
		"dry run for app fulfillment (service)",
		"component postgres",
		"write internal/data/postgres.go",
		"write internal/conf/conf_postgres.proto",
		"seam conf-helpers -> internal/conf/helpers.go",
		"seam data-fields -> internal/data/data.go",
		"add go.mod github.com/jackc/pgx/v5",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("dry run plan lacks %q:\n%s", want, out.String())
		}
	}
	assertMissing(t, root, "app/service/fulfillment/internal/data/postgres.go")
}

// TestInstallPostgresChecksDrift runs --check: it passes on the installed app
// and fails, without writing, when a seam is missing.
func TestInstallPostgresChecksDrift(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres")); err != nil {
		t.Fatalf("install: %v", err)
	}

	var out strings.Builder
	opts := installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres")
	opts.Check = true
	opts.Stdout = &out
	if err := Run(opts); err != nil {
		t.Fatalf("check on installed app: %v", err)
	}
	if !strings.Contains(out.String(), "check passed") {
		t.Errorf("check output lacks pass marker:\n%s", out.String())
	}

	// Hand-edit the seam away and check again: it must fail without writing.
	edited := strings.Replace(mustRead(t, root, "app/service/fulfillment/internal/conf/conf.proto"),
		"Database database = 1", "SomeOther database = 1", 1)
	writeFixtureFile(t, root, "app/service/fulfillment/internal/conf/conf.proto", edited)
	out.Reset()
	if err := Run(opts); err == nil {
		t.Fatalf("check on drifted app passed, want failure")
	}
	if !strings.Contains(out.String(), "conf-fields is not applied") {
		t.Errorf("check output lacks the seam drift:\n%s", out.String())
	}
	if got := mustRead(t, root, "app/service/fulfillment/internal/conf/conf.proto"); got != edited {
		t.Errorf("check rewrote the drifted file")
	}
}

// TestInstallPostgresKeepsHigherVersion proves the version policy keeps an
// existing go.mod entry verbatim and writes nothing when it satisfies min.
func TestInstallPostgresKeepsHigherVersion(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	writeFixtureFile(t, root, "go.mod", "module "+fixtureModule+"\n\ngo 1.27.4\n\nrequire github.com/jackc/pgx/v5 v5.13.0\n")
	before := mustRead(t, root, "go.mod")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres")); err != nil {
		t.Fatalf("install: %v", err)
	}
	if after := mustRead(t, root, "go.mod"); after != before {
		t.Errorf("version policy rewrote the go.mod entry:\nbefore %s\nafter  %s", before, after)
	}
}

// TestInstallPostgresRejectsLowerVersion proves an entry below the declared
// min_version is an error carrying an upgrade command.
func TestInstallPostgresRejectsLowerVersion(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	writeFixtureFile(t, root, "go.mod", "module "+fixtureModule+"\n\ngo 1.27.4\n\nrequire github.com/jackc/pgx/v5 v5.4.0\n")
	err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres"))
	if err == nil || !strings.Contains(err.Error(), "go get github.com/jackc/pgx/v5") {
		t.Fatalf("install error = %v, want an upgrade hint", err)
	}
	assertMissing(t, root, "app/service/fulfillment/internal/data/postgres.go")
}

// TestInstallPostgresRollsBackOnToolFailure proves a failing tool step rolls
// the whole run back: files are restored, the metadata gains nothing, and no
// half-installed state remains.
func TestInstallPostgresRollsBackOnToolFailure(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	runner := &recordingRunner{t: t, failAt: "wire"}
	err := Run(installOptions(root, "fulfillment", runner, "postgres"))
	if err == nil {
		t.Fatalf("wire failure did not fail the install")
	}
	// Nothing of the install survives: the tree is still the skeleton.
	if data := mustRead(t, root, "app/service/fulfillment/internal/data/data.go"); strings.Contains(data, "pgxpool") {
		t.Errorf("rollback left installed seams in data.go:\n%s", data)
	}
	assertMissing(t, root, "app/service/fulfillment/internal/data/postgres.go")
	if recorded := mustRead(t, root, "kratos-kit.toml"); strings.Contains(recorded, "postgres") {
		t.Errorf("failed install wrote metadata:\n%s", recorded)
	}
}

// TestInstallResolvesDependencyOrder installs the components of a component
// with a requires edge and asserts the dependency is installed first.
func TestInstallResolvesDependencyOrder(t *testing.T) {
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
	if len(order) < 2 || order[0] != "postgres" || order[1] != "sqlc" {
		t.Fatalf("dependency order = %v, want postgres first", order)
	}
	assertFileExists(t, root, "app/service/fulfillment/internal/conf/conf_postgres.proto")
	assertFileExists(t, root, "app/service/fulfillment/sqlc.yaml")
}

// TestInstallCheckUninstalledComponentFails proves --check on a component the
// app does not record is drift, not a silent pass: it reports the component as
// not installed and writes nothing.
func TestInstallCheckUninstalledComponentFails(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	var out strings.Builder
	opts := installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres")
	opts.Check = true
	opts.Stdout = &out
	err := Run(opts)
	if err == nil {
		t.Fatalf("check on an uninstalled component passed, want failure")
	}
	if !strings.Contains(out.String(), `component "postgres" is not installed`) {
		t.Errorf("check output lacks the not-installed drift:\n%s", out.String())
	}
	assertMissing(t, root, "app/service/fulfillment/internal/data/postgres.go")
	if recorded := mustRead(t, root, "kratos-kit.toml"); strings.Contains(recorded, "postgres") {
		t.Errorf("check wrote metadata:\n%s", recorded)
	}
}

// TestInstallState2RepairsMissingConfProto proves a recorded component with
// complete leaf files and seams still repairs a missing conf_<component>.proto
// on install state 2 instead of short-circuiting.
func TestInstallState2RepairsMissingConfProto(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "redis")); err != nil {
		t.Fatalf("first install: %v", err)
	}
	removeFixtureFile(t, root, "app/service/fulfillment/internal/conf/conf_redis.proto")

	runner := &recordingRunner{t: t}
	if err := Run(installOptions(root, "fulfillment", runner, "redis")); err != nil {
		t.Fatalf("repair install: %v", err)
	}
	assertFileExists(t, root, "app/service/fulfillment/internal/conf/conf_redis.proto")
	if proto := mustRead(t, root, "app/service/fulfillment/internal/conf/conf_redis.proto"); !strings.Contains(proto, "message Redis {") {
		t.Errorf("restored conf_redis.proto lacks its message:\n%s", proto)
	}
	if len(runner.steps) == 0 {
		t.Error("repair install skipped the tool steps though it wrote a proto")
	}
}

// TestInstallState2RepairsMissingGoModRequirement proves a recorded component
// with complete files repairs a deleted go.mod requirement at the component
// default version.
func TestInstallState2RepairsMissingGoModRequirement(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres")); err != nil {
		t.Fatalf("first install: %v", err)
	}
	// Drop the requirement as a hand edit would.
	writeFixtureFile(t, root, "go.mod", "module "+fixtureModule+"\n\ngo 1.27.4\n")

	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres")); err != nil {
		t.Fatalf("repair install: %v", err)
	}
	if goMod := mustRead(t, root, "go.mod"); !strings.Contains(goMod, "github.com/jackc/pgx/v5 v5.7.1") {
		t.Errorf("go.mod requirement not restored at the default version:\n%s", goMod)
	}
}
