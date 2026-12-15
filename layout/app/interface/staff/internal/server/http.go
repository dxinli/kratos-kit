// Package server 把生成的 RPC 绑到传输上，不做业务判断。
package server

import (
	nethttp "net/http"

	v1 "github.com/dxinli/layout/api/staff/v1"
	"github.com/dxinli/layout/app/interface/staff/internal/conf"
	"github.com/dxinli/layout/app/interface/staff/internal/service"

	"github.com/dxinli/layout/pkg/validation"
	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/transport/http"
)

// NewHTTPServer 注册生成的 HTTP handler。
func NewHTTPServer(c *conf.Server, svc *service.StaffService, storeSvc *service.StoreService) *http.Server {
	hc := c.GetHttp()
	timeout, err := hc.HTTPTimeout()
	if err != nil {
		panic(err) // 配置错误在 main 的 Validate 阶段已暴露；这里只是兜底。
	}
	srv := http.NewServer(
		http.Address(hc.Address),
		http.Network(hc.Network),
		http.Timeout(timeout),
		http.Middleware(
			recovery.Recovery(),
			devScopeMiddleware(),
			authzMiddleware(),
			validation.Middleware(),
		),
	)
	v1.RegisterStaffHTTPServer(srv, svc)
	v1.RegisterStoreServiceHTTPServer(srv, storeSvc)
	// /healthz 只回答「进程活着」，不查依赖：依赖不可用时的行为由降级矩阵决定
	// （docs/runbook.md OP-deg），把 DB/Redis 探测塞进 liveness 会让一次抖动引发重启风暴。
	srv.HandleFunc("/healthz", func(w nethttp.ResponseWriter, _ *nethttp.Request) {
		w.WriteHeader(nethttp.StatusOK)
		_, _ = w.Write([]byte("staff ok"))
	})
	return srv
}
