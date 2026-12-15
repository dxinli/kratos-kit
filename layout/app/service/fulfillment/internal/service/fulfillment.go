// Package service 是传输层：只做校验与协议转换，业务在 biz。
package service

import (
	"context"

	v1 "github.com/dxinli/layout/api/fulfillment/v1"
	"github.com/dxinli/layout/app/service/fulfillment/internal/biz"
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
