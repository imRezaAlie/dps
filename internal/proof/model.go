package proof

import (
	"encoding/json"
	"time"
)

// Proof is the core domain entity persisted to PostgreSQL.
type Proof struct {
	ID                   string
	DocumentHash         string
	HashAlgorithm        string
	PreviousEvidenceHash string
	EvidenceHash         string
	CreatedAt            time.Time
	Metadata             json.RawMessage
	CreatedBy            string
}
