package service

import (
	"context"

	v1 "github.com/dxinli/layout/api/staff/v1"
	"github.com/dxinli/layout/app/interface/staff/internal/biz"
	"github.com/dxinli/layout/pkg/scope"

	"google.golang.org/protobuf/types/known/timestamppb"
)

// StoreService 实现后台门店视图的 HTTP 契约。
//
// 本层只做协议转换：参数校验由 validate 中间件完成，权限点由 authz 中间件
// 按 operation 执行，错误（含下游 reason/code/message）原样透传（API-err-05）。
type StoreService struct {
	v1.UnimplementedStoreServiceServer
	uc *biz.StoreUsecase
}

// NewStoreService 装配传输实现。
func NewStoreService(uc *biz.StoreUsecase) *StoreService {
	return &StoreService{uc: uc}
}

// GetStore 查询门店详情；权限点见 proto 注释 perm: store.detail。
func (s *StoreService) GetStore(ctx context.Context, req *v1.GetStoreRequest) (*v1.GetStoreResponse, error) {
	sc, _ := scope.FromContext(ctx)
	st, err := s.uc.GetStore(ctx, sc, req.GetStoreId())
	if err != nil {
		return nil, err // 下游错误原样透传（API-err-05）。
	}
	return &v1.GetStoreResponse{Store: toProtoStore(st)}, nil
}

// toProtoStore 把 biz 视图转换为 staff 的 reply 视图。
func toProtoStore(st *biz.Store) *v1.GetStoreResponse_Store {
	out := &v1.GetStoreResponse_Store{
		StoreId:      st.StoreID,
		CityId:       st.CityID,
		Name:         st.Name,
		Status:       st.Status,
		StatusReason: st.StatusReason,
	}
	if st.ExpectedResumeAt != nil {
		out.ExpectedResumeAt = timestamppb.New(*st.ExpectedResumeAt)
	}
	return out
}
