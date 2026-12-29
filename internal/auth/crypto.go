package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
)

func deriveKey32(masterKey string) ([]byte, error) {
	if masterKey == "" {
		return nil, errors.New("master key must not be empty")
	}
	sum := sha256.Sum256([]byte(masterKey))
	return sum[:], nil
}

// EncryptSecret encrypts a provider API key using AES-256-GCM and returns base64 ciphertext and nonce.
func EncryptSecret(plaintext, masterKey string) (ciphertextB64, nonceB64 string, err error) {
	key, err := deriveKey32(masterKey)
	if err != nil {
		return "", "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", "", err
	}
	sealed := gcm.Seal(nil, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(sealed), base64.StdEncoding.EncodeToString(nonce), nil
}

// DecryptSecret decrypts an AES-256-GCM encrypted provider API key.
func DecryptSecret(ciphertextB64, nonceB64, masterKey string) (string, error) {
	key, err := deriveKey32(masterKey)
	if err != nil {
		return "", err
	}
	ciphertext, err := base64.StdEncoding.DecodeString(ciphertextB64)
	if err != nil {
		return "", err
	}
	nonce, err := base64.StdEncoding.DecodeString(nonceB64)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
