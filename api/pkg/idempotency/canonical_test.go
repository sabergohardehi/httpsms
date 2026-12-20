package idempotency

import (
	"strings"
	"testing"
	"time"
)

func TestValidateKey(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		wantErr bool
	}{
		{name: "one character", key: "a"},
		{name: "maximum length", key: strings.Repeat("a", 128)},
		{name: "space is printable", key: "key value"},
		{name: "empty", key: "", wantErr: true},
		{name: "too long", key: strings.Repeat("a", 129), wantErr: true},
		{name: "control byte", key: "key\nvalue", wantErr: true},
		{name: "non ASCII", key: "ключ", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateKey(test.key)
			if (err != nil) != test.wantErr {
				t.Fatalf("ValidateKey() error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}

func TestHashKeyDoesNotExposeRawKey(t *testing.T) {
	const key = "a-client-generated-high-entropy-key"
	if got := HashKey(key); got == key || len(got) != 64 {
		t.Fatalf("HashKey() = %q; expected a 64-character digest", got)
	}
}

func TestHashRequestDistinguishesNilSendAtFromTimestamp(t *testing.T) {
	base := Request{From: "+15550000001", To: "+15550000002", Content: "hello"}
	withoutSchedule, err := HashRequest(base)
	if err != nil {
		t.Fatal(err)
	}

	scheduled := base
	when := time.Date(2026, 12, 20, 12, 0, 0, 0, time.FixedZone("offset", 3600))
	scheduled.SendAt = &when
	withSchedule, err := HashRequest(scheduled)
	if err != nil {
		t.Fatal(err)
	}
	if withoutSchedule == withSchedule {
		t.Fatal("nil SendAt and explicit SendAt must have different hashes")
	}
}

func TestHashRequestPreservesAttachmentOrder(t *testing.T) {
	first := Request{From: "+15550000001", To: "+15550000002", Content: "hello", Attachments: []string{"a", "b"}}
	second := Request{From: first.From, To: first.To, Content: first.Content, Attachments: []string{"b", "a"}}
	a, err := HashRequest(first)
	if err != nil {
		t.Fatal(err)
	}
	b, err := HashRequest(second)
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("attachment order must affect the canonical hash")
	}
}

func TestHashRequestIncludesRequestID(t *testing.T) {
	first := Request{From: "+15550000001", To: "+15550000002", Content: "hello", RequestID: "request-a"}
	second := first
	second.RequestID = "request-b"

	firstHash, err := HashRequest(first)
	if err != nil {
		t.Fatal(err)
	}
	secondHash, err := HashRequest(second)
	if err != nil {
		t.Fatal(err)
	}
	if firstHash == secondHash {
		t.Fatal("different client RequestID values must produce different idempotency hashes")
	}
}
