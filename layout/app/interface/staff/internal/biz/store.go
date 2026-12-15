package biz

import (
	"context"
	"time"

	"github.com/dxinli/layout/pkg/scope"

	"github.com/go-kratos/kratos/v3/errors"
)

// ErrScopeEncode 是本地序列化 scope 失败时的对外错误；根因留在 cause。
var ErrScopeEncode = errors.InternalServer("INTERNAL", "服务内部错误")

// Store 是后台门店视图；营业状态用字符串，新增状态不逼客户端升级。
type Store struct {
	StoreID          string
	CityID           string
	Name             string
	Status           string
	StatusReason     string
	ExpectedResumeAt *time.Time
}

// StoreRepo 是门店读端口，由 data 的下游适配器实现。
type StoreRepo interface {
	GetStore(ctx context.Context, sc scope.Scope, storeID string) (*Store, error)
}

// StoreUsecase 是后台门店查询用例。
type StoreUsecase struct {
	repo StoreRepo
}

// NewStoreUsecase 装配用例。
func NewStoreUsecase(repo StoreRepo) *StoreUsecase {
	return &StoreUsecase{repo: repo}
}

// GetStore 查询门店详情；下游错误原样返回（API-err-05）。
func (uc *StoreUsecase) GetStore(ctx context.Context, sc scope.Scope, storeID string) (*Store, error) {
	return uc.repo.GetStore(ctx, sc, storeID)
}
