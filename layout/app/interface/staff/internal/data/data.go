// Package data 是 staff 的出站依赖层：一个下游 RPC service 一个适配器文件。
//
// 接入层不做业务判断，只聚合调用。出站 client 归 data；server 只放入站传输。
// 每个适配器独占一条 gRPC 连接；Data 负责按依赖顺序组装与统一关闭（ADR-0021）。
package data

import (
	stderrors "errors"

	"github.com/google/wire"

	"github.com/dxinli/layout/app/interface/staff/internal/conf"
)

// Data 汇总接入层依赖的下游适配器。
//
// 一个下游 RPC service 一个文件（store.go、后续的 queue.go…），每个适配器
// 各自持有一条 gRPC 连接；Data 只负责按依赖顺序组装和统一关闭，生命周期跟
// 进程一致。与 service 侧 Data 持有 pgxpool/仓储的形态对齐。
type Data struct {
	store *storeRepo
}

// NewData 建立全部下游连接；任一下游失败时直接返回错误，
// 由调用方在装配失败时退出进程，不会留下需要回收的半开连接。
func NewData(cfg *conf.Clients) (*Data, func(), error) {
	if cfg == nil {
		return nil, nil, stderrors.New("data: clients 未配置")
	}

	store, err := newStoreRepo(cfg.Fulfillment)
	if err != nil {
		return nil, nil, err
	}

	d := &Data{store: store}
	return d, d.Close, nil
}

// Close 关闭所有下游连接；新增下游时在这里补一行。
func (d *Data) Close() {
	if d == nil {
		return
	}
	if d.store != nil {
		_ = d.store.close()
	}
}

// ProviderSet 登记 data 的构造器；出站依赖只经 data。
var ProviderSet = wire.NewSet(NewData, NewStoreRepo)
