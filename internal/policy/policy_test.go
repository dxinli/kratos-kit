package policy

import "testing"

func TestNormalizeValueAndKind(t *testing.T) {
	cases := []struct {
		in   any
		want any
		kind string
		ok   bool
	}{
		{in: "24h", want: "24h", kind: "string", ok: true},
		{in: true, want: true, kind: "bool", ok: true},
		{in: int64(20), want: int64(20), kind: "int", ok: true},
		{in: 7, want: int64(7), kind: "int", ok: true},
		{in: 1.5, want: nil, kind: "float64", ok: false},
		{in: []int{1}, want: nil, kind: "[]int", ok: false},
	}
	for _, tc := range cases {
		got, ok := NormalizeValue(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("NormalizeValue(%#v) = (%#v, %v), want (%#v, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
		if kind := Kind(tc.in); kind != tc.kind {
			t.Errorf("Kind(%#v) = %q, want %q", tc.in, kind, tc.kind)
		}
	}
}
