package service

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-kratos/kratos/v3/errors"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
	"google.golang.org/grpc/status"

	fulfillmentv1 "github.com/dxinli/layout/api/fulfillment/v1"
	staffv1 "github.com/dxinli/layout/api/staff/v1"
)

// TestStaffErrorContract 锁定 staff 自己做出的业务拒绝（ADR-0094）：
// reason 是客户端分支依据，code 决定 HTTP 状态，message 是随服务发布的中文文案。
func TestStaffErrorContract(t *testing.T) {
	err := errors.NotFound(staffv1.ErrorReason_STORE_NOT_FOUND.String(), "门店不存在或不在可见范围")

	if got, want := errors.Code(err), http.StatusNotFound; got != want {
		t.Fatalf("Code() = %d, want %d", got, want)
	}
	if got, want := errors.Reason(err), "STORE_NOT_FOUND"; got != want {
		t.Fatalf("Reason() = %q, want %q", got, want)
	}
	if got, want := errors.FromError(err).Message, "门店不存在或不在可见范围"; got != want {
		t.Fatalf("Message = %q, want %q", got, want)
	}

	// 上层用 %w 包装后仍要能还原，否则 repo/biz 边界没法加根因。
	wrapped := fmt.Errorf("staff: %w", err)
	if got := errors.FromError(wrapped).Reason; got != "STORE_NOT_FOUND" {
		t.Fatalf("wrapped reason = %q, want %q", got, "STORE_NOT_FOUND")
	}
}

// TestDownstreamErrorPassesThrough 锁定 API-err-05：BFF 不翻译下游错误，
// reason/code/message 经 gRPC status 往返后保持不变。
func TestDownstreamErrorPassesThrough(t *testing.T) {
	downstream := errors.NotFound(fulfillmentv1.ErrorReason_STORE_NOT_FOUND.String(), "门店不存在")

	st, ok := status.FromError(downstream)
	if !ok {
		t.Fatalf("status.FromError(%v) = _, false", downstream)
	}
	recovered := errors.FromError(st.Err())

	if got, want := recovered.Code, int32(http.StatusNotFound); got != want {
		t.Fatalf("Code = %d, want %d", got, want)
	}
	if got, want := recovered.Reason, "STORE_NOT_FOUND"; got != want {
		t.Fatalf("Reason = %q, want %q", got, want)
	}
	if got, want := recovered.Message, "门店不存在"; got != want {
		t.Fatalf("Message = %q, want %q", got, want)
	}
}

func TestErrorEncoderWritesStatusAndReason(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/staff/stores/S001", nil)

	khttp.DefaultErrorEncoder(rec, req,
		errors.NotFound(staffv1.ErrorReason_STORE_NOT_FOUND.String(), "门店不存在或不在可见范围"))

	if got, want := rec.Code, http.StatusNotFound; got != want {
		t.Fatalf("HTTP status = %d, want %d", got, want)
	}

	var body struct {
		Code    int32  `json:"code"`
		Reason  string `json:"reason"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
	if body.Code != http.StatusNotFound {
		t.Errorf("body.code = %d, want %d", body.Code, http.StatusNotFound)
	}
	if body.Reason != "STORE_NOT_FOUND" {
		t.Errorf("body.reason = %q, want %q", body.Reason, "STORE_NOT_FOUND")
	}
	if body.Message != "门店不存在或不在可见范围" {
		t.Errorf("body.message = %q, want %q", body.Message, "门店不存在或不在可见范围")
	}
}
