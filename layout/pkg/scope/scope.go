// Package scope 是后台查询的数据范围：角色能看到的门店与城市。
//
// 约定（ADR-0027）：接入层从已验签的 X-Scope 头解出 scope，服务间用 gRPC
// metadata 透传；每个仓储查询的第一个参数是 scope，SQL 用 store_id = ANY($n)
// 过滤。空 scope 表示「什么都看不到」，不是「不过滤」。
package scope

import (
	"context"
	"encoding/json"
	"strings"
)

// Scope 是数据范围。零值表示无任何可见数据。
type Scope struct {
	StoreIDs []string `json:"store_ids,omitempty"`
	CityIDs  []string `json:"city_ids,omitempty"`
}

// AllowsStore 判断门店是否在范围内。
func (s Scope) AllowsStore(storeID string) bool {
	for _, id := range s.StoreIDs {
		if id == storeID {
			return true
		}
	}
	return false
}

// AllowsCity 判断城市是否在范围内。
func (s Scope) AllowsCity(cityID string) bool {
	for _, id := range s.CityIDs {
		if id == cityID {
			return true
		}
	}
	return false
}

// IsEmpty 表示没有任何可见范围，调用方应在查库前直接拒绝。
func (s Scope) IsEmpty() bool { return len(s.StoreIDs) == 0 && len(s.CityIDs) == 0 }

// Normalize 去空白并去掉空元素。
func (s Scope) Normalize() Scope {
	out := Scope{StoreIDs: clean(s.StoreIDs), CityIDs: clean(s.CityIDs)}
	return out
}

func clean(in []string) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// Marshal 序列化为跨服务传递的 JSON。
func (s Scope) Marshal() (string, error) {
	b, err := json.Marshal(s)
	return string(b), err
}

// Unmarshal 解析 X-Scope / metadata 里的 JSON；空串返回零值。
func Unmarshal(raw string) (Scope, error) {
	var s Scope
	if raw == "" {
		return s, nil
	}
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return Scope{}, err
	}
	return s.Normalize(), nil
}

type ctxKey struct{}

// WithContext 把 scope 放进 ctx。
func WithContext(ctx context.Context, s Scope) context.Context {
	return context.WithValue(ctx, ctxKey{}, s)
}

// FromContext 取 scope；不存在时返回零值 + false。
func FromContext(ctx context.Context) (Scope, bool) {
	s, ok := ctx.Value(ctxKey{}).(Scope)
	return s, ok
}
