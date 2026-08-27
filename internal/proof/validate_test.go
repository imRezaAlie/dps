package proof

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestValidateMetadata_Object(t *testing.T) {
	got, err := validateMetadata(json.RawMessage(`{"documentType":"contract"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(got) {
		t.Fatalf("invalid json: %s", got)
	}
}

func TestValidateMetadata_RejectsArray(t *testing.T) {
	_, err := validateMetadata(json.RawMessage(`[1,2,3]`))
	if !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("expected ErrInvalidRequest, got %v", err)
	}
}

func TestValidateMetadata_TooLarge(t *testing.T) {
	raw := json.RawMessage(`{"x":"` + strings.Repeat("a", maxMetadataBytes) + `"}`)
	_, err := validateMetadata(raw)
	if !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("expected ErrInvalidRequest, got %v", err)
	}
}

func TestValidateCreatedBy_ControlChar(t *testing.T) {
	_, err := validateCreatedBy("ok\nnot")
	if !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("expected ErrInvalidRequest, got %v", err)
	}
}

func TestParseProofID(t *testing.T) {
	if _, err := parseProofID("not-a-uuid"); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("expected ErrInvalidRequest, got %v", err)
	}
	id := "550e8400-e29b-41d4-a716-446655440000"
	got, err := parseProofID(id)
	if err != nil {
		t.Fatal(err)
	}
	if got != id {
		t.Fatalf("got %s", got)
	}
}
