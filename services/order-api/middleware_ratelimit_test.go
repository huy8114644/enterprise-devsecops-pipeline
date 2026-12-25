package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRateLimitMiddleware(t *testing.T) {
	handler := RateLimitMiddleware(0.1, 2)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// First two requests from the same IP (different ephemeral ports) should succeed.
	for i, addr := range []string{"192.0.2.10:10001", "192.0.2.10:10002"} {
		req := httptest.NewRequest("GET", "/api/v1/orders", nil)
		req.RemoteAddr = addr
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Fatalf("request %d returned status %d, want %d", i+1, rr.Code, http.StatusOK)
		}
	}

	// Third request from the same IP should be rate limited.
	req := httptest.NewRequest("GET", "/api/v1/orders", nil)
	req.RemoteAddr = "192.0.2.10:10003"
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("expected status %d, got %d", http.StatusTooManyRequests, rr.Code)
	}
	if got := rr.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("expected Content-Type 'application/json', got %q", got)
	}
	if got := rr.Header().Get("Retry-After"); got != "1" {
		t.Errorf("expected Retry-After header '1', got %q", got)
	}
}

func TestEvictStaleTrackers(t *testing.T) {
	now := time.Now()

	mu.Lock()
	original := trackers
	trackers = map[string]*clientTracker{
		"198.51.100.1": {tokens: 1, lastRefill: now.Add(-10 * time.Minute)},
		"198.51.100.2": {tokens: 1, lastRefill: now.Add(-1 * time.Minute)},
	}
	defer func() {
		trackers = original
		mu.Unlock()
	}()

	evictStaleTrackersLocked(now, trackerTTL)

	if _, exists := trackers["198.51.100.1"]; exists {
		t.Errorf("expected stale tracker 198.51.100.1 to be evicted")
	}
	if _, exists := trackers["198.51.100.2"]; !exists {
		t.Errorf("expected active tracker 198.51.100.2 to be retained")
	}
}
