package main

import (
	"log"
	"net/http"
	"rate-limiter1/middleware"
	"rate-limiter1/models"
	"rate-limiter1/store"
)

func main() {
	// Initialize store
	limiterStore, err := store.NewLimiterStore("./rate_limits.db")
	if err != nil {
		log.Fatal(err)
	}
	defer limiterStore.Close()

	// Default config: 10 requests per minute
	defaultConfig := models.RateLimitConfig{
		MaxTokens:  10,
		RefillRate: 10.0 / 60.0,
	}

	rateLimiter := middleware.NewRateLimiter(limiterStore, defaultConfig)

	// Configure per-endpoint limits
	rateLimiter.SetEndpointLimit("/api/heavy", models.RateLimitConfig{
		MaxTokens:  3,          // Only 3 requests
		RefillRate: 3.0 / 60.0, // per minute
	})

	rateLimiter.SetEndpointLimit("/api/light", models.RateLimitConfig{
		MaxTokens:  50,          // 50 requests
		RefillRate: 50.0 / 60.0, // per minute
	})

	// Sample handlers
	mux := http.NewServeMux()

	mux.HandleFunc("/api/resource", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("Default endpoint - 10 req/min"))
	})

	mux.HandleFunc("/api/heavy", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("Heavy endpoint - 3 req/min"))
	})

	mux.HandleFunc("/api/light", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("Light endpoint - 50 req/min"))
	})

	// Management endpoints (NOT rate limited)
	mux.HandleFunc("/admin/status", rateLimiter.StatusHandler)
	mux.HandleFunc("/admin/reset", rateLimiter.ResetHandler)

	// Wrap only API routes with rate limiter
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Skip rate limiting for admin endpoints
		if r.URL.Path == "/admin/status" || r.URL.Path == "/admin/reset" {
			mux.ServeHTTP(w, r)
			return
		}

		// Apply rate limiting to everything else
		rateLimiter.Middleware(mux).ServeHTTP(w, r)
	})

	port := ":8082"
	log.Printf("Server starting on %s\n", port)
	log.Println("Endpoints:")
	log.Println("  /api/resource - 10 req/min (default)")
	log.Println("  /api/heavy    - 3 req/min")
	log.Println("  /api/light    - 50 req/min")
	log.Println("  /admin/status - Check rate limit status")
	log.Println("  /admin/reset  - Reset all rate limits")
	log.Fatal(http.ListenAndServe(port, handler))
}
