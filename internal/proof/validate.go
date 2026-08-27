package proof

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	maxMetadataBytes = 4096
	maxCreatedByLen  = 255
)

func validateMetadata(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	if len(raw) > maxMetadataBytes {
		return nil, fmt.Errorf("%w: metadata must be at most %d bytes", ErrInvalidRequest, maxMetadataBytes)
	}
	if !json.Valid(raw) {
		return nil, fmt.Errorf("%w: metadata must be valid JSON", ErrInvalidRequest)
	}

	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, fmt.Errorf("%w: metadata must be valid JSON", ErrInvalidRequest)
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: metadata must be a JSON object", ErrInvalidRequest)
	}

	out, err := json.Marshal(obj)
	if err != nil {
		return nil, fmt.Errorf("%w: metadata could not be encoded", ErrInvalidRequest)
	}
	return out, nil
}

func validateCreatedBy(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	if !utf8.ValidString(s) {
		return "", fmt.Errorf("%w: createdBy must be valid UTF-8", ErrInvalidRequest)
	}
	if utf8.RuneCountInString(s) > maxCreatedByLen {
		return "", fmt.Errorf("%w: createdBy must be at most %d characters", ErrInvalidRequest, maxCreatedByLen)
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("%w: createdBy must not contain control characters", ErrInvalidRequest)
		}
	}
	return s, nil
}

func parseProofID(id string) (string, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return "", fmt.Errorf("%w: proof id must be a UUID", ErrInvalidRequest)
	}
	if parsed.Version() != 4 {
		// Accept any RFC 4122 UUID so historically stored values remain fetchable.
		return parsed.String(), nil
	}
	return parsed.String(), nil
}
