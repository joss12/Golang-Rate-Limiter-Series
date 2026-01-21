package middleware

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"rate-limiter1/models"
	"rate-limiter1/store"
	"strings"
	"sync"
	"time"
)

type RateLimiter struct {
	store           *store.LimiterStore
	defaultConfig   models.RateLimitConfig
	endpointConfigs map[string]models.RateLimitConfig // Path -> Config
	mu              sync.Mutex
}

func NewRateLimiter(store *store.LimiterStore, defaultConfig models.RateLimitConfig) *RateLimiter {
	return &RateLimiter{
		store:           store,
		defaultConfig:   defaultConfig,
		endpointConfigs: make(map[string]models.RateLimitConfig),
	}
}

// SetEndpointLimit sets a custom rate limit for a specific endpoint
func (rl *RateLimiter) SetEndpointLimit(path string, config models.RateLimitConfig) {
	rl.endpointConfigs[path] = config
}

// getConfigForPath returns the appropriate config for the given path
func (rl *RateLimiter) getConfigForPath(path string) models.RateLimitConfig {
	// Check for exact match first
	if config, exists := rl.endpointConfigs[path]; exists {
		return config
	}

	// Check for prefix matches (e.g., /api/heavy/* matches /api/heavy/resource)
	for prefix, config := range rl.endpointConfigs {
		if strings.HasPrefix(path, prefix) {
			return config
		}
	}

	return rl.defaultConfig
}

func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Extract client ID (IP address only, strip port)
		clientID := r.RemoteAddr
		if host, _, err := net.SplitHostPort(clientID); err == nil {
			clientID = host
		}

		// Get config for this specific endpoint
		config := rl.getConfigForPath(r.URL.Path)

		// Use endpoint-specific key for rate limiting
		rateLimitKey := fmt.Sprintf("%s:%s", clientID, r.URL.Path)

		// Lock for thread safety
		rl.mu.Lock()
		defer rl.mu.Unlock()

		// Get current state
		client, err := rl.store.GetClient(rateLimitKey)
		if err != nil {
			log.Printf("Error fetching client: %v", err)
			http.Error(w, "Internal error", http.StatusInternalServerError)
			return
		}

		// New client - initialize with full tokens
		if client == nil {
			client = &models.ClientState{
				ClientID:   rateLimitKey,
				Tokens:     config.MaxTokens,
				LastRefill: time.Now(),
			}
		}

		// Refill tokens based on time elapsed
		client.Refill(config)

		// Try to consume a token
		if !client.ConsumeToken() {
			w.Header().Set("X-RateLimit-Limit", fmt.Sprintf("%.0f", config.MaxTokens))
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			w.Write([]byte("Rate limit exceeded"))

			// Still save state
			rl.store.UpdateClient(client)
			return
		}

		// Update state
		if err := rl.store.UpdateClient(client); err != nil {
			log.Printf("Error updating client: %v", err)
		}

		// Add rate limit headers
		w.Header().Set("X-RateLimit-Limit", fmt.Sprintf("%.0f", config.MaxTokens))
		w.Header().Set("X-RateLimit-Remaining", fmt.Sprintf("%.0f", client.Tokens))

		// Allow request through
		next.ServeHTTP(w, r)
	})
}

// StatusHandler returns current rate limit status for the calling IP
func (rl *RateLimiter) StatusHandler(w http.ResponseWriter, r *http.Request) {
	clientID := r.RemoteAddr
	if host, _, err := net.SplitHostPort(clientID); err == nil {
		clientID = host
	}

	rl.mu.Lock()
	defer rl.mu.Unlock()

	// Get all clients from store
	clients, err := rl.store.GetAllClients()
	if err != nil {
		http.Error(w, "Error fetching status", http.StatusInternalServerError)
		return
	}

	// Filter to only this client's records
	type EndpointStatus struct {
		Endpoint   string  `json:"endpoint"`
		Tokens     float64 `json:"tokens_remaining"`
		MaxTokens  float64 `json:"max_tokens"`
		LastRefill string  `json:"last_refill"`
	}

	var statuses []EndpointStatus
	for _, client := range clients {
		// Check if this record belongs to the requesting client
		if strings.HasPrefix(client.ClientID, clientID+":") {
			endpoint := strings.TrimPrefix(client.ClientID, clientID+":")
			config := rl.getConfigForPath(endpoint)

			statuses = append(statuses, EndpointStatus{
				Endpoint:   endpoint,
				Tokens:     client.Tokens,
				MaxTokens:  config.MaxTokens,
				LastRefill: client.LastRefill.Format(time.RFC3339),
			})
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"client_ip": clientID,
		"endpoints": statuses,
	})
}

// ResetHandler clears all rate limits (for testing)
func (rl *RateLimiter) ResetHandler(w http.ResponseWriter, r *http.Request) {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	if err := rl.store.DeleteAllClients(); err != nil {
		http.Error(w, "Error resetting limits", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"message": "All rate limits reset successfully",
	})
}
