package proof

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/rezaali/digital-proof-service/internal/crypto"
)

// CreateRequest carries the validated inputs for creating a new proof.
type CreateRequest struct {
	Hash      string
	Algorithm crypto.Algorithm
	Metadata  json.RawMessage
	CreatedBy string
}

// VerifyResult is the response for a document-hash lookup.
type VerifyResult struct {
	Known        bool
	Valid        bool
	ProofID      string
	RegisteredAt time.Time
}

// ChainVerifyResult is the result of verifying the entire evidence chain.
type ChainVerifyResult struct {
	Valid         bool
	CheckedProofs int
	BrokenAt      string // proof UUID where the chain breaks, empty when valid
}

// Service orchestrates proof creation and verification logic.
type Service struct {
	repo   *Repository
	logger *slog.Logger
}

// NewService creates a Service with the given repository and logger.
func NewService(repo *Repository, logger *slog.Logger) *Service {
	return &Service{repo: repo, logger: logger}
}

// Create registers a new proof. An advisory lock serialises chain-head reads
// so concurrent requests cannot share the same previousEvidenceHash.
func (s *Service) Create(ctx context.Context, req CreateRequest) (*Proof, error) {
	normHash, err := crypto.ValidateHash(req.Hash, req.Algorithm)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalidHash, err.Error())
	}

	meta, err := validateMetadata(req.Metadata)
	if err != nil {
		return nil, err
	}
	createdBy, err := validateCreatedBy(req.CreatedBy)
	if err != nil {
		return nil, err
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: begin tx: %s", ErrDatabaseError, err.Error())
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	if err := s.repo.LockChainTx(ctx, tx); err != nil {
		return nil, err
	}

	prevHash, err := s.repo.GetLatestEvidenceHashTx(ctx, tx)
	if err != nil {
		return nil, err
	}

	if prevHash == "" {
		prevHash = crypto.GenesisEvidenceHash()
	}

	proofID := uuid.New().String()
	now := crypto.CanonicalTime(time.Now())

	evidenceHash, err := crypto.ComputeEvidenceHash(crypto.EvidenceInput{
		DocumentHash:         normHash,
		Timestamp:            now,
		ProofID:              proofID,
		PreviousEvidenceHash: prevHash,
	})
	if err != nil {
		return nil, fmt.Errorf("computing evidence hash: %w", err)
	}

	p := &Proof{
		ID:                   proofID,
		DocumentHash:         normHash,
		HashAlgorithm:        string(req.Algorithm),
		PreviousEvidenceHash: prevHash,
		EvidenceHash:         evidenceHash,
		CreatedAt:            now,
		Metadata:             meta,
		CreatedBy:            createdBy,
	}

	if err = s.repo.CreateProofTx(ctx, tx, p); err != nil {
		return nil, err
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("%w: commit: %s", ErrDatabaseError, err.Error())
	}
	committed = true

	s.logger.Info("proof created",
		slog.String("proof_id", proofID),
		slog.String("document_hash_prefix", normHash[:8]),
		slog.String("algorithm", string(req.Algorithm)),
	)

	return p, nil
}

// GetByID fetches a single proof.
func (s *Service) GetByID(ctx context.Context, id string) (*Proof, error) {
	parsed, err := parseProofID(id)
	if err != nil {
		return nil, err
	}
	return s.repo.GetByID(ctx, parsed)
}

// VerifyDocument checks whether a document hash is registered and returns
// whether the chain entry is present.
func (s *Service) VerifyDocument(ctx context.Context, docHash string, alg crypto.Algorithm) (VerifyResult, error) {
	normHash, err := crypto.ValidateHash(docHash, alg)
	if err != nil {
		return VerifyResult{}, fmt.Errorf("%w: %s", ErrInvalidHash, err.Error())
	}

	p, err := s.repo.GetByDocumentHash(ctx, normHash)
	if errors.Is(err, ErrNotFound) {
		return VerifyResult{Known: false, Valid: false}, nil
	}
	if err != nil {
		return VerifyResult{}, err
	}

	return VerifyResult{
		Known:        true,
		Valid:        true,
		ProofID:      p.ID,
		RegisteredAt: p.CreatedAt,
	}, nil
}

// VerifyChain replays the entire evidence chain and returns the first broken link.
func (s *Service) VerifyChain(ctx context.Context) (ChainVerifyResult, error) {
	proofs, err := s.repo.GetAllOrdered(ctx)
	if err != nil {
		return ChainVerifyResult{}, err
	}

	if len(proofs) == 0 {
		return ChainVerifyResult{Valid: true, CheckedProofs: 0}, nil
	}

	prevEvidenceHash := crypto.GenesisEvidenceHash()

	for i, p := range proofs {
		// Verify back-link
		if p.PreviousEvidenceHash != prevEvidenceHash {
			return ChainVerifyResult{
				Valid:         false,
				CheckedProofs: i + 1,
				BrokenAt:      p.ID,
			}, nil
		}

		// Recompute evidence hash
		computed, err := crypto.ComputeEvidenceHash(crypto.EvidenceInput{
			DocumentHash:         p.DocumentHash,
			Timestamp:            p.CreatedAt,
			ProofID:              p.ID,
			PreviousEvidenceHash: prevEvidenceHash,
		})
		if err != nil {
			return ChainVerifyResult{}, fmt.Errorf("computing evidence hash for %s: %w", p.ID, err)
		}

		if computed != p.EvidenceHash {
			return ChainVerifyResult{
				Valid:         false,
				CheckedProofs: i + 1,
				BrokenAt:      p.ID,
			}, nil
		}

		prevEvidenceHash = p.EvidenceHash
	}

	return ChainVerifyResult{Valid: true, CheckedProofs: len(proofs)}, nil
}
