package middleware

import (
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const (
	requestsPerSecond = rate.Limit(2)
	requestBurst      = 20
	maxRateLimiters   = 10000
	visitorExpiry     = 10 * time.Minute
)

type visitor struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

type clientRateLimiter struct {
	mu       sync.Mutex
	visitors map[string]*visitor
	requests uint64
	rate     rate.Limit
	burst    int
}

func RateLimit() func(http.Handler) http.Handler {
	return newRateLimitMiddleware(requestsPerSecond, requestBurst)
}

func newRateLimitMiddleware(limit rate.Limit, burst int) func(http.Handler) http.Handler {
	clients := &clientRateLimiter{
		visitors: make(map[string]*visitor),
		rate:     limit,
		burst:    burst,
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !clients.allow(clientIP(r.RemoteAddr), time.Now()) {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.Header().Set("Retry-After", "1")
				w.WriteHeader(http.StatusTooManyRequests)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "rate limit exceeded"})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (l *clientRateLimiter) allow(ip string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.requests++

	client, exists := l.visitors[ip]
	if !exists {
		if len(l.visitors) >= maxRateLimiters {
			l.removeExpired(now)
			if len(l.visitors) >= maxRateLimiters {
				return false
			}
		}
		client = &visitor{limiter: rate.NewLimiter(l.rate, l.burst)}
		l.visitors[ip] = client
	}
	client.lastSeen = now

	if l.requests%256 == 0 {
		l.removeExpired(now)
	}
	return client.limiter.Allow()
}

func (l *clientRateLimiter) removeExpired(now time.Time) {
	for ip, client := range l.visitors {
		if now.Sub(client.lastSeen) > visitorExpiry {
			delete(l.visitors, ip)
		}
	}
}

func clientIP(remoteAddress string) string {
	host, _, err := net.SplitHostPort(remoteAddress)
	if err != nil {
		return strings.TrimSpace(remoteAddress)
	}
	return host
}
