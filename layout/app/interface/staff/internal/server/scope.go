package server

import (
	"context"
	"strings"

	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"

	"github.com/dxinli/layout/pkg/scope"
)

// devScopeMiddleware 从骨架期假件 X-Dev-Scope-Stores 解出数据范围。
//
// TODO(ADR-0027): 换成验签后的 X-Scope 头；这里不做鉴权，缺失即空 scope
// （空 scope 查不到任何门店，默认拒绝）。
func devScopeMiddleware() middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			tr, ok := transport.FromServerContext(ctx)
			if !ok {
				return next(scope.WithContext(ctx, scope.Scope{}), req)
			}
			raw := tr.RequestHeader().Get("X-Dev-Scope-Stores")
			var ids []string
			for v := range strings.SplitSeq(raw, ",") {
				if v = strings.TrimSpace(v); v != "" {
					ids = append(ids, v)
				}
			}
			sc := scope.Scope{StoreIDs: ids}.Normalize()
			return next(scope.WithContext(ctx, sc), req)
		}
	}
}
