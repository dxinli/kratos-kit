// Package data 是仓储实现层：sqlc 生成的读查询 + 手写 pgx 写路径。
//
// 约定（ADR-0022）：`sqlcgen.Queries` 不出本包；事务只有 `Tx(ctx, fn)`，
// 内部用同一个 `pgx.Tx`，两种查询混用不打架。
//
// 骨架期数据层可空转：DSN 为空时不建连接池，Data 仍可被注入，首个业务切片再落库。
package data

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/wire"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dxinli/layout/app/service/fulfillment/internal/conf"
)

// ProviderSet 登记 data 的构造器；仓储实现不出本包。
var ProviderSet = wire.NewSet(NewData, NewStoreRepo)

// Data 持有连接池；生命周期跟进程一致。
type Data struct {
	db *pgxpool.Pool
}

// NewData 建连接池并 ping 一次；失败即启动失败（ARCH-deg-01）。DSN 为空时返回空 Data。
func NewData(cfg *conf.Data) (*Data, func(), error) {
	if cfg == nil || cfg.Database == nil || cfg.Database.Source == "" {
		d := &Data{}
		return d, d.Close, nil
	}
	pc, err := pgxpool.ParseConfig(cfg.Database.Source)
	if err != nil {
		return nil, nil, fmt.Errorf("data: 解析 DSN: %w", err)
	}
	pc.MaxConns = cfg.Database.MaxOpenConns
	pc.MinConns = cfg.Database.MaxIdleConns
	lifetime, err := cfg.Database.ConnLifetime()
	if err != nil {
		return nil, nil, fmt.Errorf("data: %w", err)
	}
	if lifetime > 0 {
		pc.MaxConnLifetime = lifetime
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		return nil, nil, fmt.Errorf("data: 建连接池: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, nil, fmt.Errorf("data: ping 数据库: %w", err)
	}
	d := &Data{db: pool}
	return d, d.Close, nil
}

// Close 由 wire 的 cleanup 调用。
func (d *Data) Close() {
	if d.db != nil {
		d.db.Close()
	}
}

type txKey struct{}

// Tx 在同一个事务里执行 fn；fn 拿到的 ctx 里带着 tx，仓储方法据此切换连接。
func (d *Data) Tx(ctx context.Context, fn func(context.Context) error) error {
	if d.db == nil {
		return errors.New("data: 未配置数据库（data.database.source 为空）")
	}
	return pgx.BeginFunc(ctx, d.db, func(tx pgx.Tx) error {
		return fn(context.WithValue(ctx, txKey{}, tx))
	})
}
