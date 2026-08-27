package crypto_test

import (
	"strings"
	"testing"

	"github.com/rezaali/digital-proof-service/internal/crypto"
)

func TestValidateHash_Valid(t *testing.T) {
	valid := "a83f91c2d4e5b6f7a83f91c2d4e5b6f7a83f91c2d4e5b6f7a83f91c2d4e5b6f7"
	got, err := crypto.ValidateHash(valid, crypto.AlgorithmSHA256)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != valid {
		t.Errorf("expected %s, got %s", valid, got)
	}
}

func TestValidateHash_Normalise(t *testing.T) {
	upper := "A83F91C2D4E5B6F7A83F91C2D4E5B6F7A83F91C2D4E5B6F7A83F91C2D4E5B6F7"
	got, err := crypto.ValidateHash(upper, crypto.AlgorithmSHA256)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != strings.ToLower(upper) {
		t.Errorf("expected lowercase hash, got %s", got)
	}
}

func TestValidateHash_Empty(t *testing.T) {
	_, err := crypto.ValidateHash("", crypto.AlgorithmSHA256)
	if err == nil {
		t.Fatal("expected error for empty hash")
	}
}

func TestValidateHash_WrongLength(t *testing.T) {
	_, err := crypto.ValidateHash("deadbeef", crypto.AlgorithmSHA256)
	if err == nil {
		t.Fatal("expected error for short hash")
	}
}

func TestValidateHash_NonHex(t *testing.T) {
	bad := strings.Repeat("z", 64)
	_, err := crypto.ValidateHash(bad, crypto.AlgorithmSHA256)
	if err == nil {
		t.Fatal("expected error for non-hex hash")
	}
}

func TestHashReader(t *testing.T) {
	data := "hello world"
	r := strings.NewReader(data)
	got, err := crypto.HashReader(r)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "b94d27b9934d3e08a52e52d7da7dabfac484efe37a5380ee9088f7ace2efcde9"
	if got != want {
		t.Errorf("got %s want %s", got, want)
	}
}

func TestIsAlgorithmSupported(t *testing.T) {
	if !crypto.IsAlgorithmSupported("SHA-256") {
		t.Error("SHA-256 should be supported")
	}
	if crypto.IsAlgorithmSupported("MD5") {
		t.Error("MD5 should not be supported")
	}
}
