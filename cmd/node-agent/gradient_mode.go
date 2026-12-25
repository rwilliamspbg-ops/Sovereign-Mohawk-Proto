package main

import (
	"fmt"
	"hash/fnv"
	"math"
	"os"
	"strconv"
)

const (
	// The live "seeded" base is uniform in [0, 2), so its mean is 1.0.
	// MOHAWK_GRADIENT_BIAS is an offset from that center, matching the
	// honest-centroid-plus-bias convention used by the hbft adversaries.
	honestGradientCenter = 1.0
	defaultGradientBias  = 0.0
)

func gradientBias() float64 {
	raw := os.Getenv("MOHAWK_GRADIENT_BIAS")
	if raw == "" {
		return defaultGradientBias
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return defaultGradientBias
	}
	return v
}

func gradientState(nodeID string, round int) uint64 {
	h := fnv.New64a()
	_, _ = fmt.Fprintf(h, "%s:%d", nodeID, round)
	return h.Sum64()
}

// generateGradientVector produces a deterministic synthetic gradient vector.
// "zero" preserves the legacy all-zero behaviour, "seeded" produces bounded
// per-node/per-round values so Multi-Krum has meaningful distances, and
// "byzantine" adds a single large poisoned coordinate for adversarial tests.
//
// The adaptive/colluding/krum-targeting modes create a coherent fake cluster
// around MOHAWK_GRADIENT_BIAS instead of a single-coordinate outlier:
//   - adaptive: tight per-node jitter around the bias (mimics a colluding
//     group without being bit-identical),
//   - colluding / krum-targeting: identical fake vectors at the bias,
//   - equivocation: one sign per node/round around the bias.
func generateGradientVector(nodeID string, round int, mode string) []float64 {
	vector := make([]float64, 128)
	if mode == "" || mode == "zero" {
		return vector
	}
	if mode == "file" {
		if path := os.Getenv("MOHAWK_GRADIENT_FILE"); path != "" {
			if trained, err := parseGradientFile(path); err == nil {
				return trained
			}
		}
		// Fall through to deterministic synthetic values if the trained
		// gradient file is unavailable, so the agent keeps making progress.
	}

	state := gradientState(nodeID, round)
	bias := honestGradientCenter + gradientBias()

	switch mode {
	case "adaptive":
		for i := range vector {
			state = state*6364136223846793005 + 1442695040888963407
			// Deterministic per-node jitter in [-0.01, 0.01).
			jitter := float64(int64(state>>33)%1000000)/1000000.0 - 0.5
			vector[i] = bias + jitter*0.02
		}
		return vector
	case "colluding", "krum-targeting":
		// Tight, identical fake cluster at the bias. The name documents the
		// intended attack; the generator itself is intentionally simple.
		for i := range vector {
			vector[i] = bias
		}
		return vector
	case "equivocation":
		sign := 1.0
		if state%2 == 1 {
			sign = -1.0
		}
		for i := range vector {
			vector[i] = sign * bias
		}
		return vector
	case "byzantine":
		for i := range vector {
			state = state*6364136223846793005 + 1442695040888963407
			vector[i] = float64(int64(state>>33)%2000000) / 1000000.0
		}
		vector[0] = 1000000.0
		return vector
	default: // seeded / unknown
		for i := range vector {
			state = state*6364136223846793005 + 1442695040888963407
			vector[i] = float64(int64(state>>33)%2000000) / 1000000.0
		}
		return vector
	}
}
