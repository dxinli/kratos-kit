package api

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/crudproto"
	"github.com/dxinli/kratos-kit/internal/proto"
	bizrepo "github.com/dxinli/kratos-kit/internal/repo"
)

// newAPIServiceProject writes a service application exactly like app new
// leaves it (biz/service/server skeletons, wire seam, placeholder proto) plus
// a biz/repo.go carrying one Repo, and returns the project root.
func newAPIServiceProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Chdir(root)
	writeGenTestFile(t, root, "go.mod", "module "+genModule+"\n\ngo 1.27.4\n")
	writeGenTestFile(t, root, "kratos-kit.toml", "schema = 1\n\n[project]\nname = \"demo\"\n\n[[app]]\nname = \"fulfillment\"\nlayer = \"service\"\nport = 9004\nimage = \"demo/fulfillment\"\n")
	writeGenTestFile(t, root, "buf.yaml", "version: v2\nmodules:\n  - path: .\ndeps:\n  - buf.build/bufbuild/protovalidate\n  - buf.build/googleapis/googleapis\n")
	writeGenTestFile(t, root, "buf.gen.yaml", "version: v2\nplugins:\n  - local: protoc-gen-go\n    out: .\n    opt: paths=source_relative\n  - local: protoc-gen-go-grpc\n    out: .\n    opt: paths=source_relative\n")
	writeGenTestFile(t, root, "buf.gen.config.yaml", "version: v2\nplugins:\n  - local: protoc-gen-go\n    out: .\n    opt: paths=source_relative\n")
	appDir := filepath.Join("app", "service", "fulfillment")
	writeGenTestFile(t, root, filepath.Join(appDir, "cmd", "main.go"), apiMainFixture)
	writeGenTestFile(t, root, filepath.Join(appDir, "cmd", "wire.go"), apiWireFixture)
	writeGenTestFile(t, root, filepath.Join(appDir, "configs", "config.yaml"), apiConfigFixture)
	writeGenTestFile(t, root, filepath.Join(appDir, "internal", "conf", "conf.proto"), apiConfProtoFixture)
	writeGenTestFile(t, root, filepath.Join(appDir, "internal", "data", "data.go"), apiDataGoFixture)
	writeGenTestFile(t, root, filepath.Join(appDir, "internal", "server", "grpc.go"), apiGRPCFixture)
	writeGenTestFile(t, root, filepath.Join(appDir, "internal", "server", "server.go"), apiServerFixture)
	writeGenTestFile(t, root, filepath.Join(appDir, "internal", "biz", "biz.go"), apiBizGoFixture)
	writeGenTestFile(t, root, filepath.Join(appDir, "internal", "biz", "fulfillment.go"), apiBizServiceFixture)
	writeGenTestFile(t, root, filepath.Join(appDir, "internal", "biz", "repo.go"), apiRepoFixture)
	writeGenTestFile(t, root, filepath.Join(appDir, "internal", "service", "service.go"), apiServiceGoFixture)
	writeGenTestFile(t, root, filepath.Join(appDir, "internal", "service", "fulfillment.go"), apiServiceImplFixture)
	writeGenTestFile(t, root, filepath.Join("api", "fulfillment", "v1", "fulfillment.proto"), apiPlaceholderProtoFixture)
	return root
}

// writeStoreProto writes the standard CRUD proto gen proto would leave in the
// fixture app, so gen api has a contract to wire. The renderer is the same one
// gen proto uses; its content is asserted by the gen proto tests.
func writeStoreProto(t *testing.T, root string) {
	t.Helper()
	repos, err := bizrepo.Scan(apiRepoFixture)
	if err != nil {
		t.Fatalf("scan fixture repo: %v", err)
	}
	if len(repos) != 1 {
		t.Fatalf("fixture declares %d Repos, want 1", len(repos))
	}
	content, err := crudproto.Render(apiApp, genModule, repos[0])
	if err != nil {
		t.Fatalf("render store proto: %v", err)
	}
	writeGenTestFile(t, root, filepath.Join("api", apiApp, "v1", "store.proto"), content)
}

// newAPIInterfaceProject writes an interface application with a hand-written
// proto and a biz/repo.go carrying one downstream Repo, for --all runs that
// only process existing protos.
func newAPIInterfaceProject(t *testing.T) string {
	t.Helper()
	root := newAPIServiceProject(t)
	writeGenTestFile(t, root, "kratos-kit.toml", "schema = 1\n\n[project]\nname = \"demo\"\n\n[[app]]\nname = \"staff\"\nlayer = \"interface\"\nport = 8080\nimage = \"demo/staff\"\n")
	writeGenTestFile(t, root, filepath.Join("app", "interface", "staff", "cmd", "main.go"), apiInterfaceMainFixture)
	writeGenTestFile(t, root, filepath.Join("app", "interface", "staff", "cmd", "wire.go"), apiInterfaceWireFixture)
	writeGenTestFile(t, root, filepath.Join("app", "interface", "staff", "configs", "config.yaml"), apiConfigFixture)
	writeGenTestFile(t, root, filepath.Join("app", "interface", "staff", "internal", "conf", "conf.proto"), apiConfProtoFixture)
	writeGenTestFile(t, root, filepath.Join("app", "interface", "staff", "internal", "data", "data.go"), apiInterfaceDataGoFixture)
	writeGenTestFile(t, root, filepath.Join("app", "interface", "staff", "internal", "server", "http.go"), apiHTTPFixture)
	writeGenTestFile(t, root, filepath.Join("app", "interface", "staff", "internal", "server", "server.go"), apiServerFixture)
	writeGenTestFile(t, root, filepath.Join("app", "interface", "staff", "internal", "biz", "biz.go"), apiBizGoFixture)
	writeGenTestFile(t, root, filepath.Join("app", "interface", "staff", "internal", "biz", "staff.go"), apiBizServiceFixture)
	writeGenTestFile(t, root, filepath.Join("app", "interface", "staff", "internal", "biz", "repo.go"), apiDownstreamRepoFixture)
	writeGenTestFile(t, root, filepath.Join("app", "interface", "staff", "internal", "service", "service.go"), apiServiceGoFixture)
	writeGenTestFile(t, root, filepath.Join("app", "interface", "staff", "internal", "service", "staff.go"), apiStaffServiceFixture)
	writeGenTestFile(t, root, filepath.Join("api", "staff", "v1", "staff.proto"), apiStaffProtoFixture)
	return root
}

const apiApp = "fulfillment"

const apiMainFixture = `package main

import (
	"flag"
	"log/slog"
	"os"

	"` + genModule + `/app/service/fulfillment/internal/conf"
	"` + genModule + `/app/service/fulfillment/internal/data"

	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/config"
	"github.com/go-kratos/kratos/v3/config/env"
	"github.com/go-kratos/kratos/v3/config/file"
	"github.com/go-kratos/kratos/v3/log"
	"github.com/go-kratos/kratos/v3/transport/grpc"
)

func newApp(logger *slog.Logger, gs *grpc.Server, _ *data.Data) *kratos.App {
	return kratos.New(kratos.ID("fulfillment"), kratos.Name("fulfillment"), kratos.Logger(logger), kratos.Server(gs))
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
	app, cleanup, err := wireApp(bc.Server, bc.Data, logger)
	if err != nil {
		panic(err)
	}
	defer cleanup()
	if err := app.Run(); err != nil {
		panic(err)
	}
}
`

const apiWireFixture = `//go:build wireinject
// +build wireinject

package main

import (
	"log/slog"

	"` + genModule + `/app/service/fulfillment/internal/biz"
	"` + genModule + `/app/service/fulfillment/internal/conf"
	"` + genModule + `/app/service/fulfillment/internal/data"
	"` + genModule + `/app/service/fulfillment/internal/server"
	"` + genModule + `/app/service/fulfillment/internal/service"

	"github.com/go-kratos/kratos/v3"
	"github.com/google/wire"
)

// wireApp init kratos application.
// kratos-kit:wire-params
func wireApp(*conf.Server, *conf.Data, *slog.Logger) (*kratos.App, func(), error) {
	panic(wire.Build(server.ProviderSet, data.ProviderSet, biz.ProviderSet, service.ProviderSet, newApp))
}
`

const apiConfigFixture = `server:
  grpc:
    network: tcp
    address: 0.0.0.0:9004
    timeout: 1s
`

const apiConfProtoFixture = `syntax = "proto3";

package fulfillment.conf.v1;

// kratos-kit:conf-imports
import "buf/validate/validate.proto";

option go_package = "` + genModule + `/app/service/fulfillment/internal/conf;conf";

message Bootstrap {
  Server server = 1 [(buf.validate.field).required = true];
  Data data = 2 [(buf.validate.field).required = true];
}

message Server {
  ServerGRPC grpc = 1 [(buf.validate.field).required = true];
}

message ServerGRPC {
  string network = 1;
  string address = 2 [(buf.validate.field).string.min_len = 1];
  string timeout = 3;
}

message Data {
  // kratos-kit:conf-fields
}
`

const apiDataGoFixture = `package data

import "github.com/google/wire"

// kratos-kit:providers
var ProviderSet = wire.NewSet(NewData)
`

const apiGRPCFixture = `// Package server 把生成的 RPC 绑到传输上，不做业务判断。
package server

import (
	v1 "` + genModule + `/api/fulfillment/v1"
	"` + genModule + `/app/service/fulfillment/internal/conf"
	"` + genModule + `/app/service/fulfillment/internal/service"

	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/transport/grpc"
)

// NewGRPCServer 注册生成的 gRPC 实现。
func NewGRPCServer(c *conf.Server, svc *service.FulfillmentService) *grpc.Server {
	gc := c.GetGrpc()
	srv := grpc.NewServer(
		grpc.Address(gc.Address),
		grpc.Network(gc.Network),
		grpc.Middleware(
			recovery.Recovery(),
			validationMiddleware(),
		),
	)
	v1.RegisterFulfillmentServer(srv, svc)
	return srv
}
`

const apiServerFixture = `package server

import "github.com/google/wire"

// ProviderSet 登记本层入站传输。新增传输只改这里。
var ProviderSet = wire.NewSet(NewGRPCServer)
`

const apiBizGoFixture = `package biz

import "github.com/google/wire"

// ProviderSet 登记本层用例构造器。新增用例在构造函数旁登记，wire.go 不动。
var ProviderSet = wire.NewSet(NewFulfillmentUsecase)
`

const apiBizServiceFixture = `// Package biz 是用例与纯逻辑层：不 import transport，也不 import data 的实现。
package biz

import "context"

// FulfillmentUsecase 是骨架期的连通性用例；业务用例随首个业务切片加入。
type FulfillmentUsecase struct{}

// NewFulfillmentUsecase 装配用例。
func NewFulfillmentUsecase() *FulfillmentUsecase { return &FulfillmentUsecase{} }

// Ping 回显入参，只验证「传输 → 用例」链路通。
func (uc *FulfillmentUsecase) Ping(_ context.Context, msg string) string { return msg }
`

// apiRepoFixture is a biz/repo.go gen data would leave for one table: the
// domain struct plus the Repo port.
const apiRepoFixture = `package biz

import (
	"context"
	"time"
)

// Store 是表 stores 的领域结构：主键、主数据列与 *time.Time 时间列。
type Store struct {
	ID        int64
	Name      string
	Email     *string
	CreatedAt *time.Time
}

// StoreRepo 是表 stores 的仓储端口；data 的实现是 data/stores.go。
type StoreRepo interface {
	FindByID(ctx context.Context, ID int64) (*Store, error)
	List(ctx context.Context, pageSize int32, pageToken string) (*ListStorePage, error)
	Create(ctx context.Context, m *Store) error
	Update(ctx context.Context, m *Store) error
	Delete(ctx context.Context, ID int64) error
}

// ListStorePage 是 Store 的 keyset 分页结果。
type ListStorePage struct {
	Items    []Store
	NextToken string
}
`

const apiServiceGoFixture = `package service

import "github.com/google/wire"

// ProviderSet 登记本层传输实现。新增 RPC service 只改这里。
var ProviderSet = wire.NewSet(NewFulfillmentService)
`

const apiServiceImplFixture = `// Package service 是传输层：只做校验与协议转换，业务在 biz。
package service

import (
	"context"

	v1 "` + genModule + `/api/fulfillment/v1"
	"` + genModule + `/app/service/fulfillment/internal/biz"
)

// FulfillmentService 实现生成的传输接口。
type FulfillmentService struct {
	v1.UnimplementedFulfillmentServer
	uc *biz.FulfillmentUsecase
}

// NewFulfillmentService 装配服务实现。
func NewFulfillmentService(uc *biz.FulfillmentUsecase) *FulfillmentService {
	return &FulfillmentService{uc: uc}
}

// Ping 是骨架期的连通性检查。
func (s *FulfillmentService) Ping(_ context.Context, req *v1.PingRequest) (*v1.PingResponse, error) {
	return &v1.PingResponse{Msg: s.uc.Ping(context.Background(), req.GetMsg())}, nil
}
`

const apiPlaceholderProtoFixture = `syntax = "proto3";

package fulfillment.v1;

import "buf/validate/validate.proto";

option go_package = "` + genModule + `/api/fulfillment/v1;v1";

// Fulfillment 是 fulfillment 的契约占位：骨架期只提供一条 Ping。
service Fulfillment {
  // perm: public
  rpc Ping(PingRequest) returns (PingResponse);
}

message PingRequest {
  string msg = 1;
}

message PingResponse {
  string msg = 1;
}
`

const apiInterfaceMainFixture = `package main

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
	"github.com/go-kratos/kratos/v3/transport/http"
)

func newApp(logger *slog.Logger, hs *http.Server, _ *data.Data) *kratos.App {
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
	app, cleanup, err := wireApp(bc.Server, bc.Data, logger)
	if err != nil {
		panic(err)
	}
	defer cleanup()
	if err := app.Run(); err != nil {
		panic(err)
	}
}
`

const apiInterfaceWireFixture = `//go:build wireinject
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
func wireApp(*conf.Server, *conf.Data, *slog.Logger) (*kratos.App, func(), error) {
	panic(wire.Build(server.ProviderSet, data.ProviderSet, biz.ProviderSet, service.ProviderSet, newApp))
}
`

const apiInterfaceDataGoFixture = `package data

import "github.com/google/wire"

// kratos-kit:providers
var ProviderSet = wire.NewSet(NewData)
`

const apiHTTPFixture = `// Package server 把生成的 RPC 绑到传输上，不做业务判断。
package server

import (
	nethttp "net/http"

	v1 "` + genModule + `/api/staff/v1"
	"` + genModule + `/app/interface/staff/internal/conf"
	"` + genModule + `/app/interface/staff/internal/service"

	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/transport/http"
)

// NewHTTPServer 注册生成的 HTTP handler。
func NewHTTPServer(c *conf.Server, svc *service.StaffService) *http.Server {
	hc := c.GetHttp()
	srv := http.NewServer(
		http.Address(hc.Address),
		http.Network(hc.Network),
		http.Middleware(
			recovery.Recovery(),
			validationMiddleware(),
		),
	)
	v1.RegisterStaffHTTPServer(srv, svc)
	// /healthz 只回答「进程活着」，不查依赖。
	srv.HandleFunc("/healthz", func(w nethttp.ResponseWriter, _ *nethttp.Request) {
		w.WriteHeader(nethttp.StatusOK)
		_, _ = w.Write([]byte("staff ok"))
	})
	return srv
}
`

const apiStaffServiceFixture = `// Package service 是传输层：只做校验与协议转换，业务在 biz。
package service

import (
	"context"

	v1 "` + genModule + `/api/fulfillment/v1"
	"` + genModule + `/app/interface/staff/internal/biz"
)

// StaffService 实现生成的传输接口。
type StaffService struct {
	v1.UnimplementedStaffServer
	uc *biz.StaffUsecase
}

// NewStaffService 装配服务实现。
func NewStaffService(uc *biz.StaffUsecase) *StaffService {
	return &StaffService{uc: uc}
}

// Ping 是骨架期的连通性检查。
func (s *StaffService) Ping(_ context.Context, req *v1.PingRequest) (*v1.PingResponse, error) {
	return &v1.PingResponse{Msg: s.uc.Ping(context.Background(), req.GetMsg())}, nil
}
`
const apiDownstreamRepoFixture = `package biz

import "context"

// Store 是 fulfillment.StoreService 的视图：适配器返回的领域结构。
type Store struct {
	StoreID string
	Name    string
}

// StoreRepo 实现下游 fulfillment.StoreService 的读端口；由 data 的适配器实现。
type StoreRepo interface {
	GetStore(ctx context.Context, storeID string) (*Store, error)
}
`

const apiStaffProtoFixture = `syntax = "proto3";

package staff.v1;

import "buf/validate/validate.proto";

option go_package = "` + genModule + `/api/staff/v1;v1";

// Staff 是 staff 的契约占位。
service Staff {
  // repo: StoreRepo.GetStore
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
  string name = 2;
}
`

func appServiceDir() string {
	return filepath.Join("app", "service", apiApp)
}

// runAPI executes one gen api command through the same-package command seam.
func runAPI(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut strings.Builder
	cmd := NewCommand(&fakeRunner{t: t, writeArtifacts: true})
	if len(args) > 0 && args[0] == "api" {
		args = args[1:]
	}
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

// TestGenApiAllGeneratesChain proves the happy path of a service app: gen api
// --all consumes the standard CRUD proto gen proto left, then generates the
// annotated service → usecase → Repo chain in its own files, the server
// registration and both ProviderSets.
func TestGenApiAllGeneratesChain(t *testing.T) {
	writeStoreProto(t, newAPIServiceProject(t))

	stdout, stderr, code := runAPI(t, "api", apiApp, "--all")
	if code != 0 {
		t.Fatalf("gen api exit code = %d; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}

	// The usecase: the annotated link calls the Repo port.
	bizService := mustRead2(t, filepath.Join(appServiceDir(), "internal", "biz", "store.go"))
	for _, want := range []string{
		"// StoreUsecase 是 Store 的用例：service 层按注解调用，链路到 StoreRepo 为止。",
		"type StoreUsecase struct {",
		"repo StoreRepo",
		"// NewStoreUsecase 装配用例。",
		"func NewStoreUsecase(repo StoreRepo) *StoreUsecase {",
		"func (uc *StoreUsecase) CreateStore(ctx context.Context, m *Store) error {",
		"return uc.repo.Create(ctx, m)",
		"func (uc *StoreUsecase) GetStore(ctx context.Context, ID int64) (*Store, error) {",
		"return uc.repo.FindByID(ctx, ID)",
		"func (uc *StoreUsecase) ListStores(ctx context.Context, pageSize int32, pageToken string) (*ListStorePage, error) {",
		"return uc.repo.List(ctx, pageSize, pageToken)",
		"func (uc *StoreUsecase) UpdateStore(ctx context.Context, m *Store) error {",
		"return uc.repo.Update(ctx, m)",
		"func (uc *StoreUsecase) DeleteStore(ctx context.Context, ID int64) error {",
		"return uc.repo.Delete(ctx, ID)",
	} {
		assertContains2(t, bizService, want)
	}

	// The service layer: request conversion + the usecase call.
	serviceFile := mustRead2(t, filepath.Join(appServiceDir(), "internal", "service", "store.go"))
	for _, want := range []string{
		"type StoreService struct {",
		"v1.UnimplementedStoreServiceServer",
		"// NewStoreService 装配服务实现。",
		"func (s *StoreService) CreateStore(ctx context.Context, req *v1.CreateStoreRequest) (*v1.CreateStoreResponse, error) {",
		"m := storeFromProto(req.GetStore())",
		"if err := s.uc.CreateStore(ctx, m); err != nil {",
		"func (s *StoreService) GetStore(ctx context.Context, req *v1.GetStoreRequest) (*v1.GetStoreResponse, error) {",
		"m, err := s.uc.GetStore(ctx, req.GetId())",
		"Store: storeToProto(m)",
		"func (s *StoreService) ListStores(ctx context.Context, req *v1.ListStoresRequest) (*v1.ListStoresResponse, error) {",
		"page, err := s.uc.ListStores(ctx, req.GetPageSize(), req.GetPageToken())",
		"items := make([]*v1.Store, 0, len(page.Items))",
		"func (s *StoreService) UpdateStore(ctx context.Context, req *v1.UpdateStoreRequest) (*v1.UpdateStoreResponse, error) {",
		"m, err := s.uc.GetStore(ctx, req.GetStore().GetId())",
		"applyStoreUpdateMask(m, req.GetStore(), req.GetUpdateMask().GetPaths())",
		"if err := s.uc.UpdateStore(ctx, m); err != nil {",
		"func (s *StoreService) DeleteStore(ctx context.Context, req *v1.DeleteStoreRequest) (*v1.DeleteStoreResponse, error) {",
		"if err := s.uc.DeleteStore(ctx, req.GetId()); err != nil {",
	} {
		assertContains2(t, serviceFile, want)
	}

	// Server registration: the new service is registered in the gRPC server.
	grpcGo := mustRead2(t, filepath.Join(appServiceDir(), "internal", "server", "grpc.go"))
	for _, want := range []string{
		"func NewGRPCServer(c *conf.Server, svc *service.FulfillmentService, storeSvc *service.StoreService) *grpc.Server {",
		"v1.RegisterStoreServiceServer(srv, storeSvc)",
	} {
		assertContains2(t, grpcGo, want)
	}

	// Both ProviderSets gain the new constructors.
	bizGo := mustRead2(t, filepath.Join(appServiceDir(), "internal", "biz", "biz.go"))
	assertContains2(t, bizGo, "wire.NewSet(NewFulfillmentUsecase, NewStoreUsecase)")
	serviceGo := mustRead2(t, filepath.Join(appServiceDir(), "internal", "service", "service.go"))
	assertContains2(t, serviceGo, "wire.NewSet(NewFulfillmentService, NewStoreService)")
}

// TestAppendServerRegistrationMultiLine pins parameter insertion into the app
// new multi-line constructor: service parameters go before the trailing
// server-params marker so component-installed middleware parameters stay
// after it, and a missing trailing comma is repaired.
func TestAppendServerRegistrationMultiLine(t *testing.T) {
	const withMarker = `package server

func NewGRPCServer(
	c *conf.Server,
	svc *service.FulfillmentService,
	// kratos-kit:server-params
	authCfg *conf.Auth,
) *grpc.Server {
	v1.RegisterFulfillmentServer(srv, svc)
	return srv
}
`
	got, err := appendServerRegistration(withMarker, apiServicePlan{Service: "StoreService"}, "storeSvc")
	if err != nil {
		t.Fatalf("appendServerRegistration: %v", err)
	}
	want := "svc *service.FulfillmentService,\n\tstoreSvc *service.StoreService,\n\t// kratos-kit:server-params\n\tauthCfg *conf.Auth,"
	if !strings.Contains(got, want) {
		t.Errorf("parameter not inserted before the marker:\n%s", got)
	}
	if !strings.Contains(got, "v1.RegisterStoreServiceServer(srv, storeSvc)") {
		t.Errorf("registration line missing:\n%s", got)
	}

	const noComma = `package server

func NewGRPCServer(
	c *conf.Server,
	svc *service.FulfillmentService
) *grpc.Server {
	v1.RegisterFulfillmentServer(srv, svc)
	return srv
}
`
	got, err = appendServerRegistration(noComma, apiServicePlan{Service: "StoreService"}, "storeSvc")
	if err != nil {
		t.Fatalf("appendServerRegistration: %v", err)
	}
	want = "svc *service.FulfillmentService,\n\tstoreSvc *service.StoreService,\n)"
	if !strings.Contains(got, want) {
		t.Errorf("multi-line parameter insertion is invalid:\n%s", got)
	}
}

// TestGenApiIdempotent proves repeated --all runs change nothing: files
// already carrying their generated content produce no write, and the tree
// stays byte-identical.
func TestGenApiIdempotent(t *testing.T) {
	root := newAPIServiceProject(t)
	writeStoreProto(t, root)
	if _, _, code := runAPI(t, "api", apiApp, "--all"); code != 0 {
		t.Fatalf("first run failed")
	}
	before := treeSnapshot2(t, root)
	if _, _, code := runAPI(t, "api", apiApp, "--all"); code != 0 {
		t.Fatalf("second run failed")
	}
	if after := treeSnapshot2(t, root); before != after {
		t.Errorf("repeated --all changed the tree:\n%s\n--\n%s", before, after)
	}
}

// TestGenApiHandEditedBodiesSurvive proves append-only methods: a hand-edited
// usecase method body is never overwritten by a re-run.
func TestGenApiHandEditedBodiesSurvive(t *testing.T) {
	root := newAPIServiceProject(t)
	writeStoreProto(t, root)
	if _, _, code := runAPI(t, "api", apiApp, "--all"); code != 0 {
		t.Fatalf("first run failed")
	}
	bizPath := filepath.Join(appServiceDir(), "internal", "biz", "store.go")
	orig := mustRead2(t, bizPath)
	handEdited := strings.Replace(orig, "return uc.repo.FindByID(ctx, ID)", "// 手写覆盖：业务定制\n\treturn uc.repo.FindByID(ctx, ID*2) //nolint", 1)
	writeGenTestFile(t, ".", bizPath, handEdited)
	if _, _, code := runAPI(t, "api", apiApp, "--all"); code != 0 {
		t.Fatalf("second run failed")
	}
	if after := mustRead2(t, bizPath); after != handEdited {
		t.Errorf("hand-edited method body was overwritten:\n%s", after)
	}
}

// TestGenApiProtoOnly proves --proto processes only the named file and never
// generates new protos.
func TestGenApiProtoOnly(t *testing.T) {
	newAPIServiceProject(t)
	if _, _, code := runAPI(t, "api", apiApp, "--proto", "api/fulfillment/v1/fulfillment.proto"); code != 0 {
		t.Fatalf("gen api --proto exit code = %d", code)
	}
	if _, err := readOptional(filepath.Join("api", apiApp, "v1", "store.proto")); err == nil {
		t.Errorf("--proto generated a new proto; only api/fulfillment/v1/fulfillment.proto exists")
	}
	files, _ := proto.ProtoFiles(filepath.Join("api", apiApp, "v1"))
	if len(files) != 1 {
		t.Errorf("api package holds %d proto files, want 1", len(files))
	}
}

// TestGenApiCheckPasses proves --check reads without writing and passes on an
// up-to-date API layer, running the stale-conf check step.
func TestGenApiCheckPasses(t *testing.T) {
	root := newAPIServiceProject(t)
	writeStoreProto(t, root)
	if _, _, code := runAPI(t, "api", apiApp, "--all"); code != 0 {
		t.Fatalf("generate failed")
	}
	stdout, _, code := runAPI(t, "api", apiApp, "--all", "--check")
	if code != 0 {
		t.Fatalf("check exit code = %d; stdout:\n%s", code, stdout)
	}
	assertContains2(t, stdout, "passed")
}

// TestGenApiCheckDetectsStaleConf proves --check fails non-zero when the
// checked-in conf.pb.go drifted from conf.proto (the fake runner
// regenerates the canonical content; a hand-edited artifact no longer
// matches).
func TestGenApiCheckDetectsStaleConf(t *testing.T) {
	root := newAPIServiceProject(t)
	writeStoreProto(t, root)
	if _, _, code := runAPI(t, "api", apiApp, "--all"); code != 0 {
		t.Fatalf("generate failed")
	}
	confPB := filepath.Join(appServiceDir(), "internal", "conf", "conf.pb.go")
	writeGenTestFile(t, ".", confPB, "// Code generated by protoc-gen-go. DO NOT EDIT.\n")
	stale := strings.Replace(mustRead2(t, confPB), "type Bootstrap struct", "// hand-edited drift", 1)
	writeGenTestFile(t, ".", confPB, stale)

	_, stderr, code := runAPI(t, "api", apiApp, "--all", "--check")
	if code == 0 {
		t.Fatalf("stale conf.pb.go passed --check; want non-zero")
	}
	if !strings.Contains(stderr, "conf.pb.go") && !strings.Contains(stderr, "drift") {
		t.Errorf("stderr = %q, want a stale-conf drift report", stderr)
	}
}

// TestGenApiCheckDetectsMissingImpl proves --check fails when a generated
// method is missing from the installed tree.
func TestGenApiCheckDetectsMissingImpl(t *testing.T) {
	root := newAPIServiceProject(t)
	writeStoreProto(t, root)
	if _, _, code := runAPI(t, "api", apiApp, "--all"); code != 0 {
		t.Fatalf("generate failed")
	}
	if err := os.Remove(filepath.Join(appServiceDir(), "internal", "service", "store.go")); err != nil {
		t.Fatalf("remove store.go: %v", err)
	}
	_, stderr, code := runAPI(t, "api", apiApp, "--all", "--check")
	if code == 0 {
		t.Fatalf("missing impl passed --check; want non-zero")
	}
	if !strings.Contains(stderr, "drift") {
		t.Errorf("stderr = %q, want a drift report", stderr)
	}
}

// TestGenApiAnnotationTargetMissing proves the refusal: an annotation naming
// a Repo interface or method that does not exist in biz/repo.go errors out.
func TestGenApiAnnotationTargetMissing(t *testing.T) {
	root := newAPIServiceProject(t)
	writeGenTestFile(t, root, filepath.Join("api", apiApp, "v1", "handwritten.proto"), `syntax = "proto3";

package fulfillment.v1;

option go_package = "`+genModule+`/api/fulfillment/v1;v1";

// OrderService 手写契约。
service OrderService {
  // repo: StoreRepo.MissingMethod
  rpc GetOrder(GetOrderRequest) returns (GetOrderResponse);
}

message GetOrderRequest {
  string order_id = 1;
}

message GetOrderResponse {
  string order_id = 1;
}
`)
	writeGenTestFile(t, root, filepath.Join("api", apiApp, "v1", "store.proto"), "package placeholder\n")
	_, stderr, code := runAPI(t, "api", apiApp, "--proto", "api/fulfillment/v1/handwritten.proto")
	if code == 0 {
		t.Fatalf("annotation to a missing repo method succeeded; want the refusal")
	}
	if !strings.Contains(stderr, "StoreRepo.MissingMethod") {
		t.Errorf("stderr = %q, want the missing annotation target", stderr)
	}
}

// TestGenApiUnannotatedTodoSkeleton proves unannotated RPCs get a compilable
// TODO skeleton with no Repo call.
func TestGenApiUnannotatedTodoSkeleton(t *testing.T) {
	root := newAPIServiceProject(t)
	writeGenTestFile(t, root, filepath.Join("api", apiApp, "v1", "inventory.proto"), `syntax = "proto3";

package fulfillment.v1;

option go_package = "`+genModule+`/api/fulfillment/v1;v1";

// InventoryService 手写契约：count 是复杂业务，无注解。
service InventoryService {
  rpc CountSku(CountSkuRequest) returns (CountSkuResponse);
  rpc Snapshot(SnapshotRequest) returns (SnapshotResponse);
  rpc Ping(PingRequest) returns (PingResponse);
}

message CountSkuRequest {
  string sku = 1;
}

message CountSkuResponse {
  int32 count = 1;
}

message SnapshotRequest {
}

message SnapshotResponse {
  google.protobuf.Timestamp at = 1;
}

message PingRequest {
}

message PingResponse {
}
`)
	if _, _, code := runAPI(t, "api", apiApp, "--proto", "api/fulfillment/v1/inventory.proto"); code != 0 {
		t.Fatalf("gen api --proto exit code = %d", code)
	}
	serviceFile := mustRead2(t, filepath.Join(appServiceDir(), "internal", "service", "inventory.go"))
	for _, want := range []string{
		"type InventoryService struct {",
		"func (s *InventoryService) CountSku(ctx context.Context, req *v1.CountSkuRequest) (*v1.CountSkuResponse, error) {",
		"// TODO 手写业务：调用 biz.InventoryUsecase。CountSku。",
	} {
		assertContains2(t, serviceFile, want)
	}
	bizService := mustRead2(t, filepath.Join(appServiceDir(), "internal", "biz", "inventory.go"))
	for _, want := range []string{
		"type InventoryUsecase struct{}",
		"func (uc *InventoryUsecase) CountSku(ctx context.Context, sku string) (int32, error) {",
		"// TODO 手写业务。",
		"return 0, nil",
		// Message-shaped results fall back to any with a nil zero.
		"func (uc *InventoryUsecase) Snapshot(ctx context.Context) (any, error) {",
		"return nil, nil",
		// Empty responses return only error.
		"func (uc *InventoryUsecase) Ping(ctx context.Context) (error) {",
		"return nil",
	} {
		assertContains2(t, bizService, want)
	}
}

// TestGenApiInterfaceAllProcessesHandwrittenProto proves an interface app
// processes its hand-written protos without generating CRUD protos, and
// still builds the annotated chain.
func TestGenApiInterfaceAllProcessesHandwrittenProto(t *testing.T) {
	newAPIInterfaceProject(t)
	stdout, stderr, code := runAPI(t, "api", "staff", "--all")
	if code != 0 {
		t.Fatalf("gen api exit code = %d; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if _, err := readOptional(filepath.Join("api", "staff", "v1", "store.proto")); err == nil {
		t.Errorf("interface app generated a CRUD proto; interface protos are hand-written")
	}
	serviceFile := mustRead2(t, filepath.Join("app", "interface", "staff", "internal", "service", "staff.go"))
	assertContains2(t, serviceFile, "m, err := s.uc.GetStore(ctx, req.GetStoreId())")
	bizService := mustRead2(t, filepath.Join("app", "interface", "staff", "internal", "biz", "staff.go"))
	assertContains2(t, bizService, "return uc.repo.GetStore(ctx, storeID)")
	httpGo := mustRead2(t, filepath.Join("app", "interface", "staff", "internal", "server", "http.go"))
	// The placeholder service already registers Staff; the annotated RPC
	// rides in the same service file, so no second registration is added and
	// the server file keeps its shape.
	assertContains2(t, httpGo, "func NewHTTPServer(c *conf.Server, svc *service.StaffService) *http.Server {")
}

// TestGenApiDryRunPrintsPlan proves --dry-run only prints the plan.
func TestGenApiDryRunPrintsPlan(t *testing.T) {
	root := newAPIServiceProject(t)
	writeStoreProto(t, root)
	stdout, _, code := runAPI(t, "api", apiApp, "--all", "--dry-run")
	if code != 0 {
		t.Fatalf("dry run exit code = %d", code)
	}
	for _, want := range []string{"store.go", "usecase", "service"} {
		assertContains2(t, stdout, want)
	}
	if _, err := readOptional(filepath.Join(appServiceDir(), "internal", "biz", "store.go")); err == nil {
		t.Errorf("dry run wrote files")
	}
}

// TestGenApiWithoutProtosHintsGenProto proves the split contract: gen api
// consumes the proto contract and names gen proto when there is none.
func TestGenApiWithoutProtosHintsGenProto(t *testing.T) {
	root := newAPIServiceProject(t)
	if err := os.Remove(filepath.Join(root, "api", apiApp, "v1", "fulfillment.proto")); err != nil {
		t.Fatalf("remove placeholder proto: %v", err)
	}
	_, stderr, code := runAPI(t, "api", apiApp, "--all")
	if code == 0 {
		t.Fatalf("gen api without protos succeeded; want the gen proto hint")
	}
	if !strings.Contains(stderr, "gen proto "+apiApp+" --all") {
		t.Errorf("stderr = %q, want the gen proto hint", stderr)
	}
}

// TestGenApiRejectsConflictingFlags proves the flag contract: --all with an
// explicit list is refused, --dry-run and --check are exclusive, and a
// missing --all/--proto list is refused.
func TestGenApiRejectsConflictingFlags(t *testing.T) {
	newAPIServiceProject(t)
	for _, args := range [][]string{
		{"api", apiApp, "--all", "--proto", "api/fulfillment/v1/fulfillment.proto"},
		{"api", apiApp, "--all", "--dry-run", "--check"},
		{"api", apiApp},
	} {
		if _, _, code := runAPI(t, args...); code == 0 {
			t.Errorf("gen api %v succeeded; want a usage refusal", args)
		}
	}
}

// TestGenApiNeedsProjectInit proves the metadata hint: a project without a
// registry errors with the project init hint instead of guessing.
func TestGenApiNeedsProjectInit(t *testing.T) {
	root := newAPIServiceProject(t)
	if err := os.Remove(filepath.Join(root, "kratos-kit.toml")); err != nil {
		t.Fatalf("remove metadata: %v", err)
	}
	_, stderr, code := runAPI(t, "api", apiApp, "--all")
	if code == 0 {
		t.Fatalf("gen api without metadata succeeded; want the project init hint")
	}
	if !strings.Contains(stderr, "project init") {
		t.Errorf("stderr = %q, want the project init hint", stderr)
	}
}

// TestGenApiInterfaceWithoutRepoFile allows an interface app whose API layer is
// TODO-only: no biz/repo.go is required, no CRUD proto is generated, and the
// hand-written proto gets compilable skeletons.
func TestGenApiInterfaceWithoutRepoFile(t *testing.T) {
	root := newAPIInterfaceProject(t)
	// Hand-written, annotation-free proto: complex business, TODO skeleton.
	writeGenTestFile(t, root, filepath.Join("api", "staff", "v1", "staff.proto"), `syntax = "proto3";

package staff.v1;

option go_package = "`+genModule+`/api/staff/v1;v1";

service Staff {
  rpc Ping(PingRequest) returns (PingResponse);
}

message PingRequest {
  string msg = 1;
}

message PingResponse {
  string msg = 1;
}
`)
	appDir := filepath.Join("app", "interface", "staff")
	for _, rel := range []string{"internal/biz/repo.go", "internal/biz/staff.go", "internal/service/staff.go"} {
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(filepath.Join(appDir, rel)))); err != nil {
			t.Fatalf("remove %s: %v", rel, err)
		}
	}

	stdout, stderr, code := runAPI(t, "api", "staff", "--all")
	if code != 0 {
		t.Fatalf("gen api interface without repo.go exit code = %d; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	biz := mustRead2(t, filepath.Join(root, appDir, "internal", "biz", "staff.go"))
	if !strings.Contains(biz, "TODO") {
		t.Errorf("biz skeleton lacks TODO:\n%s", biz)
	}
	svc := mustRead2(t, filepath.Join(root, appDir, "internal", "service", "staff.go"))
	if !strings.Contains(svc, "TODO") {
		t.Errorf("service skeleton lacks TODO:\n%s", svc)
	}
	if _, err := os.Stat(filepath.Join(root, "api", "staff", "v1", "store.proto")); err == nil {
		t.Errorf("gen api generated a CRUD proto for an interface app")
	}
}

// TestGenApiAdminAllGeneratesChain proves admin apps use the same chain
// generation and gRPC server registration as service apps under app/admin.
func TestGenApiAdminAllGeneratesChain(t *testing.T) {
	root := newAPIServiceProject(t)
	metaPath := filepath.Join(root, "kratos-kit.toml")
	data, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatalf("read metadata: %v", err)
	}
	writeGenTestFile(t, root, "kratos-kit.toml", strings.Replace(string(data), `layer = "service"`, `layer = "admin"`, 1))

	newDir := filepath.Join(root, "app", "admin", "fulfillment")
	if err := os.MkdirAll(filepath.Dir(newDir), 0o755); err != nil {
		t.Fatalf("mkdir app/admin: %v", err)
	}
	if err := os.Rename(filepath.Join(root, "app", "service", "fulfillment"), newDir); err != nil {
		t.Fatalf("move app to app/admin: %v", err)
	}
	err = filepath.WalkDir(newDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		updated := strings.ReplaceAll(string(raw), "app/service/fulfillment", "app/admin/fulfillment")
		if updated == string(raw) {
			return nil
		}
		return os.WriteFile(path, []byte(updated), 0o644)
	})
	if err != nil {
		t.Fatalf("rewrite admin fixture: %v", err)
	}
	writeStoreProto(t, root)

	stdout, stderr, code := runAPI(t, "api", apiApp, "--all")
	if code != 0 {
		t.Fatalf("gen api admin exit code = %d; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	serviceFile := mustRead2(t, filepath.Join(newDir, "internal", "service", "store.go"))
	assertContains2(t, serviceFile, `"`+genModule+`/app/admin/fulfillment/internal/biz"`)
	grpc := mustRead2(t, filepath.Join(newDir, "internal", "server", "grpc.go"))
	assertContains2(t, grpc, "v1.RegisterStoreServiceServer(srv, storeSvc)")
}
