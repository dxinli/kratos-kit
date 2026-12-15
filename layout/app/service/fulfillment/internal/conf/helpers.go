package conf

import (
	"fmt"
	"time"
)

// GRPCTimeout 解析 server.grpc.timeout。
func (s *ServerGRPC) GRPCTimeout() (time.Duration, error) {
	return parseDur(s.GetTimeout(), "server.grpc.timeout")
}

// ConnLifetime 解析 data.database.conn_max_lifetime，空值表示用驱动默认。
func (d *Database) ConnLifetime() (time.Duration, error) {
	return parseDur(d.GetConnMaxLifetime(), "data.database.conn_max_lifetime")
}

func parseDur(s, field string) (time.Duration, error) {
	if s == "" {
		return 0, nil // 空值表示用驱动默认。
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("conf: %s = %q 不是合法时长: %w", field, s, err)
	}
	if d < 0 {
		return 0, fmt.Errorf("conf: %s 不能为负", field)
	}
	return d, nil
}
