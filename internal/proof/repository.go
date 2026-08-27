package proof

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rezaali/digital-proof-service/internal/crypto"
)

// Repository handles all database interactions for the proof domain.
// Raw pgx queries are used intentionally — no ORM is involved.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository creates a Repository backed by the given pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// CreateProofTx inserts a new proof inside an already-open transaction.
// The caller is responsible for beginning and committing/rolling back the tx.
func (r *Repository) CreateProofTx(ctx context.Context, tx pgx.Tx, p *Proof) error {
	var meta []byte
	if p.Metadata != nil {
		meta = p.Metadata
	}

	_, err := tx.Exec(ctx, `
		INSERT INTO proofs
			(id, document_hash, hash_algorithm, previous_evidence_hash, evidence_hash, created_at, metadata, created_by)
		VALUES
			($1, $2, $3, $4, $5, $6, $7, $8)`,
		p.ID,
		p.DocumentHash,
		p.HashAlgorithm,
		nullableString(p.PreviousEvidenceHash),
		p.EvidenceHash,
		p.CreatedAt,
		meta,
		nullableString(p.CreatedBy),
	)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrDatabaseError, err.Error())
	}
	return nil
}

// evidenceChainLockKey is a well-known advisory lock identity for the chain head.
// pg_advisory_xact_lock is used instead of SELECT FOR UPDATE because an empty
// table has no row to lock — two concurrent first inserts would both see genesis.
const evidenceChainLockKey int64 = 0x44505301 // "DPS" + 1

// LockChainTx takes a transaction-scoped advisory lock so only one proof can
// be created at a time. The lock is released automatically on commit/rollback.
func (r *Repository) LockChainTx(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, evidenceChainLockKey)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrDatabaseError, err.Error())
	}
	return nil
}

// GetLatestEvidenceHashTx reads the evidence_hash of the most recently created
// proof. Callers must hold LockChainTx in the same transaction first.
func (r *Repository) GetLatestEvidenceHashTx(ctx context.Context, tx pgx.Tx) (string, error) {
	var hash string
	err := tx.QueryRow(ctx, `
		SELECT evidence_hash
		FROM proofs
		ORDER BY created_at DESC, id DESC
		LIMIT 1`,
	).Scan(&hash)

	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil // first proof in the chain
	}
	if err != nil {
		return "", fmt.Errorf("%w: %s", ErrDatabaseError, err.Error())
	}
	return hash, nil
}

// GetByID retrieves a single proof by its UUID.
func (r *Repository) GetByID(ctx context.Context, id string) (*Proof, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id, document_hash, hash_algorithm,
		       COALESCE(previous_evidence_hash, ''), evidence_hash,
		       created_at, metadata, COALESCE(created_by, '')
		FROM proofs
		WHERE id = $1`, id)

	return scanProof(row)
}

// GetByDocumentHash returns the most recent proof for a given document hash.
func (r *Repository) GetByDocumentHash(ctx context.Context, docHash string) (*Proof, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id, document_hash, hash_algorithm,
		       COALESCE(previous_evidence_hash, ''), evidence_hash,
		       created_at, metadata, COALESCE(created_by, '')
		FROM proofs
		WHERE document_hash = $1
		ORDER BY created_at DESC
		LIMIT 1`, docHash)

	return scanProof(row)
}

// GetAllOrdered returns every proof in ascending creation order for chain
// verification. Large datasets are streamed row-by-row.
func (r *Repository) GetAllOrdered(ctx context.Context) ([]*Proof, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, document_hash, hash_algorithm,
		       COALESCE(previous_evidence_hash, ''), evidence_hash,
		       created_at, metadata, COALESCE(created_by, '')
		FROM proofs
		ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrDatabaseError, err.Error())
	}
	defer rows.Close()

	var proofs []*Proof
	for rows.Next() {
		p, err := scanProof(rows)
		if err != nil {
			return nil, err
		}
		proofs = append(proofs, p)
	}
	return proofs, rows.Err()
}

// BeginTx starts a read-committed transaction. Chain serialisation is provided
// by LockChainTx (advisory lock), which avoids SERIALIZABLE retries and still
// works when the proofs table is empty.
func (r *Repository) BeginTx(ctx context.Context) (pgx.Tx, error) {
	return r.pool.Begin(ctx)
}

// --- helpers ----------------------------------------------------------------

type scanner interface {
	Scan(dest ...any) error
}

func scanProof(s scanner) (*Proof, error) {
	var p Proof
	var rawMeta []byte
	err := s.Scan(
		&p.ID, &p.DocumentHash, &p.HashAlgorithm,
		&p.PreviousEvidenceHash, &p.EvidenceHash,
		&p.CreatedAt, &rawMeta, &p.CreatedBy,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrDatabaseError, err.Error())
	}
	if rawMeta != nil {
		p.Metadata = json.RawMessage(rawMeta)
	}
	p.CreatedAt = crypto.CanonicalTime(p.CreatedAt)
	return &p, nil
}

func nullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}
