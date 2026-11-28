package keys

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
)

const (
	SecretBytes    = 32
	minKeyLength   = 16
	maxKeyLength   = 256
	firstPrintable = 0x21
	lastPrintable  = 0x7e
)

var (
	ErrInvalidKey = errors.New("model key is not valid")
	ErrUnsealable = errors.New("sealed key cannot be opened")
)

type Sealer struct {
	aead cipher.AEAD
}

func NewSealer(hexSecret string) (*Sealer, error) {
	secret, err := hex.DecodeString(hexSecret)
	if err != nil || len(secret) != SecretBytes {
		return nil, fmt.Errorf("seal secret must be %d bytes in hex", SecretBytes)
	}
	block, err := aes.NewCipher(secret)
	if err != nil {
		return nil, fmt.Errorf("prepare cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("prepare cipher: %w", err)
	}
	return &Sealer{aead: aead}, nil
}

func ValidateUserKey(key string) error {
	if len(key) < minKeyLength || len(key) > maxKeyLength {
		return ErrInvalidKey
	}
	for i := range len(key) {
		if key[i] < firstPrintable || key[i] > lastPrintable {
			return ErrInvalidKey
		}
	}
	return nil
}

func (s *Sealer) Seal(key, binding string) ([]byte, error) {
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("generate nonce: %w", err)
	}
	return s.aead.Seal(nonce, nonce, []byte(key), []byte(binding)), nil
}

func (s *Sealer) Open(sealed []byte, binding string) (string, error) {
	size := s.aead.NonceSize()
	if len(sealed) <= size {
		return "", ErrUnsealable
	}
	plain, err := s.aead.Open(nil, sealed[:size], sealed[size:], []byte(binding))
	if err != nil {
		return "", ErrUnsealable
	}
	return string(plain), nil
}
