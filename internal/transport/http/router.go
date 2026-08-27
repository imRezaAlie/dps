package http

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
)

// NewRouter wires all routes and middlewares.
func NewRouter(h *Handler, logger *slog.Logger, cfg RouterConfig) http.Handler {
	r := chi.NewRouter()

	r.Use(secureHeaders(cfg.EnableHSTS))
	r.Use(cors(cfg.CORSOrigins))
	r.Use(middleware.RequestSize(maxBodyBytes))
	r.Use(middleware.Recoverer)
	r.Use(rateLimit(newLimiter(cfg), cfg.TrustProxy))
	r.Use(requireAPIKey(cfg.APIKey))
	r.Use(requestLogger(logger))

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		if isAPIPath(r.URL.Path) {
			writeError(w, http.StatusNotFound, "INVALID_REQUEST", "route not found")
			return
		}
		writeError(w, http.StatusNotFound, "INVALID_REQUEST", "not found")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusMethodNotAllowed, "INVALID_REQUEST", "method not allowed")
	})

	r.Get("/health/live", h.LiveHandler)
	r.Get("/health/ready", h.ReadyHandler)

	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/proofs", h.CreateProof)
		r.Post("/proofs/verify", h.VerifyDocument)
		r.Get("/proofs/{id}", h.GetProof)
		r.Get("/proofs/{id}/evidence", h.GetEvidence)
		r.Post("/chain/verify", h.VerifyChain)
	})

	r.Get("/", staticHandler().ServeHTTP)
	r.Get("/docs", staticHandler().ServeHTTP)
	r.Get("/docs/", staticHandler().ServeHTTP)
	r.Get("/openapi.yaml", staticHandler().ServeHTTP)
	r.Handle("/static/*", staticHandler())

	return r
}

type contextKey string

const requestIDKey contextKey = "request_id"

func requestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reqID := r.Header.Get("X-Request-ID")
			if reqID == "" {
				reqID = uuid.New().String()
			}
			if len(reqID) > 128 || strings.ContainsAny(reqID, "\r\n") {
				reqID = uuid.New().String()
			}
			ctx := context.WithValue(r.Context(), requestIDKey, reqID)
			w.Header().Set("X-Request-ID", reqID)

			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			start := time.Now()

			next.ServeHTTP(ww, r.WithContext(ctx))

			logger.Info("request",
				slog.String("request_id", reqID),
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", ww.Status()),
				slog.Duration("duration", time.Since(start)),
			)
		})
	}
}
