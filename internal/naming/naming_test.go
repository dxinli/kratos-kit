package naming_test

import (
	"testing"

	"github.com/dxinli/kratos-kit/internal/naming"
)

func TestValidName(t *testing.T) {
	cases := []struct {
		name string
		want bool
	}{
		{"order-api", true},
		{"app", true},
		{"a1", true},
		{"a-b-c", true},
		{"order-", true},
		{"", false},
		{"Order", false},
		{"order_api", false},
		{"order.api", false},
		{"1order", false},
		{"-order", false},
		{"order api", false},
		{"order/api", false},
		{"ORDER", false},
	}
	for _, tc := range cases {
		if got := naming.ValidName(tc.name); got != tc.want {
			t.Errorf("ValidName(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestValidEnvPrefix(t *testing.T) {
	cases := []struct {
		prefix string
		want   bool
	}{
		{"ORDER", true},
		{"ORDER_API", true},
		{"A1_B2", true},
		{"A", true},
		{"", false},
		{"order", false},
		{"ORDER_", false},
		{"_ORDER", false},
		{"ORDER-API", false},
		{"1ORDER", false},
	}
	for _, tc := range cases {
		if got := naming.ValidEnvPrefix(tc.prefix); got != tc.want {
			t.Errorf("ValidEnvPrefix(%q) = %v, want %v", tc.prefix, got, tc.want)
		}
	}
}

func TestEnvPrefixFromName(t *testing.T) {
	cases := []struct {
		name string
		want string
	}{
		{"order-api", "ORDER_API"},
		{"order-", "ORDER"},
		{"layout", "LAYOUT"},
		{"my.app", "MY_APP"},
		{"a--b", "A__B"},
	}
	for _, tc := range cases {
		if got := naming.EnvPrefixFromName(tc.name); got != tc.want {
			t.Errorf("EnvPrefixFromName(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestPascalName(t *testing.T) {
	cases := []struct {
		name string
		want string
	}{
		{"order-api", "OrderApi"},
		{"app", "App"},
		{"a1-b2", "A1B2"},
		{"my-app-v2", "MyAppV2"},
		{"order-", "Order"},
	}
	for _, tc := range cases {
		if got := naming.PascalName(tc.name); got != tc.want {
			t.Errorf("PascalName(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestProtoPkg(t *testing.T) {
	cases := []struct {
		name string
		want string
	}{
		{"order-api", "order_api"},
		{"app", "app"},
		{"my-app-v2", "my_app_v2"},
	}
	for _, tc := range cases {
		if got := naming.ProtoPkg(tc.name); got != tc.want {
			t.Errorf("ProtoPkg(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}
}
