// Package server 把生成的 RPC 绑到传输上，不做业务判断。
package server

import (
	v1 "github.com/dxinli/layout/api/fulfillment/v1"
	"github.com/dxinli/layout/app/service/fulfillment/internal/conf"
	"github.com/dxinli/layout/app/service/fulfillment/internal/service"

	"github.com/dxinli/layout/pkg/validation"
	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/transport/grpc"
)

// NewGRPCServer 注册生成的 gRPC 实现。
func NewGRPCServer(c *conf.Server, svc *service.FulfillmentService, storeSvc *service.StoreService) *grpc.Server {
	gc := c.GetGrpc()
	timeout, err := gc.GRPCTimeout()
	if err != nil {
		panic(err)
	}
	srv := grpc.NewServer(
		grpc.Address(gc.Address),
		grpc.Network(gc.Network),
		grpc.Timeout(timeout),
		grpc.Middleware(
			recovery.Recovery(),
			validation.Middleware(),
			// scope 从 metadata 解进 ctx，仓储据此过滤数据（ADR-0027）。
			scopeMiddleware(),
		),
	)
	v1.RegisterFulfillmentServer(srv, svc)
	v1.RegisterStoreServiceServer(srv, storeSvc)
	return srv
}
