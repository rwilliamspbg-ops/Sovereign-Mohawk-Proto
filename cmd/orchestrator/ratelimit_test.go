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
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestIPTokenBucketLimiterAllowsBurstThenDeniesUntilRefill(t *testing.T) {
	limiter := newIPTokenBucketLimiter(60) // burst 60, refill 1 token/second
	frozen := time.Unix(1700000000, 0)
	limiter.now = func() time.Time { return frozen }

	allowed := 0
	for i := 0; i < 60; i++ {
		if ok, _ := limiter.allow("10.0.0.1"); ok {
			allowed++
		}
	}
	if allowed != 60 {
		t.Fatalf("allowed %d requests in the burst, want 60", allowed)
	}

	ok, retryAfter := limiter.allow("10.0.0.1")
	if ok {
		t.Fatal("61st request was allowed, want denied")
	}
	if retryAfter < time.Second {
		t.Fatalf("retry-after = %v, want >= 1s", retryAfter)
	}

	frozen = frozen.Add(2 * time.Second)
	if ok, _ := limiter.allow("10.0.0.1"); !ok {
		t.Fatal("request after the bucket refilled was denied")
	}
}

func TestIPTokenBucketLimiterKeysByClientIP(t *testing.T) {
	limiter := newIPTokenBucketLimiter(1) // burst 1
	limiter.now = func() time.Time { return time.Unix(1700000000, 0) }

	if ok, _ := limiter.allow("10.0.0.2"); !ok {
		t.Fatal("first request from 10.0.0.2 denied")
	}
	if ok, _ := limiter.allow("10.0.0.2"); ok {
		t.Fatal("second request from the same IP allowed with a burst of 1")
	}
	if ok, _ := limiter.allow("10.0.0.3"); !ok {
		t.Fatal("a different client IP must have its own budget")
	}
}

// PT-RL-01: a burst of unauthenticated requests from one IP must eventually get a
// 429 with a Retry-After header, and the wrapped handler must not run for the
// rejected request.
func TestRateLimitMiddlewareReturns429WithRetryAfter(t *testing.T) {
	previous := orchestratorRateLimiter
	orchestratorRateLimiter = newIPTokenBucketLimiter(1) // burst 1
	orchestratorRateLimiter.now = func() time.Time { return time.Unix(1700000000, 0) }
	defer func() { orchestratorRateLimiter = previous }()

	handlerCalls := 0
	handler := rateLimitMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerCalls++
		w.WriteHeader(http.StatusOK)
	}))

	first := httptest.NewRequest(http.MethodGet, "/jobs/next", nil)
	first.RemoteAddr = "203.0.113.5:40000"
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, first)
	if recorder.Code != http.StatusOK || handlerCalls != 1 {
		t.Fatalf("first request: code=%d handlerCalls=%d, want 200/1", recorder.Code, handlerCalls)
	}

	// Same client IP, a different ephemeral source port: must share the budget.
	second := httptest.NewRequest(http.MethodGet, "/jobs/next", nil)
	second.RemoteAddr = "203.0.113.5:40001"
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, second)
	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("second request: code=%d, want 429", recorder.Code)
	}
	retryAfter := recorder.Header().Get("Retry-After")
	if retryAfter == "" {
		t.Fatal("429 response is missing the Retry-After header")
	}
	if seconds, err := strconv.Atoi(retryAfter); err != nil || seconds < 1 {
		t.Fatalf("Retry-After = %q, want an integer >= 1", retryAfter)
	}
	if handlerCalls != 1 {
		t.Fatalf("handler ran %d times; the rejected request must not reach the handler", handlerCalls)
	}
}

func TestRateLimitMiddlewareSkipsHealthAndMetrics(t *testing.T) {
	previous := orchestratorRateLimiter
	orchestratorRateLimiter = newIPTokenBucketLimiter(1) // burst 1
	orchestratorRateLimiter.now = func() time.Time { return time.Unix(1700000000, 0) }
	defer func() { orchestratorRateLimiter = previous }()

	handler := rateLimitMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for _, path := range []string{"/metrics", "/healthz"} {
		for i := 0; i < 5; i++ {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.RemoteAddr = "203.0.113.6:5000"
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, req)
			if recorder.Code != http.StatusOK {
				t.Fatalf("%s request %d: code=%d, want 200 (unmetered)", path, i, recorder.Code)
			}
		}
	}
}

func TestAPIRateLimitPerMinDefaultAndEnv(t *testing.T) {
	t.Setenv("MOHAWK_API_RATE_LIMIT_PER_MIN", "")
	if got := apiRateLimitPerMin(); got != defaultAPIRateLimitPerMin {
		t.Fatalf("unset env: got %d, want default %d", got, defaultAPIRateLimitPerMin)
	}

	t.Setenv("MOHAWK_API_RATE_LIMIT_PER_MIN", "300")
	if got := apiRateLimitPerMin(); got != 300 {
		t.Fatalf("env=300: got %d, want 300", got)
	}

	t.Setenv("MOHAWK_API_RATE_LIMIT_PER_MIN", "0")
	if got := apiRateLimitPerMin(); got != defaultAPIRateLimitPerMin {
		t.Fatalf("env=0: got %d, want default %d", got, defaultAPIRateLimitPerMin)
	}

	t.Setenv("MOHAWK_API_RATE_LIMIT_PER_MIN", "not-a-number")
	if got := apiRateLimitPerMin(); got != defaultAPIRateLimitPerMin {
		t.Fatalf("invalid env: got %d, want default %d", got, defaultAPIRateLimitPerMin)
	}
}

func TestClientIPStripsPort(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "198.51.100.9:12345"
	if got := clientIP(req); got != "198.51.100.9" {
		t.Fatalf("clientIP = %q, want 198.51.100.9", got)
	}

	bare := httptest.NewRequest(http.MethodGet, "/", nil)
	bare.RemoteAddr = "198.51.100.9"
	if got := clientIP(bare); got != "198.51.100.9" {
		t.Fatalf("clientIP without a port = %q, want 198.51.100.9", got)
	}
}
