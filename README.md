# Digital Proof Service (DPS)

A Production-Ready Golang service that proves a file or piece of data with specific content existed at a specific point in time and has not been altered since — **without storing the file on the server**.

---

## Architecture

**Modular Monolith** — a single deployable binary organised into well-separated internal packages:

```
cmd/api/           — entry point, wires everything together
internal/
  config/          — environment-based configuration
  crypto/          — SHA-256 hashing, evidence-hash computation
  proof/           — domain model, repository (raw pgx), service
  security/        — rate limiter, constant-time API key compare
  transport/http/  — chi router, handlers, UI static serving
  ui/              — operator UI, fonts, OpenAPI
  database/        — pgxpool connection helper
  migrations/      — goose SQL (embedded)
tests/             — integration tests (testcontainers)
```

This layout makes it easy to extract any module into a microservice later without changing its public interface.

---

## How Digital Proof Works

```
Client                         DPS API                     PostgreSQL
  |                               |                             |
  |  compute SHA-256(file)        |                             |
  |  locally (file never sent)    |                             |
  |                               |                             |
  |---POST /api/v1/proofs-------->|                             |
  |   { hash, algorithm }         |                             |
  |                               |-- BEGIN TX + pg_advisory_xact_lock -->|
  |                               |<-- SELECT latest evidence_hash        |
  |                               |                             |
  |                               |  generate proofId (UUID)    |
  |                               |  record UTC timestamp       |
  |                               |  compute evidenceHash       |
  |                               |    SHA256(docHash|ts|id|prev)|
  |                               |                             |
  |                               |-- INSERT proof ------------>|
  |                               |-- COMMIT ------------------>|
  |                               |                             |
  |<-- 201 { proofId, ... } ------|                             |
```

The client computes the hash locally. The file never reaches DPS.

---

## Evidence Chain

Each proof is chained to the previous one:

```
Proof 1
  documentHash1 | timestamp1 | proofId1 | genesis(000...0)
  → EvidenceHash1

Proof 2
  documentHash2 | timestamp2 | proofId2 | EvidenceHash1
  → EvidenceHash2

Proof 3
  documentHash3 | timestamp3 | proofId3 | EvidenceHash2
  → EvidenceHash3
```

If any stored record is tampered with, re-computing the chain will produce a different hash and the `POST /api/v1/chain/verify` endpoint will report `"valid": false` and point to the first broken link.

---

## Concurrency & Race Conditions

The most critical correctness concern is two concurrent requests reading the same `previousEvidenceHash` and producing a forked chain.

**Solution chosen: `pg_advisory_xact_lock` in the create transaction.**

- `SELECT FOR UPDATE` cannot lock an empty table, so two first inserts could both treat genesis as the previous hash and fork the chain.
- A transaction-scoped advisory lock serialises every create, including the first row, and releases automatically on commit or rollback.
- Trade-off: proof creation is sequential. That is acceptable because chain integrity is non-negotiable.

---

## Database Schema

```sql
CREATE TABLE proofs (
    id                     UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    document_hash          VARCHAR(128) NOT NULL,
    hash_algorithm         VARCHAR(20)  NOT NULL,
    previous_evidence_hash VARCHAR(64),
    evidence_hash          VARCHAR(64)  NOT NULL,
    created_at             TIMESTAMPTZ  NOT NULL DEFAULT now(),
    metadata               JSONB,
    created_by             VARCHAR(255)
);

CREATE INDEX idx_proofs_document_hash  ON proofs (document_hash);
CREATE INDEX idx_proofs_created_at     ON proofs (created_at);
CREATE UNIQUE INDEX idx_proofs_evidence_hash ON proofs (evidence_hash);
```

---

## API Documentation

### POST /api/v1/proofs — Create Proof
```json
// Request
{ "hash": "a83f91c2...", "algorithm": "SHA-256", "metadata": { "type": "contract" } }

// Response 201
{
  "proofId": "uuid",
  "documentHash": "a83f91c2...",
  "algorithm": "SHA-256",
  "createdAt": "2026-08-20T07:15:00Z",
  "previousEvidenceHash": "...",
  "evidenceHash": "..."
}
```

### POST /api/v1/proofs/verify — Verify Document
```json
// Request
{ "hash": "a83f91c2..." }

// Response — known
{ "known": true, "valid": true, "proofId": "uuid", "registeredAt": "2026-08-20T07:15:00Z" }

// Response — unknown
{ "known": false, "valid": false }
```

### GET /api/v1/proofs/{id} — Get Proof
Returns the full proof record.

### GET /api/v1/proofs/{id}/evidence — Get Evidence
```json
{
  "proofId": "uuid",
  "documentHash": "...",
  "previousEvidenceHash": "...",
  "evidenceHash": "...",
  "createdAt": "..."
}
```

### POST /api/v1/chain/verify — Verify Entire Chain
```json
// Response — valid
{ "valid": true, "checkedProofs": 1200, "brokenAt": null }

// Response — broken
{ "valid": false, "checkedProofs": 437, "brokenAt": "proof-uuid" }
```

### GET /health/live
Returns `{ "status": "ok" }`.

### GET /health/ready
Returns database connectivity status.

---

## Error Responses

```json
{
  "error": {
    "code": "INVALID_HASH",
    "message": "SHA-256 hash must be exactly 64 hexadecimal characters"
  }
}
```

Error codes: `INVALID_HASH`, `UNSUPPORTED_ALGORITHM`, `PROOF_NOT_FOUND`, `INVALID_REQUEST`, `DATABASE_ERROR`, `CHAIN_INTEGRITY_ERROR`, `INTERNAL_ERROR`, `RATE_LIMITED`, `UNAUTHORIZED`.

---

## How to Run

### Prerequisites
- Docker ≥ 24
- Docker Compose ≥ 2

### Quick start

```bash
git clone <repo>
cd digital-proof-service
cp .env.example .env
docker compose up --build
```

The API will be available at `http://localhost:8080`.

- Operator UI: `http://localhost:8080/`
- Swagger UI: `http://localhost:8080/docs`
- OpenAPI YAML: `http://localhost:8080/openapi.yaml`

Hashing happens in the browser; the file is never uploaded.

---

## API key for third-party integrations

DPS uses one shared server secret (`API_KEY`). When it is set, every `/api/v1/*` call must authenticate.

### 1. Generate a secret

```bash
openssl rand -hex 32
```

Example output: `9f3c1a…` (64 hex chars).

### 2. Configure the server

**Docker Compose** — set in `docker-compose.yml` under `dps-api.environment`, or export before `up`:

```yaml
environment:
  API_KEY: "9f3c1a…"   # your generated value
```

**Local `.env`:**

```bash
API_KEY=9f3c1a…
```

Restart the API after changing it.

### 3. Call the API from a partner system

Prefer the dedicated header:

```bash
curl -s -X POST http://localhost:8080/api/v1/proofs \
  -H "Content-Type: application/json" \
  -H "X-API-Key: 9f3c1a…" \
  -d '{"hash":"<sha256-hex>","algorithm":"SHA-256"}'
```

Or Bearer style (same secret):

```bash
curl -s -X POST http://localhost:8080/api/v1/proofs \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer 9f3c1a…" \
  -d '{"hash":"<sha256-hex>","algorithm":"SHA-256"}'
```

Without a valid key you get `401` / `UNAUTHORIZED`.

### 4. Try it in Swagger

1. Open `http://localhost:8080/docs`
2. Click **Authorize**
3. Paste the same value into **ApiKeyAuth** (`X-API-Key`) or **BearerAuth**
4. Use **Try it out** on any `/api/v1` operation

Public routes (no key): `/`, `/docs`, `/openapi.yaml`, `/static/*`, `/health/live`, `/health/ready`.

If the server is started with `API_KEY`, the operator UI footer also accepts the key for browser calls.

### Local development (without Docker)

```bash
# Start only postgres
docker compose up postgres -d

# Copy env and set DATABASE_URL to localhost
cp .env.example .env
# edit .env: DATABASE_URL=postgres://dps:dps_secret@localhost:5432/dps?sslmode=disable

export $(grep -v '^#' .env | xargs)
go run ./cmd/api/main.go
```

---

## Migration

Migrations run automatically on startup. To run manually:

```bash
# Install goose
go install github.com/pressly/goose/v3/cmd/goose@latest

make migrate-up
make migrate-down
```

---

## Testing

### Unit tests (no external dependencies)

```bash
make test-unit
# or
go test ./internal/... -v -race
```

### Integration tests (requires Docker)

```bash
make test-integration
# or
go test ./tests/... -v -race -timeout 120s
```

The integration suite starts a PostgreSQL container automatically via Testcontainers, applies migrations, and runs all tests including the **100-concurrent-proof** correctness test.

---

## Example Requests (curl)

```bash
# Compute hash locally (Linux/macOS)
HASH=$(sha256sum contract.pdf | awk '{print $1}')

# Create proof
curl -s -X POST http://localhost:8080/api/v1/proofs \
  -H "Content-Type: application/json" \
  -d "{\"hash\": \"$HASH\", \"algorithm\": \"SHA-256\", \"metadata\": {\"file\": \"contract.pdf\"}}" | jq

# Verify document
curl -s -X POST http://localhost:8080/api/v1/proofs/verify \
  -H "Content-Type: application/json" \
  -d "{\"hash\": \"$HASH\"}" | jq

# Get proof by ID
curl -s http://localhost:8080/api/v1/proofs/<proofId> | jq

# Get evidence
curl -s http://localhost:8080/api/v1/proofs/<proofId>/evidence | jq

# Verify full chain
curl -s -X POST http://localhost:8080/api/v1/chain/verify \
  -H "Content-Type: application/json" -d '{}' | jq

# Health
curl -s http://localhost:8080/health/live
curl -s http://localhost:8080/health/ready
```

---

## Security Considerations

OWASP does not publish a single “Top 20”. DPS is checked against **OWASP Top 10 (2021)** and **OWASP API Security Top 10 (2023)**.

### OWASP Top 10 (2021)

| ID | Risk | DPS handling |
|---|---|---|
| A01 | Broken Access Control | Optional `API_KEY` (`X-API-Key` / Bearer) on `/api/*`. UUID path params validated before the query. Methods restricted. Directory listing disabled. |
| A02 | Cryptographic Failures | SHA-256 only; files never stored; secrets from env; HSTS via `ENABLE_HSTS`; no cookies, so no cookie theft surface. |
| A03 | Injection | Parameterised pgx queries; JSON object-only metadata; UUID/hash allow-lists; `DisallowUnknownFields`. |
| A04 | Insecure Design | Evidence chain + advisory lock; per-IP token bucket; chain verify costs extra tokens; body cap 1 MiB; pool caps. |
| A05 | Security Misconfiguration | CSP, frame deny, nosniff, CORP/COOP, Permissions-Policy; JSON `Cache-Control: no-store`; sanitised 5xx; Postgres bound to localhost in Compose. |
| A06 | Vulnerable Components | Minimal module set; no ORM; no CDN scripts in the UI. |
| A07 | Identification and Auth Failures | Constant-time API key compare when enabled; health endpoints stay public; do not log the key. |
| A08 | Software and Data Integrity | Recomputed evidence hashes; unique `evidence_hash`; UI scripts only from `'self'`. |
| A09 | Security Logging Failures | Structured slog with `request_id`; hash prefix only; no request bodies in logs. |
| A10 | SSRF | No outbound fetches from user input. |

### OWASP API Security Top 10 (2023)

| ID | Risk | DPS handling |
|---|---|---|
| API1 | BOLA | Proof IDs are v4 UUIDs; invalid IDs never hit Postgres as malformed text. |
| API2 | Broken Authentication | Optional API key; CORS allow-list (never `*`); no session cookies. |
| API3 | BOPLA | Response structs are explicit; metadata size-capped. |
| API4 | Unrestricted Resource Consumption | Rate limit, timeouts, `MaxHeaderBytes`, `MaxBytesReader`, DB MaxConns. |
| API5 | BFLA | Same API surface for all callers; chain verify is rate-weighted. |
| API6 | Unrestricted Access to Sensitive Business Flows | Create/verify throttled per IP; `TRUST_PROXY` required before honouring `X-Forwarded-For`. |
| API7 | SSRF | No user-controlled URLs. |
| API8 | Security Misconfiguration | Strict `Content-Type: application/json` on write endpoints; security headers. |
| API9 | Improper Inventory Management | OpenAPI at `/openapi.yaml`; Swagger UI at `/docs`; unused methods return 405. |
| API10 | Unsafe Consumption of APIs | DPS does not call other APIs with client-supplied URLs. |

Set `API_KEY` before exposing the service beyond a trusted network. Set `ENABLE_HSTS=true` only behind HTTPS. Set `TRUST_PROXY=true` only when a reverse proxy overwrites forwarding headers.

---

## Known Limitations

- Chain verification (`POST /api/v1/chain/verify`) loads all proof rows into memory. For very large datasets a streaming cursor should be used.
- When `API_KEY` is unset, the JSON API is reachable by anyone who can hit the port. Rate limiting is the remaining brake.
- Evidence chain is a single linear chain. A Merkle tree would allow parallel insertion and efficient partial verification.
- In-memory rate limiting is per process; multiple replicas do not share buckets.

---

## Future Improvements

The codebase is structured to make these additions straightforward without breaking existing interfaces:

| Feature | Notes |
|---|---|
| **RFC 3161 Timestamp Authority** | Plug in as a `timestamp.Service` interface |
| **Merkle Tree** | Replace linear chain in `crypto/evidence.go` |
| **Signed Proof Receipt** | Add `signature` field; implement `Signer` interface |
| **Batch Proof** | `POST /api/v1/proofs/batch` — create multiple in one TX |
| **OAuth2 / mTLS** | Replace or wrap the API-key middleware |
| **Distributed rate limiting** | Swap `internal/security.Limiter` for Redis |
| **Prometheus** | Instrument handlers and DB pool |
| **OpenTelemetry** | Add trace context to `slog` and pgx |
| **External Root Anchoring** | Anchor chain head to a public blockchain |
| **HSM** | Swap `crypto/evidence.go` signer with HSM-backed one |
| **Digital Signature** | Sign receipt with Ed25519 or RSA key |
| **SHA-512** | Add to `SupportedAlgorithms` map in `crypto/hasher.go` |
