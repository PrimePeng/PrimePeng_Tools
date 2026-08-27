package pkg

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"io"

	"gongju-admin/backend/config"
)

// secretPrefix marks a stored value as AES-GCM encrypted (base64).
const secretPrefix = "enc:"

// secretKey derives a 32-byte AES key from the shared server secret (JWTSecret).
// Using the JWT secret keeps things simple: no extra config, and the key is the
// same one already trusted to sign tokens.
func secretKey() [32]byte {
	return sha256.Sum256([]byte(config.C.JWTSecret))
}

// EncryptSecret encrypts a plaintext secret with AES-GCM. The result is a
// "enc:"-prefixed, base64-encoded string that is safe to persist. Empty input
// yields an empty output (nothing to encrypt).
func EncryptSecret(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	key := secretKey()
	block, err := aes.NewCipher(key[:])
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
	ciphertext := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return secretPrefix + base64.StdEncoding.EncodeToString(ciphertext), nil
}

// DecryptSecret reverses EncryptSecret. Legacy plaintext values (no prefix) are
// returned as-is for backward compatibility. On any failure it returns an empty
// string rather than leaking garbage.
func DecryptSecret(stored string) string {
	if stored == "" {
		return ""
	}
	if len(stored) <= len(secretPrefix) || stored[:len(secretPrefix)] != secretPrefix {
		return stored // legacy plaintext
	}
	b, err := base64.StdEncoding.DecodeString(stored[len(secretPrefix):])
	if err != nil {
		return ""
	}
	key := secretKey()
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return ""
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return ""
	}
	ns := gcm.NonceSize()
	if len(b) < ns {
		return ""
	}
	nonce, ct := b[:ns], b[ns:]
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return ""
	}
	return string(plain)
}
