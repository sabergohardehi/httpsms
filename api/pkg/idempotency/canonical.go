package idempotency

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

// Request is the sanitized, client-controlled portion of a single-message send.
// Server-derived routing and retry settings must not be included.
type Request struct {
	From        string
	To          string
	Content     string
	RequestID   string
	Attachments []string
	Encrypted   bool
	SendAt      *time.Time
}

// ValidateKey validates the exact Idempotency-Key header value. It deliberately
// does not trim or normalize the key: distinct supplied values remain distinct.
func ValidateKey(key string) error {
	if len(key) < 1 || len(key) > 128 {
		return fmt.Errorf("Idempotency-Key must contain 1 to 128 printable ASCII characters")
	}
	for i := 0; i < len(key); i++ {
		if key[i] < 0x20 || key[i] > 0x7e {
			return fmt.Errorf("Idempotency-Key must contain only printable ASCII characters")
		}
	}
	return nil
}

// HashKey returns the one-way SHA-256 digest persisted instead of the raw key.
func HashKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// CanonicalBytes serializes the sanitized request deterministically. A nil
// SendAt remains distinct from an explicitly supplied timestamp; attachment
// order is preserved because it can affect the resulting MMS.
func CanonicalBytes(request Request) ([]byte, error) {
	var sendAt *string
	if request.SendAt != nil {
		value := request.SendAt.UTC().Format(time.RFC3339Nano)
		sendAt = &value
	}

	canonical := struct {
		Version     int       `json:"version"`
		From        string    `json:"from"`
		To          string    `json:"to"`
		Content     string    `json:"content"`
		RequestID   string    `json:"request_id"`
		Attachments []string  `json:"attachments"`
		Encrypted   bool      `json:"encrypted"`
		SendAt      *string   `json:"send_at"`
	}{
		Version:     1,
		From:        request.From,
		To:          request.To,
		Content:     request.Content,
		RequestID:   request.RequestID,
		Attachments: request.Attachments,
		Encrypted:   request.Encrypted,
		SendAt:      sendAt,
	}
	return json.Marshal(canonical)
}

// HashRequest returns the version-1 canonical request digest.
func HashRequest(request Request) (string, error) {
	encoded, err := CanonicalBytes(request)
	if err != nil {
		return "", fmt.Errorf("canonicalize idempotent request: %w", err)
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}
