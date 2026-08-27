package security

import "testing"

func TestLimiterAllowsBurstThenBlocks(t *testing.T) {
	l := NewLimiter(1, 2)
	if !l.Allow("a", 1) || !l.Allow("a", 1) {
		t.Fatal("burst should allow two requests")
	}
	if l.Allow("a", 1) {
		t.Fatal("third request should be limited")
	}
	if !l.Allow("b", 1) {
		t.Fatal("a different key should have its own bucket")
	}
}

func TestAPIKeyMatch(t *testing.T) {
	if APIKeyMatch("", "") {
		t.Fatal("empty keys must not match")
	}
	if APIKeyMatch("secret", "secret2") {
		t.Fatal("different keys must not match")
	}
	if !APIKeyMatch("secret", "secret") {
		t.Fatal("equal keys must match")
	}
}
