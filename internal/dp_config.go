// Copyright 2026 Sovereign-Mohawk Core Team
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package internal

import (
	"math"
	"os"
	"strconv"
	"strings"
)

const (
	defaultDPSigma         = 0.5
	defaultDPTargetEpsilon = 2.0
	defaultDPDelta         = 1e-5
	defaultDPMinEpsilon    = 0.2
	defaultDPMaxEpsilon    = 2.0
	defaultDPSensitivity   = 1.0
)

// DPConfig defines the single runtime source of truth for DP-SGD privacy knobs.
//
// Sigma is the Gaussian noise multiplier (absolute noise standard deviation
// is Sigma*Sensitivity). Sensitivity is the L2 sensitivity of the released
// aggregate query; the default of 1.0 preserves the historical unit-
// sensitivity behaviour, but integrators must set MOHAWK_DP_SENSITIVITY to
// the exact L2 sensitivity of their clipping/aggregation rule. See
// docs/ZK_DP_MECHANISM_ANALYSIS.md.
type DPConfig struct {
	Sigma         float64
	Sensitivity   float64
	TargetEpsilon float64
	Delta         float64
	Adaptive      bool
	MinEpsilon    float64
	MaxEpsilon    float64
}

// LoadDPConfig resolves DP configuration from environment variables with
// validated fallbacks.
func LoadDPConfig() DPConfig {
	minEps := envFloat("MOHAWK_DP_MIN_EPSILON", defaultDPMinEpsilon)
	maxEps := envFloat("MOHAWK_DP_MAX_EPSILON", defaultDPMaxEpsilon)
	if minEps > maxEps {
		minEps, maxEps = maxEps, minEps
	}

	return DPConfig{
		Sigma:         envFloat("MOHAWK_DP_SIGMA", defaultDPSigma),
		Sensitivity:   envFloat("MOHAWK_DP_SENSITIVITY", defaultDPSensitivity),
		TargetEpsilon: defaultDPTargetEpsilon,
		Delta:         envFloat("MOHAWK_DP_DELTA", defaultDPDelta),
		Adaptive:      envBool("MOHAWK_DP_ADAPTIVE_ENABLED", false),
		MinEpsilon:    minEps,
		MaxEpsilon:    maxEps,
	}
}

func envFloat(name string, fallback float64) float64 {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || !(v > 0) || math.IsNaN(v) || math.IsInf(v, 0) {
		return fallback
	}
	return v
}

func envBool(name string, fallback bool) bool {
	raw := strings.TrimSpace(strings.ToLower(os.Getenv(name)))
	if raw == "" {
		return fallback
	}
	switch raw {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}
