package service

import "github.com/google/wire"

// ProviderSet 登记本层传输实现。新增 RPC service 只改这里。
var ProviderSet = wire.NewSet(NewFulfillmentService, NewStoreService)
