package http

import (
	"encoding/json"
	"time"
)

// --- Requests ---------------------------------------------------------------

// CreateProofRequest is the body for POST /api/v1/proofs.
type CreateProofRequest struct {
	Hash      string          `json:"hash"`
	Algorithm string          `json:"algorithm"`
	Metadata  json.RawMessage `json:"metadata,omitempty"`
	CreatedBy string          `json:"createdBy,omitempty"`
}

// VerifyDocumentRequest is the body for POST /api/v1/proofs/verify.
type VerifyDocumentRequest struct {
	Hash      string `json:"hash"`
	Algorithm string `json:"algorithm,omitempty"`
}

// VerifyChainRequest is the body for POST /api/v1/chain/verify (no fields needed).
type VerifyChainRequest struct{}

// --- Responses --------------------------------------------------------------

// CreateProofResponse is returned after a successful proof creation.
type CreateProofResponse struct {
	ProofID              string          `json:"proofId"`
	DocumentHash         string          `json:"documentHash"`
	Algorithm            string          `json:"algorithm"`
	CreatedAt            time.Time       `json:"createdAt"`
	PreviousEvidenceHash string          `json:"previousEvidenceHash"`
	EvidenceHash         string          `json:"evidenceHash"`
	Metadata             json.RawMessage `json:"metadata,omitempty"`
}

// VerifyDocumentResponse is the result of a document hash lookup.
type VerifyDocumentResponse struct {
	Known        bool      `json:"known"`
	Valid        bool      `json:"valid"`
	ProofID      string    `json:"proofId,omitempty"`
	RegisteredAt time.Time `json:"registeredAt,omitempty"`
}

// GetProofResponse is the full proof record.
type GetProofResponse struct {
	ProofID              string          `json:"proofId"`
	DocumentHash         string          `json:"documentHash"`
	Algorithm            string          `json:"algorithm"`
	CreatedAt            time.Time       `json:"createdAt"`
	PreviousEvidenceHash string          `json:"previousEvidenceHash"`
	EvidenceHash         string          `json:"evidenceHash"`
	Metadata             json.RawMessage `json:"metadata,omitempty"`
	CreatedBy            string          `json:"createdBy,omitempty"`
}

// GetEvidenceResponse is the evidence-chain view of a proof.
type GetEvidenceResponse struct {
	ProofID              string    `json:"proofId"`
	DocumentHash         string    `json:"documentHash"`
	PreviousEvidenceHash string    `json:"previousEvidenceHash"`
	EvidenceHash         string    `json:"evidenceHash"`
	CreatedAt            time.Time `json:"createdAt"`
}

// VerifyChainResponse is the result of a full chain verification.
type VerifyChainResponse struct {
	Valid         bool    `json:"valid"`
	CheckedProofs int     `json:"checkedProofs"`
	BrokenAt      *string `json:"brokenAt"`
}

// ErrorDetail is the inner object of an error response.
type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ErrorResponse wraps an error detail for consistent API error formatting.
type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}

// LiveResponse is returned by GET /health/live.
type LiveResponse struct {
	Status string `json:"status"`
}

// ReadyResponse is returned by GET /health/ready.
type ReadyResponse struct {
	Status   string `json:"status"`
	Database string `json:"database"`
}
