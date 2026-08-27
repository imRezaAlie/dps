package proof

import "errors"

// Sentinel errors used throughout the proof domain.
var (
	ErrNotFound       = errors.New("proof not found")
	ErrInvalidHash    = errors.New("invalid hash")
	ErrUnsupportedAlg = errors.New("unsupported algorithm")
	ErrChainIntegrity = errors.New("chain integrity violation")
	ErrDatabaseError  = errors.New("database error")
	ErrInvalidRequest = errors.New("invalid request")
)
