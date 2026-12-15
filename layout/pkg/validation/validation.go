// Package validation 把 protovalidate（buf.validate CEL）接到 Kratos 的校验中间件。
//
// Kratos v3 的 validate.Validator 支持自定义校验函数，官方示例就是 protovalidate：
// https://github.com/go-kratos/kratos/blob/main/middleware/validate/validate.go
package validation

import (
	"buf.build/go/protovalidate"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/middleware/validate"
	"google.golang.org/protobuf/proto"
)

// Middleware 返回校验中间件：请求实现 proto.Message 时按 buf.validate 规则执行 CEL。
// 规则写在 proto 里，生成代码不产出 Validate 方法（ADR-0098）。
func Middleware() middleware.Middleware {
	return validate.Validator(func(v any) error {
		if msg, ok := v.(proto.Message); ok {
			return protovalidate.Validate(msg)
		}
		return nil
	})
}
