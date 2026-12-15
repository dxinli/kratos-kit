package server

// authz.go 是接入层的权限中间件：按传输 operation 查权限点表，service 不判权限。
//
// 为什么在这里：权限点是**接口契约**（proto 注释 perm:），执行属于入站传输的横切
// 关注点；散落在每个 service 方法里会漏、会重复、会和业务判断混在一起。
// 漏声明默认拒绝：operation 不在表里直接 403。

import (
	"context"
	"net/http"
	"strings"

	v1 "github.com/dxinli/layout/api/staff/v1"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
)

// reasonPermissionDenied 缺权限点/漏声明时对外统一的 reason（staff 自产）。
var reasonPermissionDenied = v1.ErrorReason_PERMISSION_DENIED.String()

// 权限中间件的拒绝错误集中在文件顶部；动态权限名走 errMissingPermission。
var (
	// ErrMissingAuthContext 表示请求没有可用的鉴权上下文。
	ErrMissingAuthContext = errors.Forbidden(reasonPermissionDenied, "缺少鉴权上下文")
	// ErrUndeclaredPermission 表示 operation 未登记权限点，按默认拒绝处理。
	ErrUndeclaredPermission = errors.Forbidden(reasonPermissionDenied, "接口未声明权限点，默认拒绝")
)

// errMissingPermission 构造「缺少某个具体权限点」的拒绝错误。
func errMissingPermission(perm string) error {
	return errors.Forbidden(reasonPermissionDenied, "缺少 "+perm+" 权限")
}

// operationPermissions 登记每个对外 RPC 的权限点；键是生成的 operation 常量值。
//
// 与 proto 注释 `perm:` 一一对应：staff 自己拒绝用 staff.v1.ErrorReason_PERMISSION_DENIED，
// 公开端点用 "public"（漏写即默认拒绝）。CI 需校验两处一致（ADR-0073）。
var operationPermissions = map[string]string{
	// Staff
	"/staff.v1.Staff/Ping": "public",
	// StoreService
	"/staff.v1.StoreService/GetStore": "store.detail",
}

// authzMiddleware 校验当前调用方是否拥有该 operation 要求的权限点。
//
// TODO(ADR-0027/0073): 权限位图由 platform 签发的 scope 头携带；骨架期读假件
// X-Dev-Perms（逗号分隔），与 devScopeMiddleware 同源。
func authzMiddleware() middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			tr, ok := transport.FromServerContext(ctx)
			if !ok {
				return nil, ErrMissingAuthContext
			}
			op := tr.Operation()
			if op == "" && isLivenessProbe(tr) {
				return next(ctx, req)
			}
			perm, declared := operationPermissions[op]
			if !declared {
				return nil, ErrUndeclaredPermission
			}
			if perm == "public" {
				return next(ctx, req)
			}
			if !hasPerm(ctx, perm) {
				return nil, errMissingPermission(perm)
			}
			return next(ctx, req)
		}
	}
}

// isLivenessProbe 放行 /healthz：它由 HandleFunc 注册，没有 operation。
// 只认精确路径，避免无 operation 的新路由被误放行。
func isLivenessProbe(tr transport.Transporter) bool {
	if htr, ok := tr.(interface{ Request() *http.Request }); ok {
		return htr.Request().URL.Path == "/healthz"
	}
	return false
}

// hasPerm 读骨架期假件 X-Dev-Perms（逗号分隔）。
func hasPerm(ctx context.Context, perm string) bool {
	tr, ok := transport.FromServerContext(ctx)
	if !ok {
		return false
	}
	for p := range strings.SplitSeq(tr.RequestHeader().Get("X-Dev-Perms"), ",") {
		if strings.TrimSpace(p) == perm {
			return true
		}
	}
	return false
}
