package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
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
	if got := rr.Header().Get("Retry-After"); got != "1" {
		t.Errorf("expected Retry-After header '1', got %q", got)
	}
}
