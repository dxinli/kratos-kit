package install

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/tool"
)

// recordingRunner records every tool step an install performs and can fail at
// a named step, so tests can assert the step order and the rollback path.
type recordingRunner struct {
	t       *testing.T
	failAt  string
	steps   []string
	written bool
}

func (f *recordingRunner) run(step string, req tool.Request) error {
	f.steps = append(f.steps, step)
	if f.failAt == step {
		return fmt.Errorf("fake runner failed at %s", step)
	}
	f.written = true
	return nil
}

func (f *recordingRunner) Preflight(req tool.Request) error { return f.run("preflight", req) }
func (f *recordingRunner) GenerateConf(req tool.Request) error {
	return f.run("conf", req)
}
func (f *recordingRunner) GenerateAPI(req tool.Request) error { return f.run("api", req) }
func (f *recordingRunner) GenerateWire(req tool.Request) error {
	return f.run("wire", req)
}
func (f *recordingRunner) GenerateSchema(req tool.Request) error {
	return f.run("schema", req)
}
func (f *recordingRunner) Tidy(req tool.Request) error { return f.run("tidy", req) }
func (f *recordingRunner) Build(req tool.Request) error {
	return f.run("build", req)
}

// fixtureModule is the module path fixture apps are generated under.
const fixtureModule = "github.com/example/fixture"

// newFixtureApp writes a service application skeleton exactly like app new
// leaves it (core skeleton with seam markers, server-only config, metadata
// entry) and returns its project root.
func newFixtureApp(t *testing.T, appName string) string {
	t.Helper()
	root := t.TempDir()
	writeFixtureFile(t, root, "go.mod", "module "+fixtureModule+"\n\ngo 1.27.4\n")
	writeFixtureFile(t, root, "app/service/"+appName+"/cmd/wire.go", wireGo)
	writeFixtureFile(t, root, "app/service/"+appName+"/cmd/main.go", mainGo)
	writeFixtureFile(t, root, "app/service/"+appName+"/internal/data/data.go", dataGo)
	writeFixtureFile(t, root, "app/service/"+appName+"/internal/conf/conf.proto", confProto)
	writeFixtureFile(t, root, "app/service/"+appName+"/internal/conf/helpers.go", helpersGo)
	writeFixtureFile(t, root, "app/service/"+appName+"/internal/server/grpc.go", grpcServer)
	writeFixtureFile(t, root, "app/service/"+appName+"/configs/config.yaml", configYAML)
	rec := meta.Record{
		Schema:  1,
		Project: meta.Project{Name: "fixture"},
		Apps: []meta.App{{
			Name:  appName,
			Layer: "service",
			Port:  9004,
			Image: "fixture/" + appName,
		}},
	}
	writeFixtureFile(t, root, meta.FileName, mustMarshal(t, rec))
	return root
}

// newFixtureAdminApp writes an admin application skeleton with the service
// template shape: the same files as newFixtureApp at app/admin/<name> with
// layer = "admin" metadata.
func newFixtureAdminApp(t *testing.T, appName string) string {
	t.Helper()
	root := t.TempDir()
	writeFixtureFile(t, root, "go.mod", "module "+fixtureModule+"\n\ngo 1.27.4\n")
	replace := func(s string) string {
		return strings.ReplaceAll(s, "app/service/"+appName, "app/admin/"+appName)
	}
	write := func(rel, content string) {
		writeFixtureFile(t, root, replace(rel), replace(content))
	}
	write("app/service/"+appName+"/cmd/wire.go", wireGo)
	write("app/service/"+appName+"/cmd/main.go", mainGo)
	write("app/service/"+appName+"/internal/data/data.go", dataGo)
	write("app/service/"+appName+"/internal/conf/conf.proto", confProto)
	write("app/service/"+appName+"/internal/conf/helpers.go", helpersGo)
	write("app/service/"+appName+"/internal/server/grpc.go", grpcServer)
	write("app/service/"+appName+"/configs/config.yaml", configYAML)
	rec := meta.Record{
		Schema:  1,
		Project: meta.Project{Name: "fixture"},
		Apps: []meta.App{{
			Name:  appName,
			Layer: "admin",
			Port:  9004,
			Image: "fixture/" + appName,
		}},
	}
	writeFixtureFile(t, root, meta.FileName, mustMarshal(t, rec))
	return root
}

// newFixtureInterfaceApp writes an interface application skeleton with the
// same shape (data.go seam markers included) so the install engine's layer
// matrix can prove a component installs into both layers.
func newFixtureInterfaceApp(t *testing.T, appName string) string {
	t.Helper()
	root := t.TempDir()
	writeFixtureFile(t, root, "go.mod", "module "+fixtureModule+"\n\ngo 1.27.4\n")
	writeFixtureFile(t, root, "app/interface/"+appName+"/cmd/wire.go", interfaceWireGo)
	writeFixtureFile(t, root, "app/interface/"+appName+"/cmd/main.go", interfaceMainGo)
	writeFixtureFile(t, root, "app/interface/"+appName+"/internal/data/data.go", interfaceDataGo)
	writeFixtureFile(t, root, "app/interface/"+appName+"/internal/conf/conf.proto", interfaceConfProto)
	writeFixtureFile(t, root, "app/interface/"+appName+"/internal/conf/helpers.go", interfaceHelpersGo)
	writeFixtureFile(t, root, "app/interface/"+appName+"/internal/server/http.go", httpServer)
	writeFixtureFile(t, root, "app/interface/"+appName+"/configs/config.yaml", interfaceConfigYAML)
	rec := meta.Record{
		Schema:  1,
		Project: meta.Project{Name: "fixture"},
		Apps: []meta.App{{
			Name:  appName,
			Layer: "interface",
			Port:  8080,
			Image: "fixture/" + appName,
		}},
	}
	writeFixtureFile(t, root, meta.FileName, mustMarshal(t, rec))
	return root
}

// installOptions derives an Options for one install of components into a
// fixture app with the recording runner; the app entry comes from the
// fixture's metadata, so service and interface fixtures both work.
func installOptions(root, appName string, runner tool.ToolRunner, names ...string) Options {
	rec, err := meta.Load(meta.ProjectRoot(root))
	if err != nil {
		panic(err)
	}
	app := *rec.AppByName(appName)
	return Options{
		ProjectRoot: root,
		App:         app,
		Names:       names,
		Catalog:     &component.EmbeddedCatalog{},
		Runner:      runner,
		Stdout:      &bytes.Buffer{},
	}
}

// writeFixtureFile writes rel under root, failing the test on error.
func writeFixtureFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

// mustRead returns the bytes of an app-relative file.
func mustRead(t *testing.T, root, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

// assertFileExists fails when the app-relative file does not exist.
func assertFileExists(t *testing.T, root, rel string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
		t.Errorf("%s exists, want it present: %v", rel, err)
	}
}

// assertMissing fails when the app-relative file exists.
func assertMissing(t *testing.T, root, rel string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
		t.Errorf("%s exists, want it absent", rel)
	}
}

// mustMarshal renders a record the way meta.WriteFile would.
func mustMarshal(t *testing.T, rec meta.Record) string {
	t.Helper()
	data, err := meta.Marshal(rec)
	if err != nil {
		t.Fatalf("marshal metadata: %v", err)
	}
	return string(data)
}

// fixture file contents: the app-new skeleton shapes the engine installs into.

const wireGo = `//go:build wireinject
// +build wireinject

package main

import (
	"log/slog"

	"` + fixtureModule + `/app/service/fulfillment/internal/biz"
	"` + fixtureModule + `/app/service/fulfillment/internal/conf"
	"` + fixtureModule + `/app/service/fulfillment/internal/data"
	"` + fixtureModule + `/app/service/fulfillment/internal/server"
	"` + fixtureModule + `/app/service/fulfillment/internal/service"

	"github.com/go-kratos/kratos/v3"
	"github.com/google/wire"
)

// wireApp init kratos application.
func wireApp(
	// kratos-kit:wire-params
	cfg *conf.Server, logger *slog.Logger,
) (*kratos.App, func(), error) {
	panic(wire.Build(server.ProviderSet, data.ProviderSet, biz.ProviderSet, service.ProviderSet, newApp))
}
`

const mainGo = `package main

import (
	"flag"
	"log/slog"
	"os"

	"` + fixtureModule + `/app/service/fulfillment/internal/conf"
	"` + fixtureModule + `/app/service/fulfillment/internal/data"

	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/config"
	"github.com/go-kratos/kratos/v3/config/env"
	"github.com/go-kratos/kratos/v3/config/file"
	"github.com/go-kratos/kratos/v3/log"
	kgrpc "github.com/go-kratos/kratos/v3/transport/grpc"
)

func newApp(
	logger *slog.Logger,
	gs *kgrpc.Server,
	_ *data.Data,
	// kratos-kit:app-params
) *kratos.App {
	return kratos.New(
		kratos.ID("fulfillment"),
		kratos.Name("fulfillment"),
		kratos.Logger(logger),
		kratos.Server(
			gs,
			// kratos-kit:app-servers
		),
	)
}

func main() {
	flag.Parse()
	logger := log.NewLogger(slog.NewJSONHandler(os.Stdout, nil))
	log.SetDefault(logger)
	c := config.New(config.WithSource(
		file.NewSource("configs/config.yaml"),
		env.NewSource("FULFILLMENT_"),
	))
	if err := c.Load(); err != nil {
		panic(err)
	}
	var bc conf.Bootstrap
	if err := c.Scan(&bc); err != nil {
		panic(err)
	}
	app, cleanup, err := wireApp(
		// kratos-kit:composition-root
		bc.Server, logger)
	if err != nil {
		panic(err)
	}
	defer cleanup()
	if err := app.Run(); err != nil {
		panic(err)
	}
}
`

const dataGo = `package data

import "github.com/google/wire"

var ProviderSet = wire.NewSet(
	NewData,
	// kratos-kit:providers
)

type Data struct {
	// kratos-kit:data-fields
}

func NewData(
	// kratos-kit:data-params
) (*Data, func(), error) {
	d := &Data{}
	// kratos-kit:data-init
	return d, d.Close, nil
}

func (d *Data) Close() {
	if d == nil {
		return
	}
	// kratos-kit:data-close
}
`

const confProto = `syntax = "proto3";

package fulfillment.conf.v1;

// kratos-kit:conf-imports
import "buf/validate/validate.proto";

option go_package = "` + fixtureModule + `/app/service/fulfillment/internal/conf;conf";

message Bootstrap {
  Server server = 1 [(buf.validate.field).required = true];
  // kratos-kit:bootstrap-data
}

message Server {
  ServerGRPC grpc = 1 [(buf.validate.field).required = true];
}

message ServerGRPC {
  string network = 1;
  string address = 2 [(buf.validate.field).string.min_len = 1];
  string timeout = 3;
}

// kratos-kit:conf-messages
`

// helpersGo mirrors the app-new service skeleton: the layer timeout method and
// the conf-helpers marker components append their derived methods at.
const helpersGo = `package conf

import (
	"fmt"
	"time"
)

// GRPCTimeout 解析 server.grpc.timeout。
func (s *ServerGRPC) GRPCTimeout() (time.Duration, error) {
	return parseDur(s.GetTimeout(), "server.grpc.timeout")
}

func parseDur(s, field string) (time.Duration, error) {
	if s == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("conf: %s = %q 不是合法时长: %w", field, s, err)
	}
	if d < 0 {
		return 0, fmt.Errorf("conf: %s 不能为负", field)
	}
	return d, nil
}

// kratos-kit:conf-helpers
`

const configYAML = `server:
  grpc:
    network: tcp
    address: 0.0.0.0:9004
    timeout: 1s
`

const grpcServer = `package server

import (
	"` + fixtureModule + `/api/fulfillment/v1"
	"` + fixtureModule + `/app/service/fulfillment/internal/conf"
	"` + fixtureModule + `/app/service/fulfillment/internal/service"

	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/middleware/validate"
	"github.com/go-kratos/kratos/v3/transport/grpc"
)

func NewGRPCServer(c *conf.Server, svc *service.FulfillmentService) *grpc.Server {
	srv := grpc.NewServer(
		grpc.Address(c.GetGrpc().Address),
		grpc.Middleware(
			recovery.Recovery(),
			validate.Validator(),
		),
	)
	return srv
}
`

// interfaceWireGo is the interface app wire stub: wireApp gains the data
// param from the redis wire-params seam the same way the service one does.
const interfaceWireGo = `//go:build wireinject
// +build wireinject

package main

import (
	"log/slog"

	"` + fixtureModule + `/app/interface/staff/internal/biz"
	"` + fixtureModule + `/app/interface/staff/internal/conf"
	"` + fixtureModule + `/app/interface/staff/internal/data"
	"` + fixtureModule + `/app/interface/staff/internal/server"
	"` + fixtureModule + `/app/interface/staff/internal/service"

	"github.com/go-kratos/kratos/v3"
	"github.com/google/wire"
)

// wireApp init kratos application.
func wireApp(
	// kratos-kit:wire-params
	cfg *conf.Server, logger *slog.Logger,
) (*kratos.App, func(), error) {
	panic(wire.Build(server.ProviderSet, data.ProviderSet, biz.ProviderSet, service.ProviderSet, newApp))
}
`

// interfaceMainGo is the interface app composition root: main passes
// bc.Data to wireApp once the redis composition-root seam applies.
const interfaceMainGo = `package main

import (
	"log/slog"
	"os"

	"` + fixtureModule + `/app/interface/staff/internal/conf"
	"` + fixtureModule + `/app/interface/staff/internal/data"

	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/config"
	"github.com/go-kratos/kratos/v3/config/env"
	"github.com/go-kratos/kratos/v3/config/file"
	"github.com/go-kratos/kratos/v3/log"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
)

func newApp(logger *slog.Logger, hs *khttp.Server, _ *data.Data) *kratos.App {
	return kratos.New(kratos.ID("staff"), kratos.Name("staff"), kratos.Logger(logger), kratos.Server(hs))
}

func main() {
	logger := log.NewLogger(slog.NewJSONHandler(os.Stdout, nil))
	log.SetDefault(logger)
	c := config.New(config.WithSource(
		file.NewSource("configs/config.yaml"),
		env.NewSource("STAFF_"),
	))
	if err := c.Load(); err != nil {
		panic(err)
	}
	var bc conf.Bootstrap
	if err := c.Scan(&bc); err != nil {
		panic(err)
	}
	app, cleanup, err := wireApp(
		// kratos-kit:composition-root
		bc.Server, logger)
	if err != nil {
		panic(err)
	}
	defer cleanup()
	if err := app.Run(); err != nil {
		panic(err)
	}
}
`

// interfaceDataGo is the interface app data.go skeleton: the same seam
// markers redis fills, with a different NewData shape (named returns).
const interfaceDataGo = `package data

import "github.com/google/wire"

var ProviderSet = wire.NewSet(
	NewData,
	// kratos-kit:providers
)

type Data struct {
	// kratos-kit:data-fields
}

func NewData(
	// kratos-kit:data-params
) (d *Data, cleanup func(), err error) {
	d = &Data{}
	// kratos-kit:data-init
	return d, d.Close, nil
}

func (d *Data) Close() {
	if d == nil {
		return
	}
	// kratos-kit:data-close
}
`

// interfaceConfProto is the interface app shared conf.proto: Bootstrap keeps
// Data data = 2, and the redis conf-fields seam appends Redis redis = 2 inside
// the empty Data message.
const interfaceConfProto = `syntax = "proto3";

package staff.conf.v1;

// kratos-kit:conf-imports
import "buf/validate/validate.proto";

option go_package = "` + fixtureModule + `/app/interface/staff/internal/conf;conf";

message Bootstrap {
  Server server = 1 [(buf.validate.field).required = true];
  // kratos-kit:bootstrap-data
  // kratos-kit:bootstrap-fields
}

message Server {
  ServerHTTP http = 1 [(buf.validate.field).required = true];
}

message ServerHTTP {
  string network = 1;
  string address = 2 [(buf.validate.field).string.min_len = 1];
  string timeout = 3;
}

// kratos-kit:conf-messages
`

// interfaceHelpersGo mirrors the app-new interface skeleton: the layer timeout
// method and the conf-helpers marker.
const interfaceHelpersGo = `package conf

import (
	"fmt"
	"time"
)

// HTTPTimeout 解析 server.http.timeout。
func (s *ServerHTTP) HTTPTimeout() (time.Duration, error) {
	return parseDur(s.GetTimeout(), "server.http.timeout")
}

func parseDur(s, field string) (time.Duration, error) {
	if s == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("conf: %s = %q 不是合法时长: %w", field, s, err)
	}
	if d < 0 {
		return 0, fmt.Errorf("conf: %s 不能为负", field)
	}
	return d, nil
}

// kratos-kit:conf-helpers
`

const interfaceConfigYAML = `server:
  http:
    network: tcp
    address: 0.0.0.0:8080
    timeout: 1s
`

const httpServer = `package server

import (
	"` + fixtureModule + `/api/staff/v1"
	"` + fixtureModule + `/app/interface/staff/internal/conf"
	"` + fixtureModule + `/app/interface/staff/internal/service"

	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/transport/http"
)

func NewHTTPServer(c *conf.Server, svc *service.StaffService) *http.Server {
	srv := http.NewServer(
		http.Address(c.GetHttp().Address),
		http.Middleware(
			recovery.Recovery(),
		),
	)
	return srv
}
`

// treeSnapshot renders the project tree as path=hash lines, so idempotency
// tests compare whole trees.
func treeSnapshot(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	var walk func(dir string)
	walk = func(dir string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, entry := range entries {
			path := filepath.Join(dir, entry.Name())
			if entry.IsDir() {
				b.WriteString(path)
				b.WriteString("/\n")
				walk(path)
				continue
			}
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			fmt.Fprintf(&b, "%s=%x\n", path, sha256Hex(data))
		}
	}
	walk(root)
	return b.String()
}

func sha256Hex(data []byte) []byte { return data }

// removeFixtureFile removes an app-relative file, failing the test on error.
func removeFixtureFile(t *testing.T, root, rel string) {
	t.Helper()
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
		t.Fatalf("remove %s: %v", rel, err)
	}
}

// recordingCatalog wraps the embedded catalog and records every Open call so
// tests can observe which components the engine consulted and in which order.
type recordingCatalog struct {
	*component.EmbeddedCatalog
	onOpen func(name string)
	opened []string
}

func (f *recordingCatalog) Components() []string { return f.EmbeddedCatalog.Components() }
func (f *recordingCatalog) Known(name string) (bool, error) {
	return f.EmbeddedCatalog.Known(name)
}
func (f *recordingCatalog) Open(name string) (fs.FS, error) {
	f.opened = append(f.opened, name)
	if f.onOpen != nil {
		f.onOpen(name)
	}
	return f.EmbeddedCatalog.Open(name)
}
func (f *recordingCatalog) Manifest(name string) (component.Manifest, error) {
	return f.EmbeddedCatalog.Manifest(name)
}
