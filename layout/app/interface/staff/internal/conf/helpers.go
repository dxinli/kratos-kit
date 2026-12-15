package conf

import (
	"fmt"
	"time"
)

// HTTPTimeout 解析 server.http.timeout。
func (s *ServerHTTP) HTTPTimeout() (time.Duration, error) {
	return parseDur(s.GetTimeout(), "server.http.timeout")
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
