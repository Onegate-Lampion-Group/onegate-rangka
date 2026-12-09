package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

// Cipher provides AES-256-GCM authenticated encryption for integration secrets.
type Cipher struct {
	key []byte
}

// NewCipher creates a Cipher from a 32-byte raw, hex (64 chars), or base64 key.
func NewCipher(keyStr string) (*Cipher, error) {
	var key []byte
	switch {
	case len(keyStr) == 64:
		b, err := hex.DecodeString(keyStr)
		if err != nil {
			return nil, fmt.Errorf("invalid hex encryption key: %w", err)
		}
		key = b
	case len(keyStr) == 32:
		key = []byte(keyStr)
	default:
		b, err := base64.StdEncoding.DecodeString(keyStr)
		if err != nil || len(b) != 32 {
			return nil, errors.New("APP_ENCRYPTION_KEY must be 32 bytes (raw, 64-char hex, or base64)")
		}
		key = b
	}
	return &Cipher{key: key}, nil
}

// Encrypt encrypts plaintext using AES-256-GCM and returns base64(nonce || ciphertext).
func (c *Cipher) Encrypt(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt decrypts base64(nonce || ciphertext) produced by Encrypt.
func (c *Cipher) Decrypt(encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonceSize := gcm.NonceSize()
	if len(raw) < nonceSize {
		return "", errors.New("ciphertext too short")
	}
	nonce, ciphertext := raw[:nonceSize], raw[nonceSize:]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
