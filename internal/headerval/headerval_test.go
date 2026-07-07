package headerval

import (
	"testing"
)

func TestValidateResponseHeaders(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{
			name:  "empty",
			input: "",
		},
		{
			name:  "valid single header",
			input: "Content-Type: application/json",
		},
		{
			name:  "valid multiple headers",
			input: "Content-Type: application/json\nX-Custom: foo",
		},
		{
			name:    "missing colon",
			input:   "InvalidHeader",
			wantErr: true,
		},
		{
			name:    "empty name",
			input:   ": value",
			wantErr: true,
		},
		{
			name:    "hop-by-hop rejected",
			input:   "Connection: keep-alive",
			wantErr: true,
		},
		{
			name:    "transfer-encoding rejected",
			input:   "Transfer-Encoding: chunked",
			wantErr: true,
		},
		{
			name:    "content-length rejected",
			input:   "Content-Length: 42",
			wantErr: true,
		},
		{
			name:  "duplicate headers allowed",
			input: "X-Custom: a\nX-Custom: b",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateResponseHeaders(tt.input)
			if tt.wantErr && err == nil {
				t.Error("expected error, got nil")
			}
			if !tt.wantErr && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestParseHeaders(t *testing.T) {
	input := "Content-Type: application/json\nX-Custom: foo\nX-Multi: bar"
	headers := ParseHeaders(input)

	if len(headers) != 3 {
		t.Fatalf("expected 3 headers, got %d", len(headers))
	}
	if headers[0][0] != "Content-Type" || headers[0][1] != "application/json" {
		t.Errorf("header 0: got %v", headers[0])
	}
	if headers[1][0] != "X-Custom" || headers[1][1] != "foo" {
		t.Errorf("header 1: got %v", headers[1])
	}
}
