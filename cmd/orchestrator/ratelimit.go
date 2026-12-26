// Copyright 2026 Sovereign-Mohawk Core Team
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package main

import (
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// defaultAPIRateLimitPerMin is the pre-auth per-IP request budget. It is
// deliberately generous: it exists to bound an unauthenticated flood before any
// handler (or mTLS-terminated auth) runs, not to shape normal traffic.
const defaultAPIRateLimitPerMin = 120

// ipTokenBucket is one client's token bucket. Tokens refill continuously at
// perMin/60 per second and are capped at the bucket capacity (the per-minute
// budget), so a client may burst up to a full minute's allowance and then is
// held to the sustained rate.
type ipTokenBucket struct {
	tokens float64
	last   time.Time
}

// ipTokenBucketLimiter is a per-client-IP token-bucket rate limiter. It is keyed
// on the client IP only (never the ephemeral source port), so a keep-alive client
// shares one budget regardless of how many connections it opens.
type ipTokenBucketLimiter struct {
	mu       sync.Mutex
	perMin   float64
	capacity float64
	buckets  map[string]*ipTokenBucket
	now      func() time.Time
}

func newIPTokenBucketLimiter(perMin int) *ipTokenBucketLimiter {
	if perMin <= 0 {
		perMin = defaultAPIRateLimitPerMin
	}
	return &ipTokenBucketLimiter{
		perMin:   float64(perMin),
		capacity: float64(perMin),
		buckets:  make(map[string]*ipTokenBucket),
		now:      time.Now,
	}
}

// allow reports whether a request from ip may proceed and, when it may not, how
// long the caller should wait before retrying.
func (l *ipTokenBucketLimiter) allow(ip string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	bucket, ok := l.buckets[ip]
	if !ok {
		bucket = &ipTokenBucket{tokens: l.capacity, last: now}
		l.buckets[ip] = bucket
	}
	if elapsed := now.Sub(bucket.last).Seconds(); elapsed > 0 {
		bucket.tokens += elapsed * (l.perMin / 60.0)
		if bucket.tokens > l.capacity {
			bucket.tokens = l.capacity
		}
		bucket.last = now
	}
	if bucket.tokens >= 1 {
		bucket.tokens--
		return true, 0
	}

	refillPerSecond := l.perMin / 60.0
	deficit := 1 - bucket.tokens
	retry := time.Duration(deficit / refillPerSecond * float64(time.Second))
	if retry < time.Second {
		retry = time.Second
	}
	return false, retry
}

// apiRateLimitPerMin resolves the pre-auth per-IP budget from
// MOHAWK_API_RATE_LIMIT_PER_MIN, falling back to the generous default when the
// variable is unset, unparseable, or non-positive (a zero budget would reject
// all traffic, which is never the intended hardening).
func apiRateLimitPerMin() int {
	raw := strings.TrimSpace(os.Getenv("MOHAWK_API_RATE_LIMIT_PER_MIN"))
	if raw == "" {
		return defaultAPIRateLimitPerMin
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil || parsed <= 0 {
		return defaultAPIRateLimitPerMin
	}
	return parsed
}

var orchestratorRateLimiter = newIPTokenBucketLimiter(apiRateLimitPerMin())

// clientIP extracts the client IP from a request, dropping the ephemeral source
// port. RemoteAddr without a port (unusual) is used as-is.
func clientIP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// isUnmeteredPath reports whether a request path is exempt from the pre-auth
// limiter. Health and metrics probes are infrastructure traffic and must never
// be throttled, or a rate-limited node would be read as unhealthy.
func isUnmeteredPath(path string) bool {
	switch path {
	case "/metrics", "/healthz", "/health", "/readyz", "/livez":
		return true
	default:
		return false
	}
}

// rateLimitMiddleware applies the pre-auth per-IP token bucket. On rejection it
// returns 429 with a Retry-After header (whole seconds, at least 1) and never
// calls the wrapped handler.
func rateLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isUnmeteredPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		allowed, retryAfter := orchestratorRateLimiter.allow(clientIP(r))
		if !allowed {
			seconds := int(retryAfter / time.Second)
			if seconds < 1 {
				seconds = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}
