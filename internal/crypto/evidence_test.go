package crypto_test

import (
	"testing"
	"time"

	"github.com/rezaali/digital-proof-service/internal/crypto"
)

func TestComputeEvidenceHash_Deterministic(t *testing.T) {
	ts := time.Date(2026, 8, 20, 7, 15, 0, 0, time.UTC)
	in := crypto.EvidenceInput{
		DocumentHash:         "a83f91c2d4e5b6f7a83f91c2d4e5b6f7a83f91c2d4e5b6f7a83f91c2d4e5b6f7",
		Timestamp:            ts,
		ProofID:              "550e8400-e29b-41d4-a716-446655440000",
		PreviousEvidenceHash: crypto.GenesisEvidenceHash(),
	}

	h1, err := crypto.ComputeEvidenceHash(in)
	if err != nil {
		t.Fatal(err)
	}
	h2, err := crypto.ComputeEvidenceHash(in)
	if err != nil {
		t.Fatal(err)
	}

	if h1 != h2 {
		t.Errorf("non-deterministic: %s != %s", h1, h2)
	}
	if len(h1) != 64 {
		t.Errorf("expected 64 hex chars, got %d", len(h1))
	}
}

func TestComputeEvidenceHash_ChainDiffers(t *testing.T) {
	ts := time.Date(2026, 8, 20, 7, 15, 0, 0, time.UTC)
	base := crypto.EvidenceInput{
		DocumentHash:         "a83f91c2d4e5b6f7a83f91c2d4e5b6f7a83f91c2d4e5b6f7a83f91c2d4e5b6f7",
		Timestamp:            ts,
		ProofID:              "550e8400-e29b-41d4-a716-446655440000",
		PreviousEvidenceHash: crypto.GenesisEvidenceHash(),
	}

	h1, _ := crypto.ComputeEvidenceHash(base)

	// Change one field — hash must differ
	modified := base
	modified.DocumentHash = "b94d27b9934d3e08a52e52d7da7dabfac484efe04294e576f4a385b27fab2e56" +
		"00" // padded to 64
	// actually provide a valid 64-char hex
	modified.DocumentHash = "b94d27b9934d3e08a52e52d7da7dabfac484efe04294e576f4a385b27fab2e5600"[:64]
	h2, _ := crypto.ComputeEvidenceHash(modified)

	if h1 == h2 {
		t.Error("changing document_hash must produce different evidence hash")
	}
}

func TestComputeEvidenceHash_MissingFields(t *testing.T) {
	_, err := crypto.ComputeEvidenceHash(crypto.EvidenceInput{})
	if err == nil {
		t.Fatal("expected error for empty input")
	}
}

func TestCanonicalTimestamp_PadsMicroseconds(t *testing.T) {
	ts := time.Date(2026, 8, 20, 7, 15, 0, 123400000, time.UTC)
	got := crypto.CanonicalTimestamp(ts)
	want := "2026-08-20T07:15:00.123400Z"
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestEvidenceHash_RoundTripAfterMicrosecondTruncate(t *testing.T) {
	nano := time.Date(2026, 8, 20, 7, 15, 0, 123456789, time.UTC)
	in := crypto.EvidenceInput{
		DocumentHash:         "a83f91c2d4e5b6f7a83f91c2d4e5b6f7a83f91c2d4e5b6f7a83f91c2d4e5b6f7",
		Timestamp:            nano,
		ProofID:              "550e8400-e29b-41d4-a716-446655440000",
		PreviousEvidenceHash: crypto.GenesisEvidenceHash(),
	}
	h1, err := crypto.ComputeEvidenceHash(in)
	if err != nil {
		t.Fatal(err)
	}

	// Simulate PostgreSQL: only microseconds survive.
	fromDB := in
	fromDB.Timestamp = nano.Truncate(time.Microsecond)
	h2, err := crypto.ComputeEvidenceHash(fromDB)
	if err != nil {
		t.Fatal(err)
	}
	if h1 != h2 {
		t.Fatalf("hash must survive microsecond truncate: %s != %s", h1, h2)
	}
}

func TestGenesisEvidenceHash(t *testing.T) {
	g := crypto.GenesisEvidenceHash()
	if len(g) != 64 {
		t.Errorf("genesis hash should be 64 chars, got %d", len(g))
	}
}
