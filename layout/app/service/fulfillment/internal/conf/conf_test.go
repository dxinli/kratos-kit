package conf_test

import (
	"testing"

	"github.com/dxinli/layout/app/service/fulfillment/internal/conf"
)

func validBootstrap() *conf.Bootstrap {
	return &conf.Bootstrap{
		Server: &conf.Server{
			Grpc: &conf.ServerGRPC{Address: ":9000"},
		},
		Data: &conf.Data{Database: &conf.Database{MaxOpenConns: 10, MaxIdleConns: 5}},
	}
}

func TestBootstrapValidateCEL(t *testing.T) {
	t.Run("合法配置通过", func(t *testing.T) {
		if err := validBootstrap().Validate(); err != nil {
			t.Fatalf("合法配置不应被拒绝: %v", err)
		}
	})

	t.Run("连接池 idle 大于 open 被拒绝", func(t *testing.T) {
		b := validBootstrap()
		b.Data.Database.MaxIdleConns = 11
		if err := b.Validate(); err == nil {
			t.Fatal("message 级 CEL 应拒绝 max_idle_conns > max_open_conns")
		}
	})

	t.Run("缺 server 被拒绝", func(t *testing.T) {
		b := validBootstrap()
		b.Server = nil
		if err := b.Validate(); err == nil {
			t.Fatal("required 规则应拒绝缺失的 server")
		}
	})
}
