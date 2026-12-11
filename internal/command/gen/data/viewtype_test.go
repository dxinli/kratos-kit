package data

import "testing"

// TestDownstreamViewType pins the proto-to-biz mapping used by the downstream
// view and its converter: scalars pass through, google.protobuf.Timestamp
// becomes *time.Time, declared enums become string, and other message shapes
// fall back to any so the generated skeleton still compiles.
func TestDownstreamViewType(t *testing.T) {
	enums := map[string]bool{"StoreBusinessStatus": true}
	cases := []struct {
		protoType  string
		goType     string
		conversion string
	}{
		{"string", "string", "direct"},
		{"optional string", "string", "direct"},
		{"bool", "bool", "direct"},
		{"int32", "int32", "direct"},
		{"sint64", "int64", "direct"},
		{"uint32", "uint32", "direct"},
		{"fixed64", "uint64", "direct"},
		{"float", "float32", "direct"},
		{"double", "float64", "direct"},
		{"bytes", "[]byte", "direct"},
		{"google.protobuf.Timestamp", "*time.Time", "time"},
		{".google.protobuf.Timestamp", "*time.Time", "time"},
		{"StoreBusinessStatus", "string", "enum"},
		{".fulfillment.v1.StoreBusinessStatus", "string", "enum"},
		{"Money", "any", "direct"},
		{"repeated string", "any", "direct"},
		{"map<string, string>", "any", "direct"},
	}
	for _, tc := range cases {
		goType, conversion := downstreamViewType(tc.protoType, enums)
		if goType != tc.goType || conversion != tc.conversion {
			t.Errorf("downstreamViewType(%q) = (%q, %q), want (%q, %q)",
				tc.protoType, goType, conversion, tc.goType, tc.conversion)
		}
	}
}
