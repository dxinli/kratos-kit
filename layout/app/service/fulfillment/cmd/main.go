// fulfillment 服务入口（Kratos layout 形态：配置 → 依赖注入 → 生命周期）。
package main

import (
	"flag"
	"log/slog"
	"os"

	"github.com/dxinli/layout/app/service/fulfillment/internal/conf"

	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/config"
	"github.com/go-kratos/kratos/v3/config/env"
	"github.com/go-kratos/kratos/v3/config/file"
	"github.com/go-kratos/kratos/v3/log"
	kgrpc "github.com/go-kratos/kratos/v3/transport/grpc"
)

// go build -ldflags "-X main.Version=x.y.z"（Name 默认取目录名，构建时也可覆盖）
var (
	// Name 是构建出的进程名。
	Name = "fulfillment"
	// Version 是构建时注入的版本。
	Version = "dev"
	// flagconf 是启动配置文件路径。
	flagconf string

	id, _ = os.Hostname()
)

func init() {
	flag.StringVar(&flagconf, "conf", "configs/config.yaml", "启动配置文件路径")
}

// newApp 组装进程；服务层是 gRPC-only（健康检查用内置 grpc.health.v1）。
func newApp(logger *slog.Logger, gs *kgrpc.Server) *kratos.App {
	return kratos.New(
		kratos.ID(id),
		kratos.Name(Name),
		kratos.Version(Version),
		kratos.Metadata(map[string]string{}),
		kratos.Logger(logger),
		kratos.Server(gs),
	)
}

func main() {
	flag.Parse()

	logger := log.NewLogger(
		slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}),
	).With(
		slog.String("service.id", id),
		slog.String("service.name", Name),
		slog.String("service.version", Version),
	)
	log.SetDefault(logger)

	// 启动配置一次读完：文件提供结构与不敏感默认值，环境变量经 env source
	// 进入合并树，再由 config.yaml 的 ${KEY:default} 占位符落进嵌套字段。
	c := config.New(config.WithSource(
		file.NewSource(flagconf),
		env.NewSource("FULFILLMENT_"),
	))
	defer func() { _ = c.Close() }()

	if err := c.Load(); err != nil {
		panic(err)
	}
	var bc conf.Bootstrap
	if err := c.Scan(&bc); err != nil {
		panic(err)
	}
	if err := bc.Validate(); err != nil {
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
