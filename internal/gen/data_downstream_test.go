package gen

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/tool"
)

// fakeToolRunner records every tool step a gen command performs and can fail
// at a named step; it writes plausible artifacts so tests can assert both the
// tool-call contract and the files a successful run leaves behind.
type fakeRunner struct {
	t              *testing.T
	failAt         string
	writeArtifacts bool
	steps          []string
	requests       []tool.Request
}

func (f *fakeRunner) run(step string, req tool.Request) error {
	f.steps = append(f.steps, step)
	f.requests = append(f.requests, req)
	if f.failAt == step {
		return fmt.Errorf("fake runner failed at %s", step)
	}
	if f.writeArtifacts {
		f.writeArtifact(step, req)
	}
	return nil
}

func (f *fakeRunner) Preflight(req tool.Request) error { return f.run("preflight", req) }
func (f *fakeRunner) GenerateConf(req tool.Request) error {
	return f.run("conf", req)
}
func (f *fakeRunner) GenerateAPI(req tool.Request) error { return f.run("api", req) }
func (f *fakeRunner) GenerateWire(req tool.Request) error {
	return f.run("wire", req)
}
func (f *fakeRunner) GenerateSchema(req tool.Request) error { return f.run("schema", req) }
func (f *fakeRunner) Tidy(req tool.Request) error           { return f.run("tidy", req) }
func (f *fakeRunner) Build(req tool.Request) error          { return f.run("build", req) }

func (f *fakeRunner) writeArtifact(step string, req tool.Request) {
	f.t.Helper()
	switch step {
	case "conf":
		writeFile2(f.t, req.ProjectRoot, filepath.Join(req.AppDir, "internal", "conf", "conf.pb.go"), "// conf\n")
	case "wire":
		writeFile2(f.t, req.ProjectRoot, filepath.Join(req.AppDir, "cmd", "wire_gen.go"), "// wire\n")
	}
}

// downstreamCatalog is a component.Catalog serving a fixed grpc-client
// manifest, so gen data tests control exactly what the component declares.
type downstreamCatalog struct{}

func (downstreamCatalog) Components() []string { return []string{"grpc-client"} }
func (downstreamCatalog) Known(name string) (bool, error) {
	return name == "grpc-client", nil
}
func (downstreamCatalog) Open(name string) (fs.FS, error) {
	return nil, fs.ErrNotExist
}
func (downstreamCatalog) Manifest(name string) (component.Manifest, error) {
	if name != "grpc-client" {
		return component.Manifest{}, fmt.Errorf("unknown component %q", name)
	}
	return component.Manifest{
		Name:        "grpc-client",
		Category:    "client",
		Layers:      []string{"interface"},
		Description: "Downstream gRPC clients.",
	}, nil
}

// genProject is the module path gen fixture apps are generated under.
const genModule = "github.com/example/demo"

// genAppName is the interface app gen tests generate.
const genAppName = "staff"

// newDownstreamProject writes a project with an interface app skeleton whose
// data layer matches the app-new contract, a downstream api proto contract,
// installed grpc-client, and the project-level buf templates the real runner
// needs. The working directory becomes the project root.
func newDownstreamProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Chdir(root)
	writeFile2(t, root, "go.mod", "module "+genModule+"\n\ngo 1.27.4\n")
	writeFile2(t, root, "kratos-kit.toml", "schema = 1\n\n[project]\nname = \"demo\"\n\n[[app]]\nname = \"staff\"\nlayer = \"interface\"\nport = 8080\nimage = \"demo/staff\"\n\n[[app.component]]\nname = \"grpc-client\"\nsource = \"embedded\"\n")
	writeFile2(t, root, "buf.yaml", `version: v2
modules:
  - path: .
deps:
  - buf.build/bufbuild/protovalidate
  - buf.build/googleapis/googleapis
`)
	writeFile2(t, root, "buf.gen.config.yaml", `version: v2
plugins:
  - local: protoc-gen-go
    out: .
    opt: paths=source_relative
`)
	writeFile2(t, root, "buf.gen.yaml", `version: v2
plugins:
  - local: protoc-gen-go
    out: .
    opt: paths=source_relative
  - local: protoc-gen-go-grpc
    out: .
    opt: paths=source_relative
`)
	writeFile2(t, root, "pkg/validation/validation.go", `// Package validation wires protovalidate into the Kratos validation middleware.
package validation

import (
	"buf.build/go/protovalidate"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/middleware/validate"
	"google.golang.org/protobuf/proto"
)

// Middleware runs the buf.validate CEL rules declared in the proto.
func Middleware() middleware.Middleware {
	return validate.Validator(func(v any) error {
		if msg, ok := v.(proto.Message); ok {
			return protovalidate.Validate(msg)
		}
		return nil
	})
}
`)
	// The interface app skeleton: same shape app new generates, wire params
	// already carrying *conf.Clients from the grpc-client install.
	writeFile2(t, root, filepath.Join("app", "interface", staffApp, "cmd", "main.go"), mainGoFixture)
	writeFile2(t, root, filepath.Join("app", "interface", staffApp, "cmd", "wire.go"), wireGoFixture)
	writeFile2(t, root, filepath.Join("app", "interface", staffApp, "configs", "config.yaml"), configYAMLFixture)
	writeFile2(t, root, filepath.Join("app", "interface", staffApp, "internal", "conf", "conf.proto"), confProtoFixture)
	writeFile2(t, root, filepath.Join("app", "interface", staffApp, "internal", "conf", "conf_grpc_client.proto"), confGrpcClientFixture)
	writeFile2(t, root, filepath.Join("app", "interface", staffApp, "internal", "conf", "helpers.go"), helpersFixture)
	writeFile2(t, root, filepath.Join("app", "interface", staffApp, "internal", "data", "data.go"), dataGoFixture)
	writeFile2(t, root, filepath.Join("app", "interface", staffApp, "internal", "server", "http.go"), httpServerFixture)
	// The downstream contract: fulfillment's interface API proto.
	writeFile2(t, root, filepath.Join("api", "fulfillment", "v1", "store.proto"), fulfillmentStoreProto)
	writeFile2(t, root, filepath.Join("api", "fulfillment", "v1", "fulfillment.proto"), fulfillmentProtoFixture)
	return root
}

const staffApp = "staff"

const mainGoFixture = `package main

import (
	"flag"
	"log/slog"
	"os"

	"` + genModule + `/app/interface/staff/internal/conf"
	"` + genModule + `/app/interface/staff/internal/data"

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
	flag.Parse()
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
	app, cleanup, err := wireApp(bc.Server, bc.Clients, logger)
	if err != nil {
		panic(err)
	}
	defer cleanup()
	if err := app.Run(); err != nil {
		panic(err)
	}
}
`

const wireGoFixture = `//go:build wireinject
// +build wireinject

package main

import (
	"log/slog"

	"` + genModule + `/app/interface/staff/internal/biz"
	"` + genModule + `/app/interface/staff/internal/conf"
	"` + genModule + `/app/interface/staff/internal/data"
	"` + genModule + `/app/interface/staff/internal/server"
	"` + genModule + `/app/interface/staff/internal/service"

	"github.com/go-kratos/kratos/v3"
	"github.com/google/wire"
)

// wireApp init kratos application.
// kratos-kit:wire-params
func wireApp(*conf.Server, *conf.Clients, *slog.Logger) (*kratos.App, func(), error) {
	panic(wire.Build(server.ProviderSet, data.ProviderSet, biz.ProviderSet, service.ProviderSet, newApp))
}
`

const configYAMLFixture = `server:
  http:
    network: tcp
    address: 0.0.0.0:8080
    timeout: 1s
clients:
  # kratos-kit:config-data
`

const confProtoFixture = `syntax = "proto3";

package staff.conf.v1;

// kratos-kit:conf-imports
import "buf/validate/validate.proto";
import "` + "service/staff/internal/conf/conf_grpc_client.proto" + `";

option go_package = "` + genModule + `/app/interface/staff/internal/conf;conf";

message Bootstrap {
  Server server = 1 [(buf.validate.field).required = true];
  Data data = 2 [(buf.validate.field).required = true];
  // kratos-kit:bootstrap-fields
  Clients clients = 3 [(buf.validate.field).required = true];
}

message Server {
  ServerHTTP http = 1 [(buf.validate.field).required = true];
}

message ServerHTTP {
  string network = 1;
  string address = 2 [(buf.validate.field).string.min_len = 1];
  string timeout = 3;
}

message Data {
  // kratos-kit:conf-fields
}
`

const confGrpcClientFixture = `syntax = "proto3";

package staff.conf.v1;

import "buf/validate/validate.proto";

option go_package = "` + genModule + `/app/interface/staff/internal/conf;conf";

// Clients 是接入层的下游 RPC 依赖的强类型配置骨架：grpc-client 组件提供本
// 消息的字段名与字段号，gen data --downstream 在 clients-fields 标记处为每个
// 下游追加强类型 message。
message Clients {
  // kratos-kit:clients-fields
}
`

const helpersFixture = `package conf

import (
	"time"
)

func HTTPTimeout(s *Server) time.Duration {
	d, _ := time.ParseDuration(s.GetHttp().GetTimeout())
	return d
}
`

const dataGoFixture = `package data

import (
	"errors"

	"github.com/google/wire"

	"` + genModule + `/app/interface/staff/internal/conf"
)

// kratos-kit:providers
var ProviderSet = wire.NewSet(NewData)

// kratos-kit:data-fields
type Data struct {
	// kratos-kit:data-downstreams
}

// kratos-kit:data-params
func NewData(cfg *conf.Clients) (*Data, func(), error) {
	if cfg == nil {
		return nil, nil, errors.New("data: clients 未配置")
	}
	d := &Data{}
	// kratos-kit:data-init
	return d, d.Close, nil
}

// kratos-kit:data-close
func (d *Data) Close() {
}
`

const httpServerFixture = `package server

import (
	"` + genModule + `/app/interface/staff/internal/conf"
	"` + genModule + `/app/interface/staff/internal/service"

	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/middleware/validate"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
)

func NewHTTPServer(c *conf.Server, svc *service.StaffService) *khttp.Server {
	srv := khttp.NewServer(
		khttp.Address(c.GetHttp().Address),
		khttp.Middleware(recovery.Recovery(), validate.Validator()),
	)
	return srv
}
`

const fulfillmentStoreProto = `syntax = "proto3";

package fulfillment.v1;

import "google/protobuf/timestamp.proto";
import "buf/validate/validate.proto";

option go_package = "` + genModule + `/api/fulfillment/v1;v1";

// StoreService 是门店主数据的内部契约：只开 gRPC，不写 google.api.http。
service StoreService {
  // GetStore 查询门店详情。
  rpc GetStore(GetStoreRequest) returns (GetStoreResponse);
}

message GetStoreRequest {
  string store_id = 1 [(buf.validate.field).string = {min_len: 1, max_len: 64}];
}

message GetStoreResponse {
  Store store = 1 [(buf.validate.field).required = true];
}

message Store {
  string store_id = 1;
  string city_id = 2;
  string name = 3;
  string status = 4;
}
`

const fulfillmentProtoFixture = `syntax = "proto3";

package fulfillment.v1;

option go_package = "` + genModule + `/api/fulfillment/v1;v1";

// Fulfillment 是 fulfillment 服务的契约占位。
service Fulfillment {
  rpc Ping(PingRequest) returns (PingResponse);
}

message PingRequest {
  string msg = 1;
}

message PingResponse {
  string msg = 1;
}
`

func writeFile2(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func mustRead2(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func assertFile2(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Errorf("%s exists, want it present: %v", path, err)
	}
}

func assertContains2(t *testing.T, haystack, needle string) {
	t.Helper()
	if !strings.Contains(haystack, needle) {
		t.Errorf("output does not contain %q:\n%s", needle, haystack)
	}
}

// run executes one gen data command through the same-package command seam.
func run(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	cmd := NewCommandWith(&fakeRunner{t: t}, downstreamCatalog{})
	cmd.SetArgs(args)
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SilenceErrors = true
	if err := cmd.Execute(); err != nil {
		fmt.Fprintf(&errOut, "Error: %v\n", err)
		code = 1
	}
	return out.String(), errOut.String(), code
}

// genFixtureAppDir returns the app dir used by gen fixture projects.
func genFixtureAppDir() string {
	return filepath.Join("app", "interface", genAppName)
}

// treeSnapshot2 renders the project tree as path=hash lines so idempotency
// tests compare whole trees.
func treeSnapshot2(t *testing.T, root string) string {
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
				b.WriteString(path + "/\n")
				walk(path)
				continue
			}
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			b.WriteString(path + "=" + fmt.Sprintf("%x", data) + "\n")
		}
	}
	walk(root)
	return b.String()
}

// readOptional returns the file content and whether it exists.
func readOptional(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}
