package biz

import (
	"context"
	stderrors "errors"
	"time"

	v1 "github.com/dxinli/layout/api/fulfillment/v1"
	"github.com/dxinli/layout/pkg/scope"

	"github.com/go-kratos/kratos/v3/errors"
)

var (
	// ErrStoreNotFound 表示门店不存在，或不在调用方的数据范围内。
	// 两种情况在传输层映射为同一个 reason，避免调用方探测门店是否存在（ADR-0094）。
	ErrStoreNotFound = errors.NotFound(
		v1.ErrorReason_STORE_NOT_FOUND.String(),
		"门店不存在或不在数据范围内",
	)
	// ErrStoreQueryFailed 是门店查询的未预期失败；对外只暴露稳定文案，根因留在 cause。
	ErrStoreQueryFailed = errors.InternalServer("INTERNAL", "查询门店失败")
)

// StoreStatus 是营业四态（ADR-0048）；值必须与 PG enum 一致。
type StoreStatus string

const (
	// StoreStatusOpen 营业中。
	StoreStatusOpen StoreStatus = "open"
	// StoreStatusResting 休息中。
	StoreStatusResting StoreStatus = "resting"
	// StoreStatusPaused 暂停营业。
	StoreStatusPaused StoreStatus = "paused"
	// StoreStatusClosed 已打烊。
	StoreStatusClosed StoreStatus = "closed"
)

// Store 是门店主数据。
type Store struct {
	StoreID          string
	CityID           string
	Name             string
	Status           StoreStatus
	StatusReason     string
	ExpectedResumeAt *time.Time
}

// StoreRepo 是门店查询端口；第一个参数永远是 scope（ADR-0027）。
type StoreRepo interface {
	GetStore(ctx context.Context, sc scope.Scope, storeID string) (*Store, error)
}

// StoreUsecase 提供门店查询。
type StoreUsecase struct {
	repo StoreRepo
}

// NewStoreUsecase 装配用例。
func NewStoreUsecase(repo StoreRepo) *StoreUsecase {
	return &StoreUsecase{repo: repo}
}

// GetStore 查询一家门店；scope 为空时直接按不存在处理。
//
// 错误职责：仓储错误是实现细节，业务拒绝用 ErrStoreNotFound，其余在这里
// 稳定成 InternalServer 并保留 cause（kratos 官方 errors 指南）。
func (uc *StoreUsecase) GetStore(ctx context.Context, sc scope.Scope, storeID string) (*Store, error) {
	if sc.IsEmpty() {
		return nil, ErrStoreNotFound
	}
	st, err := uc.repo.GetStore(ctx, sc, storeID)
	if err != nil {
		if errors.Is(err, ErrStoreNotFound) {
			return nil, err
		}
		if _, ok := stderrors.AsType[*errors.Error](err); ok {
			return nil, err
		}
		return nil, ErrStoreQueryFailed.WithCause(err)
	}
	return st, nil
}
