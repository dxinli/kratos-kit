package data

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/dxinli/layout/app/service/fulfillment/internal/biz"
	"github.com/dxinli/layout/app/service/fulfillment/internal/data/sqlcgen"
	"github.com/dxinli/layout/pkg/scope"
)

// storeRepo 用 sqlc 生成的查询读门店。
type storeRepo struct {
	q *sqlcgen.Queries
}

// NewStoreRepo 绑定连接池并返回 biz 端口；DSN 为空时 q 为 nil，查询会返回明确错误。
func NewStoreRepo(d *Data) biz.StoreRepo {
	if d == nil || d.db == nil {
		return &storeRepo{}
	}
	return &storeRepo{q: sqlcgen.New(d.db)}
}

// GetStore 实现 biz.StoreRepo；scope 外与不存在都返回 biz.ErrStoreNotFound。
// 其他数据库错误原样上抛，由 biz 稳定成对外错误（本层不发明 reason）。
func (r *storeRepo) GetStore(ctx context.Context, sc scope.Scope, storeID string) (*biz.Store, error) {
	if r.q == nil {
		return nil, errors.New("data: 未配置数据库（data.database.source 为空）")
	}
	row, err := r.q.GetStore(ctx, sqlcgen.GetStoreParams{
		ScopeStoreIds: sc.StoreIDs,
		StoreID:       storeID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, biz.ErrStoreNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("data: 查询门店 %q: %w", storeID, err)
	}
	return toBizStore(row), nil
}

// toBizStore 把 sqlc 行映射成 biz 实体；只做字段搬运与类型收窄。
func toBizStore(row sqlcgen.GetStoreRow) *biz.Store {
	out := &biz.Store{
		StoreID:      row.StoreID,
		CityID:       row.CityID,
		Name:         row.Name,
		Status:       biz.StoreStatus(row.Status),
		StatusReason: row.StatusReason,
	}
	if row.ExpectedResumeAt.Valid {
		t := row.ExpectedResumeAt.Time
		out.ExpectedResumeAt = &t
	}
	return out
}
