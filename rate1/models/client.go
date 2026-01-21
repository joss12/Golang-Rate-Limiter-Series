package models

import "time"

type RateLimitConfig struct {
	MaxTokens    float64
	RefillRate   float64
	RefillPeriod time.Duration
}

type ClientState struct {
	ClientID   string
	Tokens     float64
	LastRefill time.Time
}

// Refill calculates new token count based on time elapsed
func (c *ClientState) Refill(config RateLimitConfig) {
	now := time.Now()
	elapsed := now.Sub(c.LastRefill)

	//Calculate tokens to add
	tokensToAdd := elapsed.Seconds() * config.RefillRate

	//Cap at max Tokens
	c.Tokens = min(c.Tokens+tokensToAdd, config.MaxTokens)
	c.LastRefill = now
}

// ConsumeToken tries oto take 1 token, returns success
func (c *ClientState) ConsumeToken() bool {
	if c.Tokens >= 1.0 {
		c.Tokens -= 1.0
		return true
	}
	return false
}

func min(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
