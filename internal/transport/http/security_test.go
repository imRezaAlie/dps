package http

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestUISecurityHeaders(t *testing.T) {
	h := NewHandler(nil, nil, testLogger())
	r := NewRouter(h, testLogger(), TestRouterConfig())
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("content-type %s", ct)
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatal("missing frame deny")
	}
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'self'") {
		t.Fatalf("csp %s", csp)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing nosniff")
	}
}

func TestDocsPage(t *testing.T) {
	h := NewHandler(nil, nil, testLogger())
	r := NewRouter(h, testLogger(), TestRouterConfig())
	req := httptest.NewRequest(http.MethodGet, "/docs", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "swagger-ui") {
		t.Fatalf("docs page missing swagger root")
	}
}

func TestFontServedAsWoff2(t *testing.T) {
	h := NewHandler(nil, nil, testLogger())
	r := NewRouter(h, testLogger(), TestRouterConfig())
	req := httptest.NewRequest(http.MethodGet, "/static/fonts/syne-latin.woff2", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "font/woff2" {
		t.Fatalf("content-type %s", ct)
	}
	if rec.Body.Len() < 1000 {
		t.Fatalf("font too small: %d", rec.Body.Len())
	}
}

func TestCSSServedAsStylesheet(t *testing.T) {
	h := NewHandler(nil, nil, testLogger())
	r := NewRouter(h, testLogger(), TestRouterConfig())
	req := httptest.NewRequest(http.MethodGet, "/static/app.css", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/css") {
		t.Fatalf("content-type %s", ct)
	}
}

func TestStaticDoesNotListDirectories(t *testing.T) {
	h := NewHandler(nil, nil, testLogger())
	r := NewRouter(h, testLogger(), TestRouterConfig())
	req := httptest.NewRequest(http.MethodGet, "/static/fonts/", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for directory, got %d", rec.Code)
	}
}

func TestRateLimit(t *testing.T) {
	h := NewHandler(nil, nil, testLogger())
	r := NewRouter(h, testLogger(), RouterConfig{RateLimitRPS: 0.01, RateLimitBurst: 1})
	body := strings.NewReader(`{}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/proofs", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code == http.StatusTooManyRequests {
		t.Fatal("first request should not be limited")
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/proofs", strings.NewReader(`{}`))
	req2.Header.Set("Content-Type", "application/json")
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d %s", rec2.Code, rec2.Body.String())
	}
}

func TestAPIKeyRequired(t *testing.T) {
	h := NewHandler(nil, nil, testLogger())
	cfg := TestRouterConfig()
	cfg.APIKey = "unit-test-api-key"
	r := NewRouter(h, testLogger(), cfg)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/proofs", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/proofs", strings.NewReader(`{}`))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-API-Key", "unit-test-api-key")
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, req2)
	if rec2.Code == http.StatusUnauthorized {
		t.Fatal("valid API key should pass the auth gate")
	}
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 after auth, got %d %s", rec2.Code, rec2.Body.String())
	}
}

func TestRejectNonJSONContentType(t *testing.T) {
	h := NewHandler(nil, nil, testLogger())
	r := NewRouter(h, testLogger(), TestRouterConfig())
	req := httptest.NewRequest(http.MethodPost, "/api/v1/proofs/verify", strings.NewReader(`hash=abc`))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "INVALID_REQUEST") {
		t.Fatalf("body %s", rec.Body.String())
	}
}

func TestHealthExemptFromAPIKey(t *testing.T) {
	h := NewHandler(nil, nil, testLogger())
	cfg := TestRouterConfig()
	cfg.APIKey = "unit-test-api-key"
	r := NewRouter(h, testLogger(), cfg)
	req := httptest.NewRequest(http.MethodGet, "/health/live", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health should remain public, got %d", rec.Code)
	}
}
