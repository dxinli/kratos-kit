package server

import (
	"context"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/middleware"

	"github.com/dxinli/layout/pkg/scope"

	"google.golang.org/grpc/metadata"
)

// ErrInvalidScope 是 X-Scope 解析失败时的对外错误；根因留在 cause。
var ErrInvalidScope = errors.BadRequest("INVALID_ARGUMENT", "x-scope 不是合法 JSON")

// scopeMiddleware 把 gRPC metadata 里的 X-Scope 解进 ctx。
//
// 头格式非法按参数错误拒绝；缺失按空 scope 处理（默认看不到任何数据）。
// 这里只解析，不验签：验签在接入层与 platform 完成（ADR-0027），服务端再按
// scope 过滤数据。
func scopeMiddleware() middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			md, ok := metadata.FromIncomingContext(ctx)
			if !ok {
				return next(scope.WithContext(ctx, scope.Scope{}), req)
			}
			vals := md.Get("x-scope")
			if len(vals) == 0 {
				return next(scope.WithContext(ctx, scope.Scope{}), req)
			}
			sc, err := scope.Unmarshal(vals[0])
			if err != nil {
				return nil, ErrInvalidScope.WithCause(err)
			}
			return next(scope.WithContext(ctx, sc), req)
		}
	}
}
