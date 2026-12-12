package install

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/component"
)

// TestRedisManifestShape proves the redis manifest declares the documented
// contract: data category, both layers, no requires, no generator, and the
// go-redis module with its default and minimum.
func TestRedisManifestShape(t *testing.T) {
	cat := &component.EmbeddedCatalog{}
	m, err := cat.Manifest("redis")
	if err != nil {
		t.Fatalf("redis manifest: %v", err)
	}
	if m.Category != "data" {
		t.Errorf("category = %q, want data", m.Category)
	}
	if len(m.Layers) != 2 || m.Layers[0] != "service" || m.Layers[1] != "interface" {
		t.Errorf("layers = %v, want [service interface]", m.Layers)
	}
	if len(m.Requires) != 0 {
		t.Errorf("requires = %v, want none", m.Requires)
	}
	if m.Generator != "" {
		t.Errorf("generator = %q, want none (gen data must not dispatch on redis)", m.Generator)
	}
	found := false
	for _, mod := range m.Modules {
		if mod.Path == "github.com/redis/go-redis/v9" {
			found = true
			if mod.Default != "v9.7.0" || mod.Min != "v9.6.0" {
				t.Errorf("go-redis versions = %q default / %q min, want v9.7.0 / v9.6.0", mod.Default, mod.Min)
			}
		}
	}
	if !found {
		t.Errorf("manifest declares no go-redis module")
	}
	// Data.Redis keeps number 2 beside postgres's Database = 1.
	var dataField *component.ProtoField
	for i := range m.ProtoFields {
		if m.ProtoFields[i].Message == "Data" && m.ProtoFields[i].Name == "redis" {
			dataField = &m.ProtoFields[i]
		}
	}
	if dataField == nil || dataField.Type != "Redis" || dataField.Number != 2 {
		t.Fatalf("Data.redis proto field = %+v, want Redis = 2", dataField)
	}
}

// TestInstallRedisFresh installs redis into a service app and asserts the
// whole write set: the client file, the Redis message, the shared conf.proto
// seams, config.yaml data section, the wire params, go.mod, metadata, and the
// tool step order — the same four-state engine postgres proved, for the
// component that both layers accept.
func TestInstallRedisFresh(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	runner := &recordingRunner{t: t}
	if err := Run(installOptions(root, "fulfillment", runner, "redis")); err != nil {
		t.Fatalf("install redis: %v", err)
	}

	// Component-owned file.
	assertFileExists(t, root, "app/service/fulfillment/internal/data/redis.go")
	redisGo := mustRead(t, root, "app/service/fulfillment/internal/data/redis.go")
	for _, want := range []string{
		"github.com/redis/go-redis/v9",
		"func newRedisClient",
	} {
		if !strings.Contains(redisGo, want) {
			t.Errorf("redis.go lacks %q:\n%s", want, redisGo)
		}
	}

	// Component conf proto carries only the message body over the kit header.
	assertFileExists(t, root, "app/service/fulfillment/internal/conf/conf_redis.proto")
	pg := mustRead(t, root, "app/service/fulfillment/internal/conf/conf_redis.proto")
	for _, want := range []string{
		"syntax = \"proto3\";",
		"package fulfillment.conf.v1;",
		"message Redis {",
		"string addr = 1 [(buf.validate.field).string.min_len = 1];",
		"int32 db = 2 [(buf.validate.field).int32.gte = 0];",
		"int32 pool_size = 6 [(buf.validate.field).int32.gte = 1];",
	} {
		if !strings.Contains(pg, want) {
			t.Errorf("conf_redis.proto lacks %q:\n%s", want, pg)
		}
	}

	// Shared conf.proto seams: import line and Redis field (number 2, beside
	// postgres's Database = 1).
	shared := mustRead(t, root, "app/service/fulfillment/internal/conf/conf.proto")
	for _, want := range []string{
		"import \"app/service/fulfillment/internal/conf/conf_redis.proto\";",
		"Data data = 2 [(buf.validate.field).required = true];",
		"Redis redis = 2 [(buf.validate.field).required = true];",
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
		"rdb *redis.Client",
		"dataCfg *conf.Data,",
		"if dataCfg == nil {",
		`errors.New("data: configs/config.yaml 缺少 data 段")`,
		"if dataCfg.Redis != nil && dataCfg.Redis.Addr != \"\" {",
		"if d.rdb != nil {",
		"_ = d.rdb.Close()",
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
	// variable is FULFILLMENT_DATA_REDIS_ADDR, and env.NewSource strips the
	// prefix before resolving ${DATA_REDIS_ADDR:...}.
	config := mustRead(t, root, "app/service/fulfillment/configs/config.yaml")
	for _, want := range []string{
		"  # kratos-kit:config-data",
		"FULFILLMENT_DATA_REDIS_ADDR",
		`"${DATA_REDIS_ADDR:127.0.0.1:6379}"`,
	} {
		if !strings.Contains(config, want) {
			t.Errorf("config.yaml lacks %q:\n%s", want, config)
		}
	}

	// Metadata records the component, written last.
	recorded := mustRead(t, root, "kratos-kit.toml")
	if !strings.Contains(recorded, "[[app.component]]\nname = \"redis\"\nsource = \"embedded\"") {
		t.Errorf("metadata lacks the redis entry:\n%s", recorded)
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

// TestInstallRedisIntoInterfaceApp proves the layer matrix: redis declares
// both layers, so the same install succeeds into an interface app and writes
// the same seams (contrast: postgres is refused there).
func TestInstallRedisIntoInterfaceApp(t *testing.T) {
	root := newFixtureInterfaceApp(t, "staff")
	runner := &recordingRunner{t: t}
	if err := Run(installOptions(root, "staff", runner, "redis")); err != nil {
		t.Fatalf("install redis into interface app: %v", err)
	}

	assertFileExists(t, root, "app/interface/staff/internal/data/redis.go")
	pg := mustRead(t, root, "app/interface/staff/internal/conf/conf_redis.proto")
	if !strings.Contains(pg, "package staff.conf.v1;") || !strings.Contains(pg, "message Redis {") {
		t.Errorf("conf_redis.proto header/body wrong:\n%s", pg)
	}
	shared := mustRead(t, root, "app/interface/staff/internal/conf/conf.proto")
	for _, want := range []string{
		"import \"app/interface/staff/internal/conf/conf_redis.proto\";",
		"Data data = 2 [(buf.validate.field).required = true];",
		"Redis redis = 2 [(buf.validate.field).required = true];",
	} {
		if !strings.Contains(shared, want) {
			t.Errorf("interface conf.proto lacks %q:\n%s", want, shared)
		}
	}
	if data := mustRead(t, root, "app/interface/staff/internal/data/data.go"); !strings.Contains(data, "dataCfg *conf.Data,") {
		t.Errorf("interface data.go data-params seam not applied:\n%s", data)
	}
	config := mustRead(t, root, "app/interface/staff/configs/config.yaml")
	for _, want := range []string{"STAFF_DATA_REDIS_ADDR", `"${DATA_REDIS_ADDR:127.0.0.1:6379}"`} {
		if !strings.Contains(config, want) {
			t.Errorf("interface config.yaml lacks %q:\n%s", want, config)
		}
	}
	if wire := mustRead(t, root, "app/interface/staff/cmd/wire.go"); !strings.Contains(wire, "dataCfg *conf.Data,") {
		t.Errorf("interface wire.go signature unchanged:\n%s", wire)
	}
	if recorded := mustRead(t, root, "kratos-kit.toml"); !strings.Contains(recorded, "name = \"redis\"") {
		t.Errorf("metadata lacks the redis entry:\n%s", recorded)
	}
}

// TestInstallPostgresRefusedOnInterface is the contrast half of the layer
// matrix: postgres is service-only, so the same interface app refuses it.
func TestInstallPostgresRefusedOnInterface(t *testing.T) {
	root := newFixtureInterfaceApp(t, "staff")
	err := Run(installOptions(root, "staff", &recordingRunner{t: t}, "postgres"))
	if err == nil || !strings.Contains(err.Error(), "does not allow the interface layer") {
		t.Fatalf("install postgres into interface app error = %v, want layer refusal", err)
	}
}

// TestInstallRedisIdempotent installs twice and asserts the second run writes
// nothing and leaves the tree byte-identical.
func TestInstallRedisIdempotent(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "redis")); err != nil {
		t.Fatalf("first install: %v", err)
	}
	before := treeSnapshot(t, root)
	runner := &recordingRunner{t: t}
	if err := Run(installOptions(root, "fulfillment", runner, "redis")); err != nil {
		t.Fatalf("second install: %v", err)
	}
	if after := treeSnapshot(t, root); before != after {
		t.Errorf("reinstall changed the tree:\n%s\n--\n%s", before, after)
	}
	if len(runner.steps) != 0 {
		t.Errorf("second install ran tool steps though nothing changed: %v", runner.steps)
	}
}

// TestInstallRedisPartialFillsMissing installs into an app that records
// redis but lacks its leaf file, then asserts existing files stay untouched
// and the missing one is written.
func TestInstallRedisPartialFillsMissing(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "redis")); err != nil {
		t.Fatalf("first install: %v", err)
	}
	edited := mustRead(t, root, "app/service/fulfillment/internal/data/data.go")
	edited = strings.Replace(edited, "d.rdb.Close()", "d.rdb.Close() // hand edit", 1)
	writeFixtureFile(t, root, "app/service/fulfillment/internal/data/data.go", edited)
	removeFixtureFile(t, root, "app/service/fulfillment/internal/data/redis.go")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "redis")); err != nil {
		t.Fatalf("partial install: %v", err)
	}
	if data := mustRead(t, root, "app/service/fulfillment/internal/data/data.go"); !strings.Contains(data, "// hand edit") {
		t.Errorf("partial install overwrote existing data.go:\n%s", data)
	}
	assertFileExists(t, root, "app/service/fulfillment/internal/data/redis.go")
}

// TestInstallRedisAdoptsExistingFiles registers a component whose leaf file
// the user already wrote: metadata gains the entry and the seams are filled,
// but the leaf file is never rewritten.
func TestInstallRedisAdoptsExistingFiles(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	pg := "// user-written redis client\npackage data\n"
	writeFixtureFile(t, root, "app/service/fulfillment/internal/data/redis.go", pg)
	writeFixtureFile(t, root, "app/service/fulfillment/internal/conf/conf_redis.proto", "message Redis {}\n")
	opts := installOptions(root, "fulfillment", &recordingRunner{t: t}, "redis")
	opts.Adopt = true
	if err := Run(opts); err != nil {
		t.Fatalf("adopt install: %v", err)
	}
	if got := mustRead(t, root, "app/service/fulfillment/internal/data/redis.go"); got != pg {
		t.Errorf("adopt rewrote the leaf file:\n%s", got)
	}
	shared := mustRead(t, root, "app/service/fulfillment/internal/conf/conf.proto")
	if !strings.Contains(shared, "import \"app/service/fulfillment/internal/conf/conf_redis.proto\";") {
		t.Errorf("adopt did not fill the conf import seam:\n%s", shared)
	}
	if !strings.Contains(mustRead(t, root, "app/service/fulfillment/internal/data/data.go"), "dataCfg *conf.Data,") {
		t.Errorf("adopt did not fill the data-params seam")
	}
	if recorded := mustRead(t, root, "kratos-kit.toml"); !strings.Contains(recorded, "name = \"redis\"") {
		t.Errorf("adopt did not register the component:\n%s", recorded)
	}
}

// TestInstallRedisRejectsUnregisteredExistingFiles errors, without --adopt,
// when component files exist but the metadata does not record them.
func TestInstallRedisRejectsUnregisteredExistingFiles(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	writeFixtureFile(t, root, "app/service/fulfillment/internal/data/redis.go", "package data\n")
	err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "redis"))
	if err == nil || !strings.Contains(err.Error(), "--adopt") {
		t.Fatalf("install error = %v, want an --adopt hint", err)
	}
	if strings.Contains(mustRead(t, root, "kratos-kit.toml"), "redis") {
		t.Errorf("failed install wrote metadata")
	}
}

// TestInstallRedisDryRun prints the plan and writes nothing.
func TestInstallRedisDryRun(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	opts := installOptions(root, "fulfillment", &recordingRunner{t: t}, "redis")
	opts.DryRun = true
	var out strings.Builder
	opts.Stdout = &out
	if err := Run(opts); err != nil {
		t.Fatalf("dry run: %v", err)
	}
	for _, want := range []string{
		"dry run for app fulfillment (service)",
		"component redis",
		"write internal/data/redis.go",
		"write internal/conf/conf_redis.proto",
		"seam data-fields -> internal/data/data.go",
		"add go.mod github.com/redis/go-redis/v9",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("dry run plan lacks %q:\n%s", want, out.String())
		}
	}
	assertMissing(t, root, "app/service/fulfillment/internal/data/redis.go")
}

// TestInstallRedisChecksDrift runs --check: it passes on the installed app
// and fails, without writing, when a seam is missing.
func TestInstallRedisChecksDrift(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "redis")); err != nil {
		t.Fatalf("install: %v", err)
	}

	var out strings.Builder
	opts := installOptions(root, "fulfillment", &recordingRunner{t: t}, "redis")
	opts.Check = true
	opts.Stdout = &out
	if err := Run(opts); err != nil {
		t.Fatalf("check on installed app: %v", err)
	}
	if !strings.Contains(out.String(), "check passed") {
		t.Errorf("check output lacks pass marker:\n%s", out.String())
	}

	edited := strings.Replace(mustRead(t, root, "app/service/fulfillment/internal/conf/conf.proto"),
		"Redis redis = 2", "SomeOther redis = 2", 1)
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

// TestInstallRedisKeepsHigherVersion proves the version policy keeps an
// existing go.mod entry verbatim and writes nothing when it satisfies min.
func TestInstallRedisKeepsHigherVersion(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	writeFixtureFile(t, root, "go.mod", "module "+fixtureModule+"\n\ngo 1.27.4\n\nrequire github.com/redis/go-redis/v9 v9.7.0\n")
	before := mustRead(t, root, "go.mod")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "redis")); err != nil {
		t.Fatalf("install: %v", err)
	}
	if after := mustRead(t, root, "go.mod"); after != before {
		t.Errorf("version policy rewrote the go.mod entry:\nbefore %s\nafter  %s", before, after)
	}
}

// TestInstallRedisRejectsLowerVersion proves an entry below the declared
// min_version is an error carrying an upgrade command.
func TestInstallRedisRejectsLowerVersion(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	writeFixtureFile(t, root, "go.mod", "module "+fixtureModule+"\n\ngo 1.27.4\n\nrequire github.com/redis/go-redis/v9 v9.5.0\n")
	err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "redis"))
	if err == nil || !strings.Contains(err.Error(), "go get github.com/redis/go-redis/v9") {
		t.Fatalf("install error = %v, want an upgrade hint", err)
	}
	assertMissing(t, root, "app/service/fulfillment/internal/data/redis.go")
}

// TestInstallRedisRollsBackOnToolFailure proves a failing tool step rolls
// the whole run back: files are restored, the metadata gains nothing, and no
// half-installed state remains.
func TestInstallRedisRollsBackOnToolFailure(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	runner := &recordingRunner{t: t, failAt: "wire"}
	err := Run(installOptions(root, "fulfillment", runner, "redis"))
	if err == nil {
		t.Fatalf("wire failure did not fail the install")
	}
	if data := mustRead(t, root, "app/service/fulfillment/internal/data/data.go"); strings.Contains(data, "redis.Client") {
		t.Errorf("rollback left installed seams in data.go:\n%s", data)
	}
	assertMissing(t, root, "app/service/fulfillment/internal/data/redis.go")
	if recorded := mustRead(t, root, "kratos-kit.toml"); strings.Contains(recorded, "redis") {
		t.Errorf("failed install wrote metadata:\n%s", recorded)
	}
}

// TestInstallRedisKeepsComposeUntouched proves components never own Compose:
// a fixture that carries a deploy tree keeps it byte-identical through the
// install (only the deploy subtree is compared; the install legitimately
// adds its own files elsewhere).
func TestInstallRedisKeepsComposeUntouched(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	writeFixtureFile(t, root, "deploy/compose/services/fulfillment.yml", "services:\n  fulfillment:\n    image: fixture/fulfillment\n")
	writeFixtureFile(t, root, "deploy/docker/fulfillment.Dockerfile", "FROM scratch\n")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "redis")); err != nil {
		t.Fatalf("install: %v", err)
	}
	before := snapshotDir(t, root, "deploy")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "redis")); err != nil {
		t.Fatalf("second install: %v", err)
	}
	if after := snapshotDir(t, root, "deploy"); before != after {
		t.Errorf("install touched the deploy tree:\n%s\n--\n%s", before, after)
	}
	compose := mustRead(t, root, "deploy/compose/services/fulfillment.yml")
	if !strings.Contains(compose, "image: fixture/fulfillment") {
		t.Errorf("compose service changed:\n%s", compose)
	}
}

// snapshotDir renders one subtree as path=hash lines, so ownership tests can
// compare the files an install must never touch.
func snapshotDir(t *testing.T, root, rel string) string {
	t.Helper()
	dir := filepath.Join(root, filepath.FromSlash(rel))
	var b strings.Builder
	var walk func(path string)
	walk = func(path string) {
		entries, err := os.ReadDir(path)
		if err != nil {
			return
		}
		for _, entry := range entries {
			p := filepath.Join(path, entry.Name())
			if entry.IsDir() {
				b.WriteString(p + "/\n")
				walk(p)
				continue
			}
			data, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			b.WriteString(p + "=" + fmt.Sprintf("%x", sha256Hex(data)) + "\n")
		}
	}
	walk(dir)
	return b.String()
}
