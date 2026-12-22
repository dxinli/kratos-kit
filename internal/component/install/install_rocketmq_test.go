package install

import (
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/component/componenttest"
	"github.com/dxinli/kratos-kit/internal/meta"
)

// TestRocketMQManifestShape proves the rocketmq manifest declares the
// documented contract: data category, service and admin layers, no requires,
// no generator, and the v5 client module with its default and minimum.
func TestRocketMQManifestShape(t *testing.T) {
	cat := &component.EmbeddedCatalog{}
	m, err := cat.Manifest("rocketmq")
	if err != nil {
		t.Fatalf("rocketmq manifest: %v", err)
	}
	if m.Category != "data" {
		t.Errorf("category = %q, want data", m.Category)
	}
	if len(m.Layers) != 2 || m.Layers[0] != "service" || m.Layers[1] != "admin" {
		t.Errorf("layers = %v, want [service admin]", m.Layers)
	}
	if len(m.Requires) != 0 {
		t.Errorf("requires = %v, want none", m.Requires)
	}
	if m.Generator != "" {
		t.Errorf("generator = %q, want none", m.Generator)
	}
	found := false
	for _, mod := range m.Modules {
		if mod.Path == "github.com/apache/rocketmq-clients/golang/v5" {
			found = true
			if mod.Default != "v5.1.4" || mod.Min != "v5.1.2" {
				t.Errorf("rocketmq-client versions = %q default / %q min, want v5.1.4 / v5.1.2", mod.Default, mod.Min)
			}
		}
	}
	if !found {
		t.Errorf("manifest declares no rocketmq-clients module")
	}
	var dataField *component.ProtoField
	for i := range m.ProtoFields {
		if m.ProtoFields[i].Message == "Data" && m.ProtoFields[i].Name == "rocketmq" {
			dataField = &m.ProtoFields[i]
		}
	}
	if dataField == nil || dataField.Type != "RocketMQ" || dataField.Number != 3 {
		t.Fatalf("Data.rocketmq proto field = %+v, want RocketMQ = 3", dataField)
	}
	files := map[string]bool{}
	for _, file := range m.Files {
		files[file.Dst] = true
	}
	for _, dst := range []string{"internal/data/rocketmq.go", "internal/data/rocketmq_handlers.go"} {
		if !files[dst] {
			t.Errorf("manifest files lack %s: %v", dst, m.Files)
		}
	}
	seams := map[string]bool{}
	for _, seam := range m.Seams {
		seams[seam.Target+"#"+seam.Marker] = true
	}
	for _, want := range []string{
		"cmd/main.go#app-params",
		"cmd/main.go#app-servers",
		"internal/data/data.go#providers",
	} {
		if !seams[want] {
			t.Errorf("manifest seams lack %s: %v", want, m.Seams)
		}
	}
}

// TestInstallRocketMQFresh installs rocketmq into a service app alone and
// asserts the whole write set: the envelope/producer file, the RocketMQ conf
// message, the on-demand Data message and Bootstrap.data field, the config
// placeholders, the lazy-producer assembly seams, go.mod, metadata and the
// tool step order.
func TestInstallRocketMQFresh(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	runner := &recordingRunner{t: t}
	if err := Run(installOptions(root, "fulfillment", runner, "rocketmq")); err != nil {
		t.Fatalf("install rocketmq: %v", err)
	}

	// Component-owned file: envelope helpers and lazy producer template.
	assertFileExists(t, root, "app/service/fulfillment/internal/data/rocketmq.go")
	src := mustRead(t, root, "app/service/fulfillment/internal/data/rocketmq.go")
	for _, want := range []string{
		"package data",
		"github.com/apache/rocketmq-clients/golang/v5",
		`json:"id"`,
		`json:"type"`,
		`json:"version"`,
		`json:"occurred_at"`,
		`json:"request_id"`,
		`json:"trace_id"`,
		`json:"content_type"`,
		`json:"payload"`,
		"func NewEnvelope(",
		"func (e *Envelope) Marshal() ([]byte, error)",
		"func (e *Envelope) UnmarshalTo(payload proto.Message) error",
		"application/protobuf",
		"application/json",
		"func (p *rocketMQProducer) Publish(ctx context.Context, topic, tag, key string, env *Envelope) error",
		"p.client.Start()",
		"p.client.GracefulStop()",
		"type RocketMQSubscription struct {",
		"Group   string",
		"Topic   string",
		"Tag     string",
		"Handler func(context.Context, *Envelope) error",
		"type RocketMQConsumer struct {",
		"func NewRocketMQConsumer(",
		"func (c *RocketMQConsumer) Start(ctx context.Context) error",
		"func (c *RocketMQConsumer) Stop(",
		"var _ transport.Server = (*RocketMQConsumer)(nil)",
		"rmq.NewPushConsumer",
		"rmq.WithPushSubscriptionExpressions(",
		"rmq.NewFilterExpression(",
		"rmq.WithPushMessageListener(",
		"rmq.FAILURE",
		"rmq.SUCCESS",
		"context.WithCancel(ctx)",
		"GracefulStop()",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("rocketmq.go lacks %q:\n%s", want, src)
		}
	}

	// One-time user subscription stub: NewRocketMQSubscriptions registered via
	// the providers seam; wire injects any biz usecase params the user adds.
	assertFileExists(t, root, "app/service/fulfillment/internal/data/rocketmq_handlers.go")
	stub := mustRead(t, root, "app/service/fulfillment/internal/data/rocketmq_handlers.go")
	for _, want := range []string{
		"package data",
		"func NewRocketMQSubscriptions(",
		") []RocketMQSubscription",
		"return nil",
	} {
		if !strings.Contains(stub, want) {
			t.Errorf("rocketmq_handlers.go lacks %q:\n%s", want, stub)
		}
	}
	if strings.Contains(stub, "newRocketMQSubscriptions") {
		t.Errorf("rocketmq_handlers.go keeps the dead unexported stub:\n%s", stub)
	}

	// Component conf proto carries only the message body over the kit header.
	assertFileExists(t, root, "app/service/fulfillment/internal/conf/conf_rocketmq.proto")
	conf := mustRead(t, root, "app/service/fulfillment/internal/conf/conf_rocketmq.proto")
	for _, want := range []string{
		`syntax = "proto3";`,
		"package fulfillment.conf.v1;",
		"message RocketMQ {",
		"string endpoint = 1 [(buf.validate.field).string.min_len = 1];",
		"string access_key = 2 [(buf.validate.field).string.min_len = 1];",
		"string access_secret = 3 [(buf.validate.field).string.min_len = 1];",
		"string namespace = 4;",
	} {
		if !strings.Contains(conf, want) {
			t.Errorf("conf_rocketmq.proto lacks %q:\n%s", want, conf)
		}
	}

	// Shared conf.proto seam: import, on-demand Data message, required field
	// number 3 and the required Bootstrap.data field.
	shared := mustRead(t, root, "app/service/fulfillment/internal/conf/conf.proto")
	for _, want := range []string{
		`import "app/service/fulfillment/internal/conf/conf_rocketmq.proto";`,
		"message Data {",
		"Data data = 2 [(buf.validate.field).required = true];",
		"RocketMQ rocketmq = 3 [(buf.validate.field).required = true];",
	} {
		if !strings.Contains(shared, want) {
			t.Errorf("conf.proto lacks %q:\n%s", want, shared)
		}
	}

	// Assembly seams in data.go: producer assembly, consumer providers and the
	// one-time subscription stub provider.
	data := mustRead(t, root, "app/service/fulfillment/internal/data/data.go")
	for _, want := range []string{
		"rocketmq *rocketMQProducer",
		"dataCfg *conf.Data,",
		"d.rocketmq = newRocketMQProducer(dataCfg.Rocketmq)",
		"if d.rocketmq != nil {",
		"_ = d.rocketmq.Close()",
		"NewRocketMQConsumer,",
		"NewRocketMQSubscriptions,",
	} {
		if !strings.Contains(data, want) {
			t.Errorf("data.go lacks %q:\n%s", want, data)
		}
	}

	// wireApp gains the data param; main passes bc.Data and wires the
	// consumer through app-params and app-servers into kratos.Server(...).
	wire := mustRead(t, root, "app/service/fulfillment/cmd/wire.go")
	for _, want := range []string{"func wireApp(", "dataCfg *conf.Data,", "cfg *conf.Server"} {
		if !strings.Contains(wire, want) {
			t.Errorf("wire.go lacks %q:\n%s", want, wire)
		}
	}
	main := mustRead(t, root, "app/service/fulfillment/cmd/main.go")
	for _, want := range []string{
		"wireApp(",
		"bc.Data,",
		"bc.Server, logger",
		"func newApp(\n\tlogger *slog.Logger,\n\tgs *kgrpc.Server,\n\t_ *data.Data,\n\t// kratos-kit:app-params\n\trocketmqConsumer *data.RocketMQConsumer,",
		"kratos.Server(\n\t\t\tgs,\n\t\t\t// kratos-kit:app-servers\n\t\t\trocketmqConsumer,",
	} {
		if !strings.Contains(main, want) {
			t.Errorf("main.go lacks %q:\n%s", want, main)
		}
	}

	// config.yaml gains the data root key and the four env placeholders.
	config := mustRead(t, root, "app/service/fulfillment/configs/config.yaml")
	for _, want := range []string{
		"data:",
		"  # kratos-kit:config-data",
		"rocketmq:",
		"FULFILLMENT_DATA_ROCKETMQ_*",
		"FULFILLMENT_DATA_ROCKETMQ_ENDPOINT",
		"FULFILLMENT_DATA_ROCKETMQ_ACCESS_KEY",
		`"${DATA_ROCKETMQ_ENDPOINT:127.0.0.1:8081}"`,
		`"${DATA_ROCKETMQ_ACCESS_KEY:}"`,
		`"${DATA_ROCKETMQ_ACCESS_SECRET:}"`,
		`"${DATA_ROCKETMQ_NAMESPACE:}"`,
	} {
		if !strings.Contains(config, want) {
			t.Errorf("config.yaml lacks %q:\n%s", want, config)
		}
	}

	// go.mod gains the client module at the default version.
	goMod := mustRead(t, root, "go.mod")
	if !strings.Contains(goMod, "github.com/apache/rocketmq-clients/golang/v5 v5.1.4") {
		t.Errorf("go.mod lacks rocketmq-clients v5.1.4:\n%s", goMod)
	}

	// Metadata records the component, written last.
	recorded := mustRead(t, root, "kratos-kit.toml")
	if !strings.Contains(recorded, "[[app.component]]\nname = \"rocketmq\"\nsource = \"embedded\"") {
		t.Errorf("metadata lacks the rocketmq entry:\n%s", recorded)
	}

	// Tool steps in the documented order.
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

// TestInstallRocketMQIntoInterfaceRefused proves the layer matrix: rocketmq
// allows service and admin only, so an interface app refuses it without
// writing anything.
func TestInstallRocketMQIntoInterfaceRefused(t *testing.T) {
	root := newFixtureInterfaceApp(t, "staff")
	before := treeSnapshot(t, root)
	runner := &recordingRunner{t: t}
	err := Run(installOptions(root, "staff", runner, "rocketmq"))
	if err == nil || !strings.Contains(err.Error(), "does not allow the interface layer") {
		t.Fatalf("install rocketmq into interface app error = %v, want layer refusal", err)
	}
	if after := treeSnapshot(t, root); before != after {
		t.Errorf("layer-refused install changed the tree:\n%s\n--\n%s", before, after)
	}
	if len(runner.steps) != 0 {
		t.Errorf("layer-refused install ran tool steps: %v", runner.steps)
	}
}

// TestInstallRocketMQAdminApp proves rocketmq installs identically into an
// admin app: admin-relative paths and conf import, the same data seams, and
// the app-params / app-servers lifecycle seams.
func TestInstallRocketMQAdminApp(t *testing.T) {
	root := newFixtureAdminApp(t, "fulfillment")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "rocketmq")); err != nil {
		t.Fatalf("install rocketmq into admin app: %v", err)
	}

	for _, rel := range []string{
		"app/admin/fulfillment/internal/data/rocketmq.go",
		"app/admin/fulfillment/internal/data/rocketmq_handlers.go",
		"app/admin/fulfillment/internal/conf/conf_rocketmq.proto",
	} {
		assertFileExists(t, root, rel)
	}
	shared := mustRead(t, root, "app/admin/fulfillment/internal/conf/conf.proto")
	for _, want := range []string{
		`import "app/admin/fulfillment/internal/conf/conf_rocketmq.proto";`,
		"message Data {",
		"Data data = 2 [(buf.validate.field).required = true];",
		"RocketMQ rocketmq = 3 [(buf.validate.field).required = true];",
	} {
		if !strings.Contains(shared, want) {
			t.Errorf("admin conf.proto lacks %q:\n%s", want, shared)
		}
	}
	main := mustRead(t, root, "app/admin/fulfillment/cmd/main.go")
	for _, want := range []string{
		"// kratos-kit:app-params\n\trocketmqConsumer *data.RocketMQConsumer,",
		"// kratos-kit:app-servers\n\t\t\trocketmqConsumer,",
	} {
		if !strings.Contains(main, want) {
			t.Errorf("admin main.go lacks %q:\n%s", want, main)
		}
	}
	data := mustRead(t, root, "app/admin/fulfillment/internal/data/data.go")
	for _, want := range []string{
		"rocketmq *rocketMQProducer",
		"NewRocketMQConsumer,",
		"NewRocketMQSubscriptions,",
	} {
		if !strings.Contains(data, want) {
			t.Errorf("admin data.go lacks %q:\n%s", want, data)
		}
	}
	config := mustRead(t, root, "app/admin/fulfillment/configs/config.yaml")
	for _, want := range []string{
		"rocketmq:",
		"FULFILLMENT_DATA_ROCKETMQ_*",
		`"${DATA_ROCKETMQ_ENDPOINT:127.0.0.1:8081}"`,
	} {
		if !strings.Contains(config, want) {
			t.Errorf("admin config.yaml lacks %q:\n%s", want, config)
		}
	}
	recorded := mustRead(t, root, "kratos-kit.toml")
	if !strings.Contains(recorded, "layer = \"admin\"") || !strings.Contains(recorded, "name = \"rocketmq\"") {
		t.Errorf("admin metadata lacks layer or rocketmq component:\n%s", recorded)
	}
}

// TestInstallRocketMQCreatesDataMessageOnDemand proves rocketmq alone creates
// the shared Data message and Bootstrap.data field, and that a later data
// component appends to the same message.
func TestInstallRocketMQCreatesDataMessageOnDemand(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	before := mustRead(t, root, "app/service/fulfillment/internal/conf/conf.proto")
	if strings.Contains(before, "message Data") {
		t.Fatalf("fixture skeleton already has a Data message:\n%s", before)
	}
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "rocketmq")); err != nil {
		t.Fatalf("install rocketmq: %v", err)
	}
	shared := mustRead(t, root, "app/service/fulfillment/internal/conf/conf.proto")
	if got := strings.Count(shared, "message Data {"); got != 1 {
		t.Fatalf("conf.proto declares Data %d times, want 1:\n%s", got, shared)
	}
	for _, want := range []string{
		"  // kratos-kit:conf-fields",
		"  Data data = 2 [(buf.validate.field).required = true];",
		"  RocketMQ rocketmq = 3 [(buf.validate.field).required = true];",
	} {
		if !strings.Contains(shared, want) {
			t.Errorf("conf.proto lacks %q:\n%s", want, shared)
		}
	}

	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres")); err != nil {
		t.Fatalf("install postgres after rocketmq: %v", err)
	}
	shared = mustRead(t, root, "app/service/fulfillment/internal/conf/conf.proto")
	if got := strings.Count(shared, "message Data {"); got != 1 {
		t.Fatalf("conf.proto declares Data %d times, want 1:\n%s", got, shared)
	}
	if !strings.Contains(shared, "  Database database = 1 [(buf.validate.field).required = true];") {
		t.Errorf("conf.proto lacks the postgres field:\n%s", shared)
	}
}

// TestInstallRocketMQComposesWithPostgresRedis proves data components compose
// in either order: fields 1/2/3 share one Data message, one data config root
// and one set of assembly seams, and reinstall is a byte-identical no-op.
func TestInstallRocketMQComposesWithPostgresRedis(t *testing.T) {
	orders := [][]string{
		{"postgres", "redis", "rocketmq"},
		{"rocketmq", "postgres", "redis"},
	}
	for _, order := range orders {
		t.Run(strings.Join(order, "-then-"), func(t *testing.T) {
			root := newFixtureApp(t, "fulfillment")
			if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, order...)); err != nil {
				t.Fatalf("install %v: %v", order, err)
			}
			shared := mustRead(t, root, "app/service/fulfillment/internal/conf/conf.proto")
			for _, want := range []string{
				"Database database = 1 [(buf.validate.field).required = true];",
				"Redis redis = 2 [(buf.validate.field).required = true];",
				"RocketMQ rocketmq = 3 [(buf.validate.field).required = true];",
			} {
				if got := countNormalized(shared, want); got != 1 {
					t.Errorf("conf.proto has %q %d times, want 1:\n%s", want, got, shared)
				}
			}
			config := mustRead(t, root, "app/service/fulfillment/configs/config.yaml")
			for _, want := range []string{"database:", "redis:", "rocketmq:", `"${DATA_ROCKETMQ_ENDPOINT:127.0.0.1:8081}"`} {
				if got := countNormalized(config, want); got != 1 {
					t.Errorf("config.yaml has %q %d times, want 1:\n%s", want, got, config)
				}
			}
			data := mustRead(t, root, "app/service/fulfillment/internal/data/data.go")
			for _, want := range []string{
				"db *pgxpool.Pool",
				"rdb *redis.Client",
				"rocketmq *rocketMQProducer",
				"dataCfg *conf.Data,",
				"d.db.Close()",
				"_ = d.rdb.Close()",
				"_ = d.rocketmq.Close()",
				"NewRocketMQConsumer,",
				"NewRocketMQSubscriptions,",
			} {
				if got := countNormalized(data, want); got != 1 {
					t.Errorf("data.go has %q %d times, want 1:\n%s", want, got, data)
				}
			}
			main := mustRead(t, root, "app/service/fulfillment/cmd/main.go")
			for _, want := range []string{
				"bc.Data,",
				"rocketmqConsumer *data.RocketMQConsumer,",
				"rocketmqConsumer,",
			} {
				if got := countNormalized(main, want); got != 1 {
					t.Errorf("main.go has %q %d times, want 1:\n%s", want, got, main)
				}
			}

			before := treeSnapshot(t, root)
			runner := &recordingRunner{t: t}
			if err := Run(installOptions(root, "fulfillment", runner, order...)); err != nil {
				t.Fatalf("reinstall %v: %v", order, err)
			}
			if after := treeSnapshot(t, root); before != after {
				t.Errorf("reinstall changed the tree:\n%s\n--\n%s", before, after)
			}
			if len(runner.steps) != 0 {
				t.Errorf("reinstall ran tool steps though nothing changed: %v", runner.steps)
			}
		})
	}
}

// TestInstallRocketMQIdempotent installs twice and asserts the second run
// writes nothing and leaves the tree byte-identical.
func TestInstallRocketMQIdempotent(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "rocketmq")); err != nil {
		t.Fatalf("first install: %v", err)
	}
	before := treeSnapshot(t, root)
	runner := &recordingRunner{t: t}
	if err := Run(installOptions(root, "fulfillment", runner, "rocketmq")); err != nil {
		t.Fatalf("second install: %v", err)
	}
	if after := treeSnapshot(t, root); before != after {
		t.Errorf("reinstall changed the tree:\n%s\n--\n%s", before, after)
	}
	if len(runner.steps) != 0 {
		t.Errorf("second install ran tool steps though nothing changed: %v", runner.steps)
	}
}

// TestInstallRocketMQPartialFillsMissing installs into an app that records
// rocketmq but lacks its leaf file, then asserts existing files (including an
// edited subscription stub) stay untouched and the missing one is written.
func TestInstallRocketMQPartialFillsMissing(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "rocketmq")); err != nil {
		t.Fatalf("first install: %v", err)
	}
	edited := mustRead(t, root, "app/service/fulfillment/internal/data/data.go")
	edited = strings.Replace(edited, "d.rocketmq.Close()", "d.rocketmq.Close() // hand edit", 1)
	writeFixtureFile(t, root, "app/service/fulfillment/internal/data/data.go", edited)
	userStub := "// user-edited subscription stub\npackage data\n\nfunc NewRocketMQSubscriptions() []RocketMQSubscription { return nil }\n"
	writeFixtureFile(t, root, "app/service/fulfillment/internal/data/rocketmq_handlers.go", userStub)
	removeFixtureFile(t, root, "app/service/fulfillment/internal/data/rocketmq.go")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "rocketmq")); err != nil {
		t.Fatalf("partial install: %v", err)
	}
	if data := mustRead(t, root, "app/service/fulfillment/internal/data/data.go"); !strings.Contains(data, "// hand edit") {
		t.Errorf("partial install overwrote existing data.go:\n%s", data)
	}
	if got := mustRead(t, root, "app/service/fulfillment/internal/data/rocketmq_handlers.go"); got != userStub {
		t.Errorf("partial install overwrote the edited subscription stub:\n%s", got)
	}
	assertFileExists(t, root, "app/service/fulfillment/internal/data/rocketmq.go")
}

// TestInstallRocketMQAdoptsExistingFiles registers a component whose leaf
// files the user already wrote: metadata gains the entry and the seams are
// filled, but the leaf files (including an edited subscription stub) are never
// rewritten.
func TestInstallRocketMQAdoptsExistingFiles(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	userGo := "// user-written rocketmq producer\npackage data\n"
	userStub := "// user-edited subscription stub\npackage data\n\nfunc NewRocketMQSubscriptions() []RocketMQSubscription { return nil }\n"
	writeFixtureFile(t, root, "app/service/fulfillment/internal/data/rocketmq.go", userGo)
	writeFixtureFile(t, root, "app/service/fulfillment/internal/data/rocketmq_handlers.go", userStub)
	opts := installOptions(root, "fulfillment", &recordingRunner{t: t}, "rocketmq")
	opts.Adopt = true
	if err := Run(opts); err != nil {
		t.Fatalf("adopt install: %v", err)
	}
	if got := mustRead(t, root, "app/service/fulfillment/internal/data/rocketmq.go"); got != userGo {
		t.Errorf("adopt rewrote the leaf file:\n%s", got)
	}
	if got := mustRead(t, root, "app/service/fulfillment/internal/data/rocketmq_handlers.go"); got != userStub {
		t.Errorf("adopt rewrote the edited subscription stub:\n%s", got)
	}
	shared := mustRead(t, root, "app/service/fulfillment/internal/conf/conf.proto")
	if !strings.Contains(shared, `import "app/service/fulfillment/internal/conf/conf_rocketmq.proto";`) {
		t.Errorf("adopt did not fill the conf import seam:\n%s", shared)
	}
	if !strings.Contains(mustRead(t, root, "app/service/fulfillment/internal/data/data.go"), "dataCfg *conf.Data,") {
		t.Errorf("adopt did not fill the data-params seam")
	}
	if !strings.Contains(mustRead(t, root, "app/service/fulfillment/internal/data/data.go"), "NewRocketMQSubscriptions,") {
		t.Errorf("adopt did not fill the providers seam")
	}
	if main := mustRead(t, root, "app/service/fulfillment/cmd/main.go"); !strings.Contains(main, "rocketmqConsumer *data.RocketMQConsumer,") || !strings.Contains(main, "rocketmqConsumer,") {
		t.Errorf("adopt did not fill the app lifecycle seams:\n%s", main)
	}
	if recorded := mustRead(t, root, "kratos-kit.toml"); !strings.Contains(recorded, "name = \"rocketmq\"") {
		t.Errorf("adopt did not register the component:\n%s", recorded)
	}
}

// TestInstallRocketMQRejectsUnregisteredExistingFiles errors, without --adopt,
// when component files exist but the metadata does not record them.
func TestInstallRocketMQRejectsUnregisteredExistingFiles(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	writeFixtureFile(t, root, "app/service/fulfillment/internal/data/rocketmq.go", "package data\n")
	err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "rocketmq"))
	if err == nil || !strings.Contains(err.Error(), "--adopt") {
		t.Fatalf("install error = %v, want an --adopt hint", err)
	}
	if strings.Contains(mustRead(t, root, "kratos-kit.toml"), "rocketmq") {
		t.Errorf("failed install wrote metadata")
	}
}

// TestInstallRocketMQDryRun prints the plan and writes nothing.
func TestInstallRocketMQDryRun(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	opts := installOptions(root, "fulfillment", &recordingRunner{t: t}, "rocketmq")
	opts.DryRun = true
	var out strings.Builder
	opts.Stdout = &out
	if err := Run(opts); err != nil {
		t.Fatalf("dry run: %v", err)
	}
	for _, want := range []string{
		"dry run for app fulfillment (service)",
		"component rocketmq",
		"write internal/data/rocketmq.go",
		"write internal/data/rocketmq_handlers.go",
		"write internal/conf/conf_rocketmq.proto",
		"seam data-fields -> internal/data/data.go",
		"seam providers -> internal/data/data.go",
		"seam app-params -> cmd/main.go",
		"seam app-servers -> cmd/main.go",
		"proto field Data.rocketmq = RocketMQ (number 3)",
		"proto field Bootstrap.data = Data (number 2)",
		"config key data.rocketmq.endpoint",
		"config key data.rocketmq.access_key",
		"config key data.rocketmq.access_secret",
		"config key data.rocketmq.namespace",
		"add go.mod github.com/apache/rocketmq-clients/golang/v5",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("dry run plan lacks %q:\n%s", want, out.String())
		}
	}
	assertMissing(t, root, "app/service/fulfillment/internal/data/rocketmq.go")
}

// TestInstallRocketMQChecksDrift runs --check: it passes on the installed app
// and fails, without writing, when a seam is missing.
func TestInstallRocketMQChecksDrift(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "rocketmq")); err != nil {
		t.Fatalf("install: %v", err)
	}

	var out strings.Builder
	opts := installOptions(root, "fulfillment", &recordingRunner{t: t}, "rocketmq")
	opts.Check = true
	opts.Stdout = &out
	if err := Run(opts); err != nil {
		t.Fatalf("check on installed app: %v", err)
	}
	if !strings.Contains(out.String(), "check passed") {
		t.Errorf("check output lacks pass marker:\n%s", out.String())
	}

	edited := strings.Replace(mustRead(t, root, "app/service/fulfillment/internal/conf/conf.proto"),
		"RocketMQ rocketmq = 3", "SomeOther rocketmq = 3", 1)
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

	// A missing subscription stub or an app-params fragment is drift too.
	root2 := newFixtureApp(t, "fulfillment")
	if err := Run(installOptions(root2, "fulfillment", &recordingRunner{t: t}, "rocketmq")); err != nil {
		t.Fatalf("install: %v", err)
	}
	mainPath := "app/service/fulfillment/cmd/main.go"
	main := mustRead(t, root2, mainPath)
	main = componenttest.RemoveLine(t, main, "rocketmqConsumer *data.RocketMQConsumer,")
	writeFixtureFile(t, root2, mainPath, main)
	out.Reset()
	opts2 := installOptions(root2, "fulfillment", &recordingRunner{t: t}, "rocketmq")
	opts2.Check = true
	opts2.Stdout = &out
	if err := Run(opts2); err == nil {
		t.Fatalf("check on missing app-params seam passed, want failure")
	}
	if !strings.Contains(out.String(), "app-params is not applied") {
		t.Errorf("check output lacks the app-params seam drift:\n%s", out.String())
	}
}

// TestInstallRocketMQKeepsHigherVersion proves the version policy keeps an
// existing go.mod entry verbatim and writes nothing when it satisfies min.
func TestInstallRocketMQKeepsHigherVersion(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	writeFixtureFile(t, root, "go.mod", "module "+fixtureModule+"\n\ngo 1.27.4\n\nrequire github.com/apache/rocketmq-clients/golang/v5 v5.2.0\n")
	before := mustRead(t, root, "go.mod")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "rocketmq")); err != nil {
		t.Fatalf("install: %v", err)
	}
	if after := mustRead(t, root, "go.mod"); after != before {
		t.Errorf("version policy rewrote the go.mod entry:\nbefore %s\nafter  %s", before, after)
	}
}

// TestInstallRocketMQRejectsLowerVersion proves an entry below the declared
// min_version is an error carrying an upgrade command.
func TestInstallRocketMQRejectsLowerVersion(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	writeFixtureFile(t, root, "go.mod", "module "+fixtureModule+"\n\ngo 1.27.4\n\nrequire github.com/apache/rocketmq-clients/golang/v5 v5.1.0\n")
	err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "rocketmq"))
	if err == nil || !strings.Contains(err.Error(), "go get github.com/apache/rocketmq-clients/golang/v5") {
		t.Fatalf("install error = %v, want an upgrade hint", err)
	}
	assertMissing(t, root, "app/service/fulfillment/internal/data/rocketmq.go")
}

// TestInstallRocketMQRollsBackOnToolFailure proves a failing tool step rolls
// the whole run back: files are restored, the metadata gains nothing, and no
// half-installed state remains.
func TestInstallRocketMQRollsBackOnToolFailure(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	runner := &recordingRunner{t: t, failAt: "wire"}
	err := Run(installOptions(root, "fulfillment", runner, "rocketmq"))
	if err == nil {
		t.Fatalf("wire failure did not fail the install")
	}
	if data := mustRead(t, root, "app/service/fulfillment/internal/data/data.go"); strings.Contains(data, "rocketMQProducer") {
		t.Errorf("rollback left installed seams in data.go:\n%s", data)
	}
	assertMissing(t, root, "app/service/fulfillment/internal/data/rocketmq.go")
	assertMissing(t, root, "app/service/fulfillment/internal/conf/conf_rocketmq.proto")
	if recorded := mustRead(t, root, "kratos-kit.toml"); strings.Contains(recorded, "rocketmq") {
		t.Errorf("failed install wrote metadata:\n%s", recorded)
	}
}

// TestInstallRocketMQKeepsComposeUntouched proves a component only owns its own
// dev fragment: reinstall keeps the deploy tree byte-identical and unrelated
// app compose service fragments stay untouched.
func TestInstallRocketMQKeepsComposeUntouched(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	writeFixtureFile(t, root, "deploy/compose/services/fulfillment.yml", "services:\n  fulfillment:\n    image: fixture/fulfillment\n")
	writeFixtureFile(t, root, "deploy/docker/fulfillment.Dockerfile", "FROM scratch\n")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "rocketmq")); err != nil {
		t.Fatalf("install: %v", err)
	}
	before := snapshotDir(t, root, "deploy")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "rocketmq")); err != nil {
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

// TestInstallRocketMQHasNoMissingSeams proves the installed app satisfies the
// app list --check seam contract: every declared seam fragment is present and
// no drift is reported.
func TestInstallRocketMQHasNoMissingSeams(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "rocketmq")); err != nil {
		t.Fatalf("install: %v", err)
	}
	rec, err := meta.Load(meta.ProjectRoot(root))
	if err != nil {
		t.Fatalf("load metadata: %v", err)
	}
	app := rec.AppByName("fulfillment")
	if app == nil {
		t.Fatal("app fulfillment is not registered")
	}
	cat := &component.EmbeddedCatalog{}
	manifest, err := cat.Manifest("rocketmq")
	if err != nil {
		t.Fatalf("manifest: %v", err)
	}
	missing, err := MissingSeams(root, *app, manifest, cat)
	if err != nil {
		t.Fatalf("missing seams: %v", err)
	}
	if len(missing) != 0 {
		t.Errorf("missing seams = %v, want none", missing)
	}
}
