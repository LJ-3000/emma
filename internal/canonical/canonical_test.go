package canonical

import (
	"encoding/hex"
	"testing"
)

func TestClassifyContentType(t *testing.T) {
	tests := []struct {
		ct   string
		want ContentTypeClass
	}{
		{"application/json", JSON},
		{"application/json; charset=utf-8", JSON},
		{"APPLICATION/JSON", JSON},
		{"application/vnd.api+json", JSON},
		{"application/xml", XML},
		{"text/xml", XML},
		{"application/soap+xml", XML},
		{"text/plain", Opaque},
		{"application/octet-stream", Opaque},
		{"multipart/form-data", Opaque},
		{"", Opaque},
	}

	for _, tt := range tests {
		got := ClassifyContentType(tt.ct)
		if got != tt.want {
			t.Errorf("ClassifyContentType(%q) = %d, want %d", tt.ct, got, tt.want)
		}
	}
}

func TestCanonicalizeJSON(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:  "sorted keys",
			input: `{"b":2,"a":1}`,
			want:  `{"a":1,"b":2}`,
		},
		{
			name:  "whitespace ignored",
			input: `{  "a" : 1 , "b" : 2  }`,
			want:  `{"a":1,"b":2}`,
		},
		{
			name:  "number normalization",
			input: `{"x":1.0}`,
			want:  `{"x":1}`,
		},
		{
			name:  "nested objects sorted",
			input: `{"z":{"b":2,"a":1},"a":0}`,
			want:  `{"a":0,"z":{"a":1,"b":2}}`,
		},
		{
			name:  "array order preserved",
			input: `[3,1,2]`,
			want:  `[3,1,2]`,
		},
		{
			name:    "invalid JSON",
			input:   `{invalid}`,
			wantErr: true,
		},
		{
			name:  "empty object",
			input: `{}`,
			want:  `{}`,
		},
		{
			name:  "string values",
			input: `{"hello":"world"}`,
			want:  `{"hello":"world"}`,
		},
		{
			name:  "boolean and null",
			input: `{"a":true,"b":false,"c":null}`,
			want:  `{"a":true,"b":false,"c":null}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Canonicalize([]byte(tt.input), JSON)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if string(got) != tt.want {
				t.Errorf("got %q, want %q", string(got), tt.want)
			}
		})
	}
}

func TestCanonicalizeXML(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{
			name:  "simple element",
			input: `<root><child>text</child></root>`,
		},
		{
			name:  "self-closing treated as open-close",
			input: `<root><empty/></root>`,
		},
		{
			name:  "attributes sorted",
			input: `<root b="2" a="1"/>`,
		},
		{
			name:  "comments stripped",
			input: `<root><!-- comment --><child/></root>`,
		},
		{
			name:    "invalid XML",
			input:   `<root><unclosed>`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Canonicalize([]byte(tt.input), XML)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestHash(t *testing.T) {
	h := Hash([]byte("test"))
	hex := hex.EncodeToString(h)
	// SHA-256 of "test"
	want := "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	if hex != want {
		t.Errorf("Hash(\"test\") = %s, want %s", hex, want)
	}
}

func TestSemanticEquivalence(t *testing.T) {
	// Two JSON bodies that should produce the same canonical hash
	a := `{"b": 2, "a": 1}`
	b := `{"a":1,"b":2}`

	hashA, err := CanonicalizeAndHash([]byte(a), "application/json")
	if err != nil {
		t.Fatalf("hash A: %v", err)
	}
	hashB, err := CanonicalizeAndHash([]byte(b), "application/json")
	if err != nil {
		t.Fatalf("hash B: %v", err)
	}

	if hex.EncodeToString(hashA) != hex.EncodeToString(hashB) {
		t.Error("semantically equivalent JSON should produce the same hash")
	}
}

func TestOpaqueByteForByte(t *testing.T) {
	a := `{"b": 2, "a": 1}`
	b := `{"a":1,"b":2}`

	hashA, _ := CanonicalizeAndHash([]byte(a), "text/plain")
	hashB, _ := CanonicalizeAndHash([]byte(b), "text/plain")

	if hex.EncodeToString(hashA) == hex.EncodeToString(hashB) {
		t.Error("opaque bodies with different bytes should NOT produce the same hash")
	}
}
