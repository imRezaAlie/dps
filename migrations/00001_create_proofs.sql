-- +goose Up
-- +goose StatementBegin
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TABLE proofs (
    id                    UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    document_hash         VARCHAR(128) NOT NULL,
    hash_algorithm        VARCHAR(20)  NOT NULL,
    previous_evidence_hash VARCHAR(64),
    evidence_hash         VARCHAR(64)  NOT NULL,
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT now(),
    metadata              JSONB,
    created_by            VARCHAR(255)
);

CREATE INDEX idx_proofs_document_hash  ON proofs (document_hash);
CREATE INDEX idx_proofs_created_at     ON proofs (created_at);
CREATE UNIQUE INDEX idx_proofs_evidence_hash ON proofs (evidence_hash);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS proofs;
-- +goose StatementEnd
