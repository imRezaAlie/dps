package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3"
	"github.com/rezaali/digital-proof-service/internal/database"
	internalmigrations "github.com/rezaali/digital-proof-service/internal/migrations"
	"github.com/rezaali/digital-proof-service/internal/proof"
	transporthttp "github.com/rezaali/digital-proof-service/internal/transport/http"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"database/sql"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// testServer bundles the test HTTP server and its pool.
type testServer struct {
	server *httptest.Server
	pool   *pgxpool.Pool
}

func (ts *testServer) Close() {
	ts.server.Close()
	ts.pool.Close()
}

// setupTestServer starts a PostgreSQL container, applies migrations, and
// returns a ready-to-use test HTTP server.
func setupTestServer(t *testing.T) *testServer {
	t.Helper()
	ctx := context.Background()

	pgContainer, err := postgres.Run(ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("dps_test"),
		postgres.WithUsername("dps"),
		postgres.WithPassword("dps_secret"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second),
		),
	)
	if err != nil {
		t.Fatalf("starting postgres container: %v", err)
	}
	t.Cleanup(func() { _ = pgContainer.Terminate(ctx) })

	dsn, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("getting connection string: %v", err)
	}

	pool, err := database.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connecting to database: %v", err)
	}

	// Apply migrations
	if err := applyMigrations(dsn); err != nil {
		t.Fatalf("applying migrations: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
	repo := proof.NewRepository(pool)
	proofSvc := proof.NewService(repo, logger)
	handler := transporthttp.NewHandler(proofSvc, pool, logger)
	router := transporthttp.NewRouter(handler, logger, transporthttp.TestRouterConfig())

	srv := httptest.NewServer(router)
	return &testServer{server: srv, pool: pool}
}

func applyMigrations(dsn string) error {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer db.Close()

	goose.SetLogger(goose.NopLogger())
	goose.SetBaseFS(internalmigrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	return goose.Up(db, ".")
}

// sha256Hash returns a valid 64-char SHA-256 hex string for a given seed.
func sha256Hash(seed string) string {
	padded := fmt.Sprintf("%064x", hashSeed(seed))
	return padded
}

func hashSeed(s string) uint64 {
	var h uint64 = 14695981039346656037
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return h
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

func TestCreateAndGetProof(t *testing.T) {
	ts := setupTestServer(t)
	defer ts.Close()

	docHash := sha256Hash("test-document-1")

	body, _ := json.Marshal(map[string]any{
		"hash":      docHash,
		"algorithm": "SHA-256",
		"metadata":  map[string]string{"type": "contract"},
	})

	resp, err := http.Post(ts.server.URL+"/api/v1/proofs", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", resp.StatusCode)
	}

	var created map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}

	proofID, ok := created["proofId"].(string)
	if !ok || proofID == "" {
		t.Fatal("proofId missing in response")
	}

	// Get proof by ID
	getResp, err := http.Get(ts.server.URL + "/api/v1/proofs/" + proofID)
	if err != nil {
		t.Fatal(err)
	}
	defer getResp.Body.Close()

	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", getResp.StatusCode)
	}
}

func TestVerifyDocument_Known(t *testing.T) {
	ts := setupTestServer(t)
	defer ts.Close()

	docHash := sha256Hash("verify-document-test")

	// Create first
	createBody, _ := json.Marshal(map[string]any{"hash": docHash, "algorithm": "SHA-256"})
	http.Post(ts.server.URL+"/api/v1/proofs", "application/json", bytes.NewReader(createBody)) //nolint

	// Verify
	verifyBody, _ := json.Marshal(map[string]string{"hash": docHash})
	resp, err := http.Post(ts.server.URL+"/api/v1/proofs/verify", "application/json", bytes.NewReader(verifyBody))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var result map[string]any
	json.NewDecoder(resp.Body).Decode(&result) //nolint

	if result["known"] != true {
		t.Error("expected known=true")
	}
	if result["valid"] != true {
		t.Error("expected valid=true")
	}
}

func TestVerifyDocument_Unknown(t *testing.T) {
	ts := setupTestServer(t)
	defer ts.Close()

	unknownHash := sha256Hash("unknown-document-xyz")
	body, _ := json.Marshal(map[string]string{"hash": unknownHash})
	resp, err := http.Post(ts.server.URL+"/api/v1/proofs/verify", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var result map[string]any
	json.NewDecoder(resp.Body).Decode(&result) //nolint

	if result["known"] != false {
		t.Error("expected known=false")
	}
}

func TestGetProof_InvalidID(t *testing.T) {
	ts := setupTestServer(t)
	defer ts.Close()

	resp, err := http.Get(ts.server.URL + "/api/v1/proofs/not-a-uuid")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
}

func TestUIIndex(t *testing.T) {
	ts := setupTestServer(t)
	defer ts.Close()

	resp, err := http.Get(ts.server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
}

func TestGetEvidence(t *testing.T) {
	ts := setupTestServer(t)
	defer ts.Close()

	docHash := sha256Hash("evidence-chain-doc")
	createBody, _ := json.Marshal(map[string]any{"hash": docHash, "algorithm": "SHA-256"})
	createResp, err := http.Post(ts.server.URL+"/api/v1/proofs", "application/json", bytes.NewReader(createBody))
	if err != nil {
		t.Fatal(err)
	}
	defer createResp.Body.Close()

	var created map[string]any
	json.NewDecoder(createResp.Body).Decode(&created) //nolint
	proofID := created["proofId"].(string)

	resp, err := http.Get(ts.server.URL + "/api/v1/proofs/" + proofID + "/evidence")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var evidence map[string]any
	json.NewDecoder(resp.Body).Decode(&evidence) //nolint
	if evidence["evidenceHash"] == nil {
		t.Error("evidenceHash missing")
	}
}

// TestConcurrentProofs creates 100 proofs concurrently and then verifies the
// entire chain is intact. This is the key concurrency correctness test.
func TestConcurrentProofs(t *testing.T) {
	ts := setupTestServer(t)
	defer ts.Close()

	const n = 100

	var wg sync.WaitGroup
	errors := make(chan error, n)

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			docHash := sha256Hash(fmt.Sprintf("concurrent-doc-%d-%d", idx, time.Now().UnixNano()))
			body, _ := json.Marshal(map[string]any{"hash": docHash, "algorithm": "SHA-256"})
			resp, err := http.Post(ts.server.URL+"/api/v1/proofs", "application/json", bytes.NewReader(body))
			if err != nil {
				errors <- err
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusCreated {
				errors <- fmt.Errorf("goroutine %d: expected 201, got %d", idx, resp.StatusCode)
			}
		}(i)
	}

	wg.Wait()
	close(errors)

	for err := range errors {
		t.Errorf("concurrent create error: %v", err)
	}

	// Verify the full chain
	resp, err := http.Post(ts.server.URL+"/api/v1/chain/verify", "application/json", bytes.NewReader([]byte("{}")))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var result map[string]any
	json.NewDecoder(resp.Body).Decode(&result) //nolint

	if result["valid"] != true {
		t.Errorf("chain should be valid after concurrent inserts, got: %v", result)
	}

	checked := result["checkedProofs"].(float64)
	if int(checked) < n {
		t.Errorf("expected at least %d checked proofs, got %v", n, checked)
	}
}

func TestHealthLive(t *testing.T) {
	ts := setupTestServer(t)
	defer ts.Close()

	resp, err := http.Get(ts.server.URL + "/health/live")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
}

func TestHealthReady(t *testing.T) {
	ts := setupTestServer(t)
	defer ts.Close()

	resp, err := http.Get(ts.server.URL + "/health/ready")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
}
