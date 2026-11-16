package main

import (
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"
)

type windowState struct {
	start time.Time
	count int
}

// rateLimiter is a fixed-window limiter keyed by client IP, matching the
// semantics of express-rate-limit used before (same window, same budget).
type rateLimiter struct {
	mu      sync.Mutex
	window  time.Duration
	max     int
	message string
	visits  map[string]*windowState
}

func newRateLimiter(window time.Duration, max int, message string) *rateLimiter {
	rl := &rateLimiter{
		window:  window,
		max:     max,
		message: message,
		visits:  make(map[string]*windowState),
	}
	go rl.cleanupLoop()
	return rl
}

func (rl *rateLimiter) cleanupLoop() {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for range t.C {
		rl.mu.Lock()
		now := time.Now()
		for k, w := range rl.visits {
			if now.Sub(w.start) >= rl.window {
				delete(rl.visits, k)
			}
		}
		rl.mu.Unlock()
	}
}

// allow records one hit for key and reports whether it stays within budget.
func (rl *rateLimiter) allow(key string) (allowed bool, remaining int, resetSeconds int) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	w, ok := rl.visits[key]
	if !ok || now.Sub(w.start) >= rl.window {
		w = &windowState{start: now}
		rl.visits[key] = w
	}
	resetSeconds = int((rl.window - now.Sub(w.start)).Seconds())
	if resetSeconds < 0 {
		resetSeconds = 0
	}
	if w.count >= rl.max {
		return false, 0, resetSeconds
	}
	w.count++
	return true, rl.max - w.count, resetSeconds
}

// middleware applies the limit before the handler runs, like app.use(path, limiter).
func (rl *rateLimiter) middleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		allowed, remaining, reset := rl.allow(clientIP(r))
		w.Header().Set("RateLimit-Policy", fmt.Sprintf("%d;w=%d", rl.max, int(rl.window.Seconds())))
		w.Header().Set("RateLimit-Limit", strconv.Itoa(rl.max))
		w.Header().Set("RateLimit-Remaining", strconv.Itoa(remaining))
		w.Header().Set("RateLimit-Reset", strconv.Itoa(reset))
		if !allowed {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": rl.message})
			return
		}
		next(w, r)
	}
}
