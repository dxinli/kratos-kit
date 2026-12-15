// Package service 是传输层：只做校验与协议转换，业务在 biz。
package service

import (
	"context"

	v1 "github.com/dxinli/layout/api/staff/v1"
	"github.com/dxinli/layout/app/interface/staff/internal/biz"
)

// StaffService 实现生成的传输接口。
type StaffService struct {
	v1.UnimplementedStaffServer
	uc *biz.StaffUsecase
}

// NewStaffService 装配服务实现。
func NewStaffService(uc *biz.StaffUsecase) *StaffService {
	return &StaffService{uc: uc}
}

// Ping 是骨架期的连通性检查。
func (s *StaffService) Ping(_ context.Context, req *v1.PingRequest) (*v1.PingResponse, error) {
	return &v1.PingResponse{Msg: s.uc.Ping(context.Background(), req.GetMsg())}, nil
}
