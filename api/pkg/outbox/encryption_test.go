package outbox

import (
	"bytes"
	"testing"
)

func TestEncryptDecryptPayload(t *testing.T) {
	key := bytes.Repeat([]byte{0x42}, 32)
	plaintext := []byte(`{"type":"message.api.sent","content":"private"}`)
	encrypted, err := EncryptPayload(plaintext, key, "event-123")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encrypted, []byte("private")) {
		t.Fatal("ciphertext contains plaintext")
	}
	decrypted, err := DecryptPayload(encrypted, key, "event-123")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(decrypted, plaintext) {
		t.Fatalf("decrypted payload mismatch: %q", decrypted)
	}
}

func TestDecryptRejectsWrongEventID(t *testing.T) {
	key := bytes.Repeat([]byte{0x24}, 32)
	encrypted, err := EncryptPayload([]byte("payload"), key, "event-a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecryptPayload(encrypted, key, "event-b"); err == nil {
		t.Fatal("expected authentication failure for different event ID")
	}
}

func TestEncryptRejectsInvalidKey(t *testing.T) {
	if _, err := EncryptPayload([]byte("payload"), []byte("short"), "event"); err == nil {
		t.Fatal("expected invalid key length error")
	}
}
