package main

import (
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	maxTrackedClients = 10000
	trackerTTL        = 5 * time.Minute
)

type clientTracker struct {
	tokens     float64
	lastRefill time.Time
}

var (
	trackers = make(map[string]*clientTracker)
	mu       sync.Mutex
)

func clientIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return remoteAddr
	}
	return host
}

func evictStaleTrackersLocked(now time.Time, ttl time.Duration) {
	for ip, tracker := range trackers {
		if now.Sub(tracker.lastRefill) > ttl {
			delete(trackers, ip)
		}
	}
}

func writeRateLimitExceeded(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Retry-After", "1")
	w.WriteHeader(http.StatusTooManyRequests)
	_, _ = w.Write([]byte(`{"error":"Too Many Requests"}` + "\n"))
}

func RateLimitMiddleware(limitPerSec float64, burst float64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := clientIP(r.RemoteAddr)
			mu.Lock()
			tracker, exists := trackers[ip]
			now := time.Now()

			if !exists {
				if len(trackers) >= maxTrackedClients {
					evictStaleTrackersLocked(now, trackerTTL)
				}
				if len(trackers) >= maxTrackedClients {
					mu.Unlock()
					writeRateLimitExceeded(w)
					return
				}
				trackers[ip] = &clientTracker{tokens: burst - 1.0, lastRefill: now}
				mu.Unlock()
				next.ServeHTTP(w, r)
				return
			}

			elapsed := now.Sub(tracker.lastRefill).Seconds()
			tracker.tokens += elapsed * limitPerSec
			if tracker.tokens > burst {
				tracker.tokens = burst
			}
			tracker.lastRefill = now

			if tracker.tokens < 1.0 {
				mu.Unlock()
				writeRateLimitExceeded(w)
				return
			}

			tracker.tokens -= 1.0
			mu.Unlock()
			next.ServeHTTP(w, r)
		})
	}
}
