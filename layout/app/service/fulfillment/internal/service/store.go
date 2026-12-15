package service

import (
	"context"

	v1 "github.com/dxinli/layout/api/fulfillment/v1"
	"github.com/dxinli/layout/app/service/fulfillment/internal/biz"
	"github.com/dxinli/layout/pkg/scope"

	"google.golang.org/protobuf/types/known/timestamppb"
)

// StoreService 实现门店查询的 gRPC 契约。
//
// 本层只做协议转换：参数校验由 validate 中间件完成，错误（biz 已稳定成
// Kratos 错误）原样返回，不在此重新分类。
type StoreService struct {
	v1.UnimplementedStoreServiceServer
	uc *biz.StoreUsecase
}

// NewStoreService 装配传输实现。
func NewStoreService(uc *biz.StoreUsecase) *StoreService {
	return &StoreService{uc: uc}
}

// GetStore 查询门店详情；scope 从 ctx（gRPC metadata）取。
func (s *StoreService) GetStore(ctx context.Context, req *v1.GetStoreRequest) (*v1.GetStoreResponse, error) {
	sc, _ := scope.FromContext(ctx)
	store, err := s.uc.GetStore(ctx, sc, req.GetStoreId())
	if err != nil {
		return nil, err
	}
	return &v1.GetStoreResponse{Store: toProtoStore(store)}, nil
}

// toProtoStore 把 domain 门店转换为契约结构。
func toProtoStore(store *biz.Store) *v1.Store {
	out := &v1.Store{
		StoreId:      store.StoreID,
		CityId:       store.CityID,
		Name:         store.Name,
		Status:       toProtoStatus(store.Status),
		StatusReason: store.StatusReason,
	}
	if store.ExpectedResumeAt != nil {
		out.ExpectedResumeAt = timestamppb.New(*store.ExpectedResumeAt)
	}
	return out
}

// toProtoStatus 把领域状态映射为契约枚举；未知值按 UNSPECIFIED 返回。
func toProtoStatus(s biz.StoreStatus) v1.StoreBusinessStatus {
	switch s {
	case biz.StoreStatusOpen:
		return v1.StoreBusinessStatus_STORE_BUSINESS_STATUS_OPEN
	case biz.StoreStatusResting:
		return v1.StoreBusinessStatus_STORE_BUSINESS_STATUS_RESTING
	case biz.StoreStatusPaused:
		return v1.StoreBusinessStatus_STORE_BUSINESS_STATUS_PAUSED
	case biz.StoreStatusClosed:
		return v1.StoreBusinessStatus_STORE_BUSINESS_STATUS_CLOSED
	default:
		return v1.StoreBusinessStatus_STORE_BUSINESS_STATUS_UNSPECIFIED
	}
}
