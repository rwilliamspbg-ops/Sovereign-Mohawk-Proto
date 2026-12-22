package main

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/tpm"
)

type Update struct {
	ID    string  `json:"id"`
	Value float64 `json:"value"`
}

const maxRequestBodyBytes int64 = 1 << 20

func authorizeRequest(r *http.Request) bool {
	expected := strings.TrimSpace(os.Getenv("AGGREGATOR_AUTH_TOKEN"))
	if expected == "" {
		return true
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) < 7 || !strings.EqualFold(auth[:7], "Bearer ") {
		return false
	}
	provided := strings.TrimSpace(auth[7:])
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

func aggregateHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !authorizeRequest(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)

	var updates []Update
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&updates); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		log.Printf("aggregate decode error: %v", err)
		return
	}
	if dec.More() {
		http.Error(w, "bad request: trailing data", http.StatusBadRequest)
		return
	}
	// Input validation: an empty, duplicate-ID, or non-finite batch must never
	// reach aggregation (empty previously produced plain_mean=NaN and a failed
	// JSON encode after the header was written).
	if len(updates) == 0 {
		writeJSONError(w, http.StatusBadRequest, "updates must be non-empty")
		return
	}
	seen := make(map[string]struct{}, len(updates))
	for _, u := range updates {
		if strings.TrimSpace(u.ID) == "" {
			writeJSONError(w, http.StatusBadRequest, "update id must be non-empty")
			return
		}
		if _, dup := seen[u.ID]; dup {
			writeJSONError(w, http.StatusBadRequest, "duplicate update id")
			return
		}
		seen[u.ID] = struct{}{}
		if math.IsNaN(u.Value) || math.IsInf(u.Value, 0) {
			writeJSONError(w, http.StatusBadRequest, "update value must be finite")
			return
		}
	}

	totalNodes, maliciousNodes, err := formalCheckInputs()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusFailedDependency)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":            "failed",
			"formal_check_pass": false,
			"message":           "formal verification check failed",
		})
		log.Printf("formal verification check failed: %v", err)
		return
	}
	if err := verifyFormalByzantineCheck(totalNodes, maliciousNodes); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusFailedDependency)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":            "failed",
			"formal_check_pass": false,
			"message":           "formal verification check failed",
		})
		log.Printf("formal verification check failed: %v", err)
		return
	}

	// The formal check is about THIS batch: env-configured counts that do not
	// match len(updates) must not yield formal_check_pass=true (previously a
	// 1-update request passed under an n=101 configuration).
	if len(updates) != totalNodes {
		writeJSONError(w, http.StatusBadRequest,
			"update count does not match AGGREGATOR_TOTAL_NODES")
		return
	}

	fmt.Printf("Aggregating %d updates\n", len(updates))

	// Value-level return: MultiKrum robust aggregate. The non-robust plain
	// mean is exposed only when AGGREGATOR_EXPOSE_PLAIN_MEAN=1 (benchmark
	// driver opt-in); by default plain_mean is null so a live caller cannot
	// mistake the non-robust value for the aggregate. krum_mean is likewise
	// null, never a misleading 0 sentinel, when Krum is unavailable.
	vals := make([][]float64, len(updates))
	plain := 0.0
	for i, u := range updates {
		vals[i] = []float64{u.Value}
		plain += u.Value
	}
	plain /= float64(len(updates))
	var plainMean *float64
	if os.Getenv("AGGREGATOR_EXPOSE_PLAIN_MEAN") == "1" {
		plainMean = &plain
	}
	var krumMean *float64
	krumSelected := 0
	if maliciousNodes > 0 && len(updates) > 2*maliciousNodes+2 {
		if m, sel, _, err := internal.MultiKrumAggregate(vals, maliciousNodes, 0); err == nil && len(m) > 0 {
			krumMean = &m[0]
			krumSelected = len(sel)
		}
	}
	resp := map[string]any{
		"status":             "success",
		"formal_check_pass":  true,
		"n":                  len(updates),
		"malicious":          maliciousNodes,
		"plain_mean":         plainMean,
		"plain_mean_robust":  false,
		"krum_mean":          krumMean,
		"krum_available":     krumMean != nil,
		"krum_selected":      krumSelected,
	}
	// Encode to a buffer first so an encode failure is a clean 500, not a
	// truncated 200 body.
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(resp); err != nil {
		log.Printf("failed to encode: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(buf.Bytes())
}

func writeJSONError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":            "failed",
		"formal_check_pass": false,
		"message":           msg,
	})
}

func formalCheckInputs() (int, int, error) {
	totalNodes, hasTotal, err := parseOptionalIntEnv("AGGREGATOR_TOTAL_NODES")
	if err != nil {
		return 0, 0, err
	}
	maliciousNodes, hasMalicious, err := parseOptionalIntEnv("AGGREGATOR_MALICIOUS_NODES")
	if err != nil {
		return 0, 0, err
	}
	if !hasTotal || !hasMalicious {
		return 0, 0, fmt.Errorf("AGGREGATOR_TOTAL_NODES and AGGREGATOR_MALICIOUS_NODES must both be set for formal checks")
	}
	if totalNodes <= 0 || maliciousNodes < 0 || maliciousNodes >= totalNodes {
		return 0, 0, fmt.Errorf("invalid formal check counts total=%d malicious=%d", totalNodes, maliciousNodes)
	}
	return totalNodes, maliciousNodes, nil
}

func verifyFormalByzantineCheck(totalNodes, maliciousNodes int) error {
	_, checkErr := tpm.VerifyByzantineResilience(totalNodes, maliciousNodes)
	return checkErr
}

func parseOptionalIntEnv(key string) (int, bool, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return 0, false, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, true, fmt.Errorf("invalid %s=%q: %w", key, raw, err)
	}
	return v, true, nil
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	http.HandleFunc("/aggregate", aggregateHandler)
	server := &http.Server{
		Addr:              ":" + port,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	fmt.Printf("Aggregator service starting on port %s...\n", port)
	if err := server.ListenAndServe(); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
