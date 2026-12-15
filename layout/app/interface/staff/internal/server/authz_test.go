package server

import (
	"context"
	"net/http"
	"testing"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/transport"
)

// fakeHeader 是最小 Header 实现，只为构造请求头。
type fakeHeader map[string]string

func (h fakeHeader) Get(k string) string      { return h[k] }
func (h fakeHeader) Set(k, v string)          { h[k] = v }
func (h fakeHeader) Add(k, v string)          { h[k] = v }
func (h fakeHeader) Keys() []string           { return nil }
func (h fakeHeader) Values(_ string) []string { return nil }

// fakeTransport 模拟传输层上下文（operation + 请求头）。
type fakeTransport struct {
	op     string
	header fakeHeader
}

func (t *fakeTransport) Kind() transport.Kind            { return transport.KindHTTP }
func (t *fakeTransport) Endpoint() string                { return "http://test" }
func (t *fakeTransport) Operation() string               { return t.op }
func (t *fakeTransport) RequestHeader() transport.Header { return t.header }
func (t *fakeTransport) ReplyHeader() transport.Header   { return fakeHeader{} }

func TestAuthzMiddleware(t *testing.T) {
	next := func(context.Context, any) (any, error) { return "ok", nil }
	h := authzMiddleware()(next)

	cases := []struct {
		name    string
		op      string
		perms   string
		wantErr bool
	}{
		// 公开端点显式声明后放行。
		{name: "public endpoint", op: "/staff.v1.Staff/Ping"},
		// 有权限点才放行。
		{name: "declared with perm", op: "/staff.v1.StoreService/GetStore", perms: "store.detail"},
		// 漏声明默认拒绝。
		{name: "declared without perm", op: "/staff.v1.StoreService/GetStore", wantErr: true},
		// 未登记的 operation 默认拒绝。
		{name: "undeclared operation", op: "/staff.v1.Unknown/Do", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := transport.NewServerContext(context.Background(), &fakeTransport{
				op:     tc.op,
				header: fakeHeader{"X-Dev-Perms": tc.perms},
			})
			_, err := h(ctx, nil)
			if tc.wantErr {
				if err == nil {
					t.Fatal("期望拒绝，实际放行")
				}
				if got, want := errors.Code(err), http.StatusForbidden; got != want {
					t.Fatalf("Code() = %d, want %d", got, want)
				}
				if got, want := errors.Reason(err), "PERMISSION_DENIED"; got != want {
					t.Fatalf("Reason() = %q, want %q", got, want)
				}
				return
			}
			if err != nil {
				t.Fatalf("期望放行，实际 %v", err)
			}
		})
	}
}
