package crypto

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

const genesisEvidenceHash = "0000000000000000000000000000000000000000000000000000000000000000"

// evidenceTimeLayout is a fixed-width UTC timestamp. PostgreSQL timestamptz
// stores microseconds, so we never hash nanoseconds — RFC3339Nano would also
// drop trailing zeros and fail a round-trip verify.
const evidenceTimeLayout = "2006-01-02T15:04:05.000000"

// GenesisEvidenceHash is the well-known sentinel used as the previousEvidenceHash
// for the very first proof in the chain.
func GenesisEvidenceHash() string { return genesisEvidenceHash }

// CanonicalTime truncates t to UTC microseconds so hashing and storage match.
func CanonicalTime(t time.Time) time.Time {
	return t.UTC().Truncate(time.Microsecond)
}

// CanonicalTimestamp is the exact string mixed into an evidence hash.
func CanonicalTimestamp(t time.Time) string {
	return CanonicalTime(t).Format(evidenceTimeLayout) + "Z"
}

// EvidenceInput holds all the fields that contribute to an evidence hash.
type EvidenceInput struct {
	DocumentHash         string
	Timestamp            time.Time
	ProofID              string
	PreviousEvidenceHash string
}

// ComputeEvidenceHash deterministically serialises the input and returns the
// SHA-256 digest as a lowercase hex string.
//
// Format (pipe-separated, no trailing pipe):
//
//	document_hash|timestamp|proof_id|previous_evidence_hash
func ComputeEvidenceHash(in EvidenceInput) (string, error) {
	if in.DocumentHash == "" || in.ProofID == "" {
		return "", fmt.Errorf("document_hash and proof_id must not be empty")
	}

	prevHash := in.PreviousEvidenceHash
	if prevHash == "" {
		prevHash = genesisEvidenceHash
	}

	payload := strings.Join([]string{
		in.DocumentHash,
		CanonicalTimestamp(in.Timestamp),
		in.ProofID,
		prevHash,
	}, "|")

	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:]), nil
}
