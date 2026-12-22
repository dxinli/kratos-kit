package jsonout

import (
	"bytes"
	"strings"
	"testing"
)

func TestEncodeIndentedJSON(t *testing.T) {
	var buf bytes.Buffer
	if err := Encode(&buf, map[string]string{"key": "value"}); err != nil {
		t.Fatalf("Encode: %v", err)
	}
	want := "{\n  \"key\": \"value\"\n}\n"
	if buf.String() != want {
		t.Errorf("Encode = %q, want %q", buf.String(), want)
	}
}

func TestWriteFailureEnvelope(t *testing.T) {
	var buf bytes.Buffer
	body := struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}{Code: "invalid_input", Message: "bad"}
	if err := WriteFailure(&buf, body); err != nil {
		t.Fatalf("WriteFailure: %v", err)
	}
	out := buf.String()
	for _, want := range []string{`"ok": false`, `"error": {`, `"code": "invalid_input"`, `"message": "bad"`} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}
