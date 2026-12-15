package biz

import "github.com/google/wire"

// ProviderSet 登记本层用例构造器。新增用例在构造函数旁登记，wire.go 不动。
var ProviderSet = wire.NewSet(NewFulfillmentUsecase, NewStoreUsecase)
