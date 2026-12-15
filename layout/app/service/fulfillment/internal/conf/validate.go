package conf

import (
	"buf.build/go/protovalidate"
)

// Validate 执行 conf.proto 里声明的 buf.validate CEL 规则；启动时缺项直接失败（CFG-split-01）。
func (b *Bootstrap) Validate() error {
	return protovalidate.Validate(b)
}
