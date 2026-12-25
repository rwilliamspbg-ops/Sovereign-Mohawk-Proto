package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
)

// envInt reads a non-empty integer environment variable, or def when unset.
// A present but malformed value is fatal: the live aggregator must fail closed
// rather than silently use a different configuration.
func envInt(key string, def int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		log.Fatalf("%s=%q is not a valid integer; refusing to start (fail closed)", key, raw)
	}
	return v
}

// envFloat reads a non-empty floating-point environment variable, or def when
// unset. Malformed values are fatal for the same fail-closed reason.
func envFloat(key string, def float64) float64 {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return def
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		log.Fatalf("%s=%q is not a valid float; refusing to start (fail closed)", key, raw)
	}
	return v
}

// envBool reads a boolean environment variable, or def when unset. Malformed
// values are fatal so a typo cannot silently disable the reputation layer.
func envBool(key string, def bool) bool {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return def
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		log.Fatalf("%s=%q is not a valid boolean; refusing to start (fail closed)", key, raw)
	}
	return v
}

// loadReputationReference loads an explicit trusted reference from a JSON file.
// The accepted formats are a top-level JSON array of numbers or an object with a
// "reference" array. The file is operator-curated and must already be dimension-
// compatible with the live gradients; the tracker re-checks the dimension at the
// first batch and fails closed if it does not match.
func loadReputationReference(path string) ([]float64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read reference: %w", err)
	}
	var direct []float64
	if err := json.Unmarshal(data, &direct); err == nil {
		if len(direct) == 0 {
			return nil, fmt.Errorf("reference array is empty")
		}
		return direct, nil
	}
	var wrapped struct {
		Reference []float64 `json:"reference"`
	}
	if err := json.Unmarshal(data, &wrapped); err == nil {
		if len(wrapped.Reference) == 0 {
			return nil, fmt.Errorf("reference array is empty")
		}
		return wrapped.Reference, nil
	}
	return nil, fmt.Errorf("reference must be a JSON array of numbers or an object with a 'reference' array")
}
