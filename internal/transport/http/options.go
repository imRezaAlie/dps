package http

import (
	"github.com/rezaali/digital-proof-service/internal/security"
)

const maxBodyBytes = 1 << 20 // 1 MiB

// RouterConfig controls HTTP-layer security behaviour.
type RouterConfig struct {
	RateLimitRPS   float64
	RateLimitBurst int
	CORSOrigins    []string
	APIKey         string
	TrustProxy     bool
	EnableHSTS     bool
}

// TestRouterConfig disables throttling so integration tests can burst writes.
func TestRouterConfig() RouterConfig {
	return RouterConfig{
		RateLimitRPS:   10_000,
		RateLimitBurst: 10_000,
	}
}

func newLimiter(cfg RouterConfig) *security.Limiter {
	return security.NewLimiter(cfg.RateLimitRPS, cfg.RateLimitBurst)
}
