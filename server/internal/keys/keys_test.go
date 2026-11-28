package keys

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

const secretA = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
const secretB = "ff0102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

func sealer(t *testing.T, secret string) *Sealer {
	t.Helper()
	s, err := NewSealer(secret)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSealRoundTripAndBinding(t *testing.T) {
	s := sealer(t, secretA)
	const key = "sk-user-provided-key-123456"
	sealed, err := s.Seal(key, "job-1")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte(key)) {
		t.Fatal("sealed blob contains the key")
	}
	again, err := s.Seal(key, "job-1")
	if err != nil || bytes.Equal(sealed, again) {
		t.Fatalf("sealing is deterministic: %v", err)
	}
	opened, err := s.Open(sealed, "job-1")
	if err != nil || opened != key {
		t.Fatalf("%q %v", opened, err)
	}
	if _, err := s.Open(sealed, "job-2"); !errors.Is(err, ErrUnsealable) {
		t.Errorf("opened for another job: %v", err)
	}
	if _, err := sealer(t, secretB).Open(sealed, "job-1"); !errors.Is(err, ErrUnsealable) {
		t.Errorf("opened with another secret: %v", err)
	}
	sealed[len(sealed)-1] ^= 1
	if _, err := s.Open(sealed, "job-1"); !errors.Is(err, ErrUnsealable) {
		t.Errorf("opened tampered blob: %v", err)
	}
	if _, err := s.Open([]byte("short"), "job-1"); !errors.Is(err, ErrUnsealable) {
		t.Errorf("opened truncated blob: %v", err)
	}
}

func TestNewSealerRejectsBadSecrets(t *testing.T) {
	for _, secret := range []string{"", "abcd", strings.Repeat("zz", SecretBytes), secretA + "00"} {
		if _, err := NewSealer(secret); err == nil {
			t.Errorf("accepted %q", secret)
		}
	}
}

func TestValidateUserKey(t *testing.T) {
	if err := ValidateUserKey("sk-abcdefghijklmnop"); err != nil {
		t.Fatal(err)
	}
	invalid := []string{"", "short", strings.Repeat("a", maxKeyLength+1), "has space in the key value", "line\nbreak-in-key-value", "unicode-密钥-abcdefghijkl", "nul\x00byte-in-key-value"}
	for _, key := range invalid {
		if err := ValidateUserKey(key); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("accepted %q", key)
		}
	}
}
