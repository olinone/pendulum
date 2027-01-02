package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"testing"

	"golang.org/x/crypto/argon2"
)

const (
	// Default Argon2id parameters for master key derivation.
	DefaultArgonTime    uint32 = 3
	DefaultArgonMemory  uint32 = 64 * 1024 // 64 MiB
	DefaultArgonThreads uint8  = 4
	KeyLen              uint32 = 32 // AES-256
	SaltLen                    = 16
	NonceLen                   = 12 // Standard GCM nonce size
)

var (
	ErrVaultLocked       = errors.New("workspace is locked")
	ErrInvalidPassword   = errors.New("invalid master password")
	ErrCorruptCiphertext = errors.New("corrupt ciphertext")
	ErrInvalidKDFParams  = errors.New("invalid KDF parameters")
	ErrInvalidEntityID   = errors.New("invalid entity ID")
)

// KDFParams stores Argon2id parameters in manifest.json so future migrations
// can upgrade cost factors without breaking existing vaults.
type KDFParams struct {
	Time    uint32 `json:"time"`
	Memory  uint32 `json:"memory"`
	Threads uint8  `json:"threads"`
	KeyLen  uint32 `json:"keyLen"`
}

// ProductionKDFParams returns the production Argon2id parameters.
func ProductionKDFParams() KDFParams {
	return KDFParams{
		Time:    DefaultArgonTime,
		Memory:  DefaultArgonMemory,
		Threads: DefaultArgonThreads,
		KeyLen:  KeyLen,
	}
}

// DefaultKDFParams returns the default Argon2id parameters.
// Under `go test`, it returns lightweight valid parameters so test suites stay
// fast without weakening production key derivation.
func DefaultKDFParams() KDFParams {
	if testing.Testing() {
		return KDFParams{
			Time:    1,
			Memory:  64,
			Threads: 1,
			KeyLen:  KeyLen,
		}
	}
	return ProductionKDFParams()
}

// GenerateSalt returns a cryptographically secure random salt.
func GenerateSalt() ([]byte, error) {
	salt := make([]byte, SaltLen)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, fmt.Errorf("generate salt: %w", err)
	}
	return salt, nil
}

// ValidateKDFParams checks that Argon2id parameters are safe and will not panic
// or allocate excessive memory.
func ValidateKDFParams(params KDFParams) error {
	if params.Time < 1 || params.Time > 64 {
		return fmt.Errorf("%w: time must be between 1 and 64", ErrInvalidKDFParams)
	}
	if params.Threads < 1 || params.Threads > 64 {
		return fmt.Errorf("%w: threads must be between 1 and 64", ErrInvalidKDFParams)
	}
	minMem := 8 * uint32(params.Threads)
	const maxMem uint32 = 1024 * 1024 // 1 GiB
	if params.Memory < minMem || params.Memory > maxMem {
		return fmt.Errorf("%w: memory must be between %d and %d KiB", ErrInvalidKDFParams, minMem, maxMem)
	}
	if params.KeyLen != KeyLen {
		return fmt.Errorf("%w: keyLen must be %d", ErrInvalidKDFParams, KeyLen)
	}
	return nil
}

// DeriveKey derives a 32-byte key from password and salt using Argon2id.
func DeriveKey(password string, salt []byte, params KDFParams) []byte {
	return argon2.IDKey([]byte(password), salt, params.Time, params.Memory, params.Threads, params.KeyLen)
}

// Encrypt encrypts plaintext with AES-256-GCM binding aad (file path / type)
// and returns a base64-encoded nonce||ciphertext string.
func Encrypt(key, plaintext, aad []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("create cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("create gcm: %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}

	sealed := gcm.Seal(nonce, nonce, plaintext, aad)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt decrypts a base64-encoded nonce||ciphertext string with AES-256-GCM
// verifying aad (file path / type).
func Decrypt(key []byte, encoded string, aad []byte) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCorruptCiphertext, err)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create gcm: %w", err)
	}

	nonceSize := gcm.NonceSize()
	if len(raw) < nonceSize {
		return nil, ErrCorruptCiphertext
	}

	nonce, ciphertext := raw[:nonceSize], raw[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return nil, ErrInvalidPassword
	}
	return plaintext, nil
}

// ZeroBytes wipes sensitive byte slices in memory.
func ZeroBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
	subtle.ConstantTimeCompare(b, b)
}
