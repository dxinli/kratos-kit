package server

import "github.com/google/wire"

// ProviderSet 登记本层入站传输。新增传输只改这里。
var ProviderSet = wire.NewSet(NewHTTPServer)
