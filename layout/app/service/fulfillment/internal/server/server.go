package server

import "github.com/google/wire"

// ProviderSet 登记本层入站传输。新增传输只改这里。
// 业务接口只走 gRPC；健康检查由 Kratos grpc server 内置的 grpc.health.v1 提供。
var ProviderSet = wire.NewSet(NewGRPCServer)
