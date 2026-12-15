package proto

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// writeTestProto writes one proto file into dir, creating it first.
func writeTestProto(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

// TestScanServiceScalarResponseKeepsServiceView is the regression for a
// placeholder rpc: PingResponse{string msg} has one field, but that field is
// a scalar, not a message. The view must stay the service base name so gen
// data cannot generate a biz type named "string" (which would shadow the
// predeclared identifier across the whole biz package).
func TestScanServiceScalarResponseKeepsServiceView(t *testing.T) {
	cases := []struct {
		name  string
		field string
	}{
		{"string", "string msg = 1;"},
		{"int32", "int32 code = 1;"},
		{"bool", "bool ok = 1;"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeTestProto(t, dir, "fulfillment.proto", fmt.Sprintf(`syntax = "proto3";

package fulfillment.v1;

option go_package = "example.com/demo/api/fulfillment/v1;v1";

service Fulfillment {
  rpc Ping(PingRequest) returns (PingResponse);
}

message PingRequest {
  string msg = 1;
}

message PingResponse {
  %s
}
`, tc.field))

			service, err := ScanService(dir, "Fulfillment")
			if err != nil {
				t.Fatalf("ScanService: %v", err)
			}
			if service.ViewName != "Fulfillment" {
				t.Errorf("ViewName = %q, want the service base name Fulfillment", service.ViewName)
			}
			if service.ViewMessage != "" {
				t.Errorf("ViewMessage = %q, want empty for a scalar response", service.ViewMessage)
			}
			if len(service.ViewFields) != 0 {
				t.Errorf("ViewFields = %v, want empty for a scalar response", service.ViewFields)
			}
			if len(service.Methods) != 1 {
				t.Fatalf("methods = %d, want 1", len(service.Methods))
			}
			if service.Methods[0].Typed {
				t.Errorf("method Typed = true, want false for a scalar response")
			}
		})
	}
}

// TestScanServiceWrappedResponseUsesMessageView pins the typed path that the
// placeholder case must not disturb: GetStoreResponse{Store store} makes the
// wrapped message the view.
func TestScanServiceWrappedResponseUsesMessageView(t *testing.T) {
	dir := t.TempDir()
	writeTestProto(t, dir, "store.proto", `syntax = "proto3";

package fulfillment.v1;

option go_package = "example.com/demo/api/fulfillment/v1;v1";

service StoreService {
  rpc GetStore(GetStoreRequest) returns (GetStoreResponse);
}

message GetStoreRequest {
  string store_id = 1;
}

message GetStoreResponse {
  Store store = 1;
}

message Store {
  string store_id = 1;
  string name = 2;
}
`)

	service, err := ScanService(dir, "StoreService")
	if err != nil {
		t.Fatalf("ScanService: %v", err)
	}
	if service.ViewName != "Store" {
		t.Errorf("ViewName = %q, want Store", service.ViewName)
	}
	if service.ViewMessage != "Store" {
		t.Errorf("ViewMessage = %q, want Store", service.ViewMessage)
	}
	if len(service.ViewFields) != 2 {
		t.Errorf("ViewFields = %v, want the two Store fields", service.ViewFields)
	}
	if len(service.Methods) != 1 {
		t.Fatalf("methods = %d, want 1", len(service.Methods))
	}
	method := service.Methods[0]
	if !method.Typed {
		t.Errorf("method Typed = false, want true for a wrapped response")
	}
	if method.RespMessage != "Store" {
		t.Errorf("RespMessage = %q, want Store", method.RespMessage)
	}
	if len(method.WrapperFields) != 2 {
		t.Errorf("WrapperFields = %v, want the two Store fields", method.WrapperFields)
	}
}
