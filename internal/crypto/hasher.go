// Package crypto provides hashing utilities for the Digital Proof Service.
// It intentionally avoids storing file content — all operations work on hashes
// or io.Reader streams so that raw document bytes never persist in memory longer
// than necessary.
package crypto

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// SupportedAlgorithms lists the hash algorithms DPS accepts. The architecture
// allows adding SHA-512 or others simply by extending this map.
var SupportedAlgorithms = map[string]struct{}{
	"SHA-256": {},
}

var hexRegexp = regexp.MustCompile(`^[0-9a-f]+$`)

// Algorithm represents a supported hashing algorithm.
type Algorithm string

const AlgorithmSHA256 Algorithm = "SHA-256"

// ValidateHash checks that h is a well-formed hex digest for the given algorithm.
// It normalises to lowercase before returning.
func ValidateHash(h string, alg Algorithm) (string, error) {
	if h == "" {
		return "", fmt.Errorf("hash must not be empty")
	}

	normalised := strings.ToLower(h)

	if !hexRegexp.MatchString(normalised) {
		return "", fmt.Errorf("hash must be a valid hexadecimal string")
	}

	switch alg {
	case AlgorithmSHA256:
		if len(normalised) != 64 {
			return "", fmt.Errorf("SHA-256 hash must be exactly 64 hexadecimal characters")
		}
	default:
		return "", fmt.Errorf("unsupported algorithm: %s", alg)
	}

	return normalised, nil
}

// IsAlgorithmSupported returns true if the algorithm string is known to DPS.
func IsAlgorithmSupported(alg string) bool {
	_, ok := SupportedAlgorithms[strings.ToUpper(alg)]
	return ok
}

// NormaliseAlgorithm returns the canonical uppercase form of the algorithm name.
func NormaliseAlgorithm(alg string) (Algorithm, error) {
	upper := strings.ToUpper(alg)
	if _, ok := SupportedAlgorithms[upper]; !ok {
		return "", fmt.Errorf("unsupported algorithm: %s", alg)
	}
	return Algorithm(upper), nil
}

// HashReader computes the SHA-256 digest of the data from r without loading
// the entire content into memory. This is the streaming utility described in
// the specification; it is NOT called by the normal API flow (which receives
// a pre-computed hash from the client).
func HashReader(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", fmt.Errorf("reading data: %w", err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
