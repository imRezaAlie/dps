package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rezaali/digital-proof-service/internal/crypto"
	"github.com/rezaali/digital-proof-service/internal/proof"
)

// Handler holds all HTTP handler dependencies.
type Handler struct {
	proofSvc *proof.Service
	pool     *pgxpool.Pool
	logger   *slog.Logger
}

// NewHandler creates a Handler.
func NewHandler(proofSvc *proof.Service, pool *pgxpool.Pool, logger *slog.Logger) *Handler {
	return &Handler{proofSvc: proofSvc, pool: pool, logger: logger}
}

func (h *Handler) LiveHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, LiveResponse{Status: "ok"})
}

func (h *Handler) ReadyHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	dbStatus := "ok"
	statusCode := http.StatusOK
	if err := h.pool.Ping(ctx); err != nil {
		dbStatus = "unavailable"
		statusCode = http.StatusServiceUnavailable
	}

	status := "ok"
	if statusCode != http.StatusOK {
		status = "degraded"
	}
	writeJSON(w, statusCode, ReadyResponse{Status: status, Database: dbStatus})
}

func (h *Handler) CreateProof(w http.ResponseWriter, r *http.Request) {
	var req CreateProofRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		return
	}

	if req.Hash == "" {
		writeError(w, http.StatusBadRequest, "INVALID_HASH", "hash is required")
		return
	}

	alg, ok := parseAlgorithm(req.Algorithm)
	if !ok {
		writeError(w, http.StatusBadRequest, "UNSUPPORTED_ALGORITHM",
			"only SHA-256 is supported at this time")
		return
	}

	p, err := h.proofSvc.Create(r.Context(), proof.CreateRequest{
		Hash:      req.Hash,
		Algorithm: alg,
		Metadata:  req.Metadata,
		CreatedBy: req.CreatedBy,
	})
	if err != nil {
		h.handleProofError(w, err)
		return
	}

	w.Header().Set("X-Proof-Id", p.ID)
	writeJSON(w, http.StatusCreated, CreateProofResponse{
		ProofID:              p.ID,
		DocumentHash:         p.DocumentHash,
		Algorithm:            p.HashAlgorithm,
		CreatedAt:            p.CreatedAt,
		PreviousEvidenceHash: p.PreviousEvidenceHash,
		EvidenceHash:         p.EvidenceHash,
		Metadata:             p.Metadata,
	})
}

func (h *Handler) GetProof(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	p, err := h.proofSvc.GetByID(r.Context(), id)
	if err != nil {
		h.handleProofError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, GetProofResponse{
		ProofID:              p.ID,
		DocumentHash:         p.DocumentHash,
		Algorithm:            p.HashAlgorithm,
		CreatedAt:            p.CreatedAt,
		PreviousEvidenceHash: p.PreviousEvidenceHash,
		EvidenceHash:         p.EvidenceHash,
		Metadata:             p.Metadata,
		CreatedBy:            p.CreatedBy,
	})
}

func (h *Handler) GetEvidence(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	p, err := h.proofSvc.GetByID(r.Context(), id)
	if err != nil {
		h.handleProofError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, GetEvidenceResponse{
		ProofID:              p.ID,
		DocumentHash:         p.DocumentHash,
		PreviousEvidenceHash: p.PreviousEvidenceHash,
		EvidenceHash:         p.EvidenceHash,
		CreatedAt:            p.CreatedAt,
	})
}

func (h *Handler) VerifyDocument(w http.ResponseWriter, r *http.Request) {
	var req VerifyDocumentRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		return
	}

	if req.Hash == "" {
		writeError(w, http.StatusBadRequest, "INVALID_HASH", "hash is required")
		return
	}

	alg, ok := parseAlgorithm(req.Algorithm)
	if !ok {
		writeError(w, http.StatusBadRequest, "UNSUPPORTED_ALGORITHM",
			"only SHA-256 is supported at this time")
		return
	}

	result, err := h.proofSvc.VerifyDocument(r.Context(), req.Hash, alg)
	if err != nil {
		h.handleProofError(w, err)
		return
	}

	resp := VerifyDocumentResponse{
		Known: result.Known,
		Valid: result.Valid,
	}
	if result.Known {
		resp.ProofID = result.ProofID
		resp.RegisteredAt = result.RegisteredAt
	}

	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) VerifyChain(w http.ResponseWriter, r *http.Request) {
	result, err := h.proofSvc.VerifyChain(r.Context())
	if err != nil {
		h.handleProofError(w, err)
		return
	}

	resp := VerifyChainResponse{
		Valid:         result.Valid,
		CheckedProofs: result.CheckedProofs,
		BrokenAt:      nil,
	}
	if result.BrokenAt != "" {
		s := result.BrokenAt
		resp.BrokenAt = &s
	}

	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) handleProofError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, proof.ErrNotFound):
		writeError(w, http.StatusNotFound, "PROOF_NOT_FOUND", "proof not found")
	case errors.Is(err, proof.ErrInvalidRequest):
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", sanitizeErrMessage(err, proof.ErrInvalidRequest))
	case errors.Is(err, proof.ErrInvalidHash):
		writeError(w, http.StatusBadRequest, "INVALID_HASH", sanitizeErrMessage(err, proof.ErrInvalidHash))
	case errors.Is(err, proof.ErrUnsupportedAlg):
		writeError(w, http.StatusBadRequest, "UNSUPPORTED_ALGORITHM", "only SHA-256 is supported at this time")
	case errors.Is(err, proof.ErrChainIntegrity):
		writeError(w, http.StatusConflict, "CHAIN_INTEGRITY_ERROR", "evidence chain integrity check failed")
	case errors.Is(err, proof.ErrDatabaseError):
		h.logger.Error("database error", slog.String("error", err.Error()))
		writeError(w, http.StatusInternalServerError, "DATABASE_ERROR", "a database error occurred")
	default:
		h.logger.Error("internal error", slog.String("error", err.Error()))
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "an unexpected error occurred")
	}
}

func parseAlgorithm(algStr string) (crypto.Algorithm, bool) {
	if algStr == "" {
		algStr = "SHA-256"
	}
	if !crypto.IsAlgorithmSupported(algStr) {
		return "", false
	}
	alg, err := crypto.NormaliseAlgorithm(algStr)
	return alg, err == nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, ErrorResponse{Error: ErrorDetail{Code: code, Message: message}})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	if err := requireJSONContentType(r); err != nil {
		return err
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return mapDecodeError(err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

func requireJSONContentType(r *http.Request) error {
	ct := r.Header.Get("Content-Type")
	if ct == "" {
		return errors.New("Content-Type must be application/json")
	}
	media, _, err := mime.ParseMediaType(ct)
	if err != nil || media != "application/json" {
		return errors.New("Content-Type must be application/json")
	}
	return nil
}

func mapDecodeError(err error) error {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return errors.New("request body too large")
	}
	if errors.Is(err, io.EOF) {
		return errors.New("request body is required")
	}
	msg := err.Error()
	if strings.Contains(msg, "unknown field") {
		return errors.New("request contains unknown fields")
	}
	return errors.New("malformed JSON body")
}

func sanitizeErrMessage(err, sentinel error) string {
	msg := strings.TrimPrefix(err.Error(), sentinel.Error()+": ")
	if msg == err.Error() || msg == "" {
		return sentinel.Error()
	}
	return msg
}
