package outbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"fmt"
	"io"
)

// EncryptPayload encrypts an outbox event snapshot with AES-256-GCM. The
// event ID is authenticated as additional data so ciphertext cannot be moved
// to another outbox row without detection.
func EncryptPayload(plaintext, key []byte, eventID string) ([]byte, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("outbox encryption key must be exactly 32 bytes")
	}
	if eventID == "" {
		return nil, fmt.Errorf("outbox event ID is required")
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create outbox cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create outbox AEAD: %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("generate outbox nonce: %w", err)
	}

	return gcm.Seal(nonce, nonce, plaintext, []byte(eventID)), nil
}

// DecryptPayload authenticates and decrypts an outbox event snapshot.
func DecryptPayload(ciphertext, key []byte, eventID string) ([]byte, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("outbox encryption key must be exactly 32 bytes")
	}
	if eventID == "" {
		return nil, fmt.Errorf("outbox event ID is required")
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create outbox cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create outbox AEAD: %w", err)
	}
	if len(ciphertext) < gcm.NonceSize()+gcm.Overhead() {
		return nil, fmt.Errorf("outbox ciphertext is truncated")
	}

	nonce := ciphertext[:gcm.NonceSize()]
	encrypted := ciphertext[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, encrypted, []byte(eventID))
	if err != nil {
		return nil, fmt.Errorf("authenticate outbox payload: %w", err)
	}
	return plaintext, nil
}
