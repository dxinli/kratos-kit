package data

import (
	"context"
	stderrors "errors"
	"fmt"
	"time"

	v1 "github.com/dxinli/layout/api/fulfillment/v1"
	"github.com/dxinli/layout/app/interface/staff/internal/biz"
	"github.com/dxinli/layout/app/interface/staff/internal/conf"
	"github.com/dxinli/layout/pkg/scope"

	"github.com/go-kratos/kratos/v3/errors"
	kgrpc "github.com/go-kratos/kratos/v3/transport/grpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// storeRepo 是 fulfillment.StoreService 的下游适配器，独占一条连接。
type storeRepo struct {
	client v1.StoreServiceClient
	conn   *grpc.ClientConn
}

// NewStoreRepo 把下游适配器暴露为 biz.StoreRepo；具体类型不出 data 包。
func NewStoreRepo(d *Data) biz.StoreRepo {
	return d.store
}

// newStoreRepo 建立到 fulfillment 的连接；endpoint 缺失直接启动失败（CFG）。
func newStoreRepo(cfg *conf.Fulfillment) (*storeRepo, error) {
	if cfg == nil || cfg.GetEndpoint() == "" {
		return nil, stderrors.New("data: clients.fulfillment.endpoint 未配置")
	}
	conn, err := kgrpc.NewClient(context.Background(),
		kgrpc.WithEndpoint(cfg.GetEndpoint()),
		kgrpc.WithTimeout(2*time.Second),
	)
	if err != nil {
		return nil, fmt.Errorf("data: 连接 fulfillment: %w", err)
	}
	return &storeRepo{client: v1.NewStoreServiceClient(conn), conn: conn}, nil
}

// close 关闭本下游连接。
func (r *storeRepo) close() error {
	if r == nil || r.conn == nil {
		return nil
	}
	return r.conn.Close()
}

// GetStore 调 fulfillment 查询门店；scope 经 withScope 下推（ADR-0027）。
//
// 下游错误用 errors.FromError 还原成 Kratos 错误，reason/code/message 不改写
// （API-err-05）；本层不新增业务错误。
func (r *storeRepo) GetStore(ctx context.Context, sc scope.Scope, storeID string) (*biz.Store, error) {
	ctx, err := withScope(ctx, sc)
	if err != nil {
		return nil, err
	}
	resp, err := r.client.GetStore(ctx, &v1.GetStoreRequest{StoreId: storeID})
	if err != nil {
		return nil, errors.FromError(err)
	}
	return toBizStore(resp.GetStore()), nil
}

// withScope 把 scope 编码进出站 metadata；编解码与头名是 data 的出站细节。
func withScope(ctx context.Context, sc scope.Scope) (context.Context, error) {
	raw, err := sc.Marshal()
	if err != nil {
		return nil, biz.ErrScopeEncode.WithCause(err)
	}
	return metadata.AppendToOutgoingContext(ctx,
		"x-scope", raw,
		"x-caller-service", "staff",
	), nil
}

// toBizStore 把下游契约映射成 staff 的 biz 视图。
func toBizStore(s *v1.Store) *biz.Store {
	if s == nil {
		return &biz.Store{}
	}
	out := &biz.Store{
		StoreID:      s.GetStoreId(),
		CityID:       s.GetCityId(),
		Name:         s.GetName(),
		Status:       toBizStatus(s.GetStatus()),
		StatusReason: s.GetStatusReason(),
	}
	if ts := s.GetExpectedResumeAt(); ts != nil {
		t := ts.AsTime()
		out.ExpectedResumeAt = &t
	}
	return out
}

// toBizStatus 把下游营业状态映射成后台视图的字符串（新增状态不逼客户端升级）。
func toBizStatus(s v1.StoreBusinessStatus) string {
	switch s {
	case v1.StoreBusinessStatus_STORE_BUSINESS_STATUS_OPEN:
		return "open"
	case v1.StoreBusinessStatus_STORE_BUSINESS_STATUS_RESTING:
		return "resting"
	case v1.StoreBusinessStatus_STORE_BUSINESS_STATUS_PAUSED:
		return "paused"
	case v1.StoreBusinessStatus_STORE_BUSINESS_STATUS_CLOSED:
		return "closed"
	default:
		return ""
	}
}
