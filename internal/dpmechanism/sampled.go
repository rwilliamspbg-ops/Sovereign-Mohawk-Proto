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

package dpmechanism

import (
	"fmt"
	"math"
)

// SampledGaussian is the Gaussian mechanism composed with Poisson
// subsampling at rate Rate. The exact RDP is used for integer alpha >= 2;
// for non-integer alpha it uses the unamplified Gaussian RDP, which is a
// valid (loose) upper bound because subsampling cannot increase RDP.
type SampledGaussian struct {
	Gaussian
	Rate float64
}

// NewSampledGaussian validates a Gaussian mechanism and a Poisson
// subsampling rate in (0,1].
func NewSampledGaussian(sensitivity, sigma, delta, rate float64) (*SampledGaussian, error) {
	g, err := NewGaussian(sensitivity, sigma, delta)
	if err != nil {
		return nil, err
	}
	if math.IsNaN(rate) || math.IsInf(rate, 0) || rate <= 0 || rate > 1 {
		return nil, fmt.Errorf("dpmechanism: rate must be in (0,1], got %g", rate)
	}
	return &SampledGaussian{Gaussian: *g, Rate: rate}, nil
}

// RDP returns the RDP of the sampled Gaussian mechanism. For integer alpha
// >= 2 it uses the exact Mironov et al. formula; otherwise it uses the
// unamplified Gaussian RDP as a conservative upper bound.
func (s *SampledGaussian) RDP(alpha float64) (float64, error) {
	if s.Rate == 1 {
		return s.Gaussian.RDP(alpha)
	}
	if alpha == math.Floor(alpha) && alpha >= 2 && alpha <= 1024 {
		return sampledGaussianRDP(int(alpha), s.Rate, s.Sigma/s.Sensitivity)
	}
	return s.Gaussian.RDP(alpha)
}

// sampledGaussianRDP computes the exact RDP of the Poisson-sampled Gaussian
// mechanism for integer alpha >= 2 (Mironov et al., Rényi Differential
// Privacy of the Sampled Gaussian Mechanism, 2019). sigmaMultiplier is
// Sigma/Sensitivity, the noise scale in units of sensitivity.
func sampledGaussianRDP(alpha int, rate, sigmaMultiplier float64) (float64, error) {
	if alpha < 2 {
		return 0, fmt.Errorf("dpmechanism: alpha must be >= 2 for the sampled Gaussian formula, got %d", alpha)
	}
	if !(rate > 0) || rate > 1 {
		return 0, fmt.Errorf("dpmechanism: rate must be in (0,1], got %g", rate)
	}
	if !(sigmaMultiplier > 0) {
		return 0, fmt.Errorf("dpmechanism: sigma must be positive, got %g", sigmaMultiplier)
	}

	logQ := math.Log(rate)
	logOneMinusQ := math.Log1p(-rate)
	logTerms := make([]float64, alpha+1)
	maxLog := math.Inf(-1)
	for k := 0; k <= alpha; k++ {
		logBinom := lgammaFloat(float64(alpha)+1) -
			lgammaFloat(float64(k)+1) -
			lgammaFloat(float64(alpha-k)+1)
		logTerm := logBinom + float64(alpha-k)*logOneMinusQ + float64(k)*logQ
		if k >= 2 {
			logTerm += float64(k*(k-1)) / (2 * sigmaMultiplier * sigmaMultiplier)
		}
		logTerms[k] = logTerm
		if logTerm > maxLog {
			maxLog = logTerm
		}
	}
	if math.IsInf(maxLog, 0) {
		return math.Inf(1), nil
	}
	sum := 0.0
	for _, term := range logTerms {
		sum += math.Exp(term - maxLog)
	}
	logSum := maxLog + math.Log(sum)
	rdp := logSum / float64(alpha-1)
	if math.IsInf(rdp, 0) || math.IsNaN(rdp) || rdp < 0 {
		return 0, fmt.Errorf("dpmechanism: sampled Gaussian RDP is not finite and non-negative: %g", rdp)
	}
	return rdp, nil
}

func lgammaFloat(x float64) float64 {
	l, _ := math.Lgamma(x)
	return l
}
