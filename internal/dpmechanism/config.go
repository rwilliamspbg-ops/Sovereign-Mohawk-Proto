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
	"io"
	"math"

	cryptorand "crypto/rand"
)

// Adjacency describes the neighboring relation used to derive the L2
// sensitivity of a clipped update.
type Adjacency string

const (
	// AdjacencyReplaceOne models neighboring datasets that differ by
	// replacing one record (or one client's update) with another. Two
	// clipped updates each have norm at most ClipNorm, so their difference
	// has norm at most 2*ClipNorm.
	AdjacencyReplaceOne Adjacency = "replace-one"

	// AdjacencyAddRemove models neighboring datasets that differ by adding
	// or removing one record (or one client's update). The clipped update
	// changes by at most ClipNorm.
	AdjacencyAddRemove Adjacency = "add-remove"
)

// Config is the immutable configuration of a Mechanism.
//
// The mechanism clips each released update to ClipNorm and adds independent
// Gaussian noise with absolute standard deviation NoiseMultiplier*Sensitivity.
// Sensitivity is the L2 sensitivity of the released query. If Sensitivity is
// zero, it is derived from ClipNorm and Adjacency: 2*ClipNorm for replace-one
// and ClipNorm for add-remove. Integrators that release an average over n
// clients, or use a different clipping/aggregation rule, must set Sensitivity
// to the exact L2 sensitivity of that query; they remain responsible for
// its correctness.
type Config struct {
	// Dim is the length of every gradient vector handled by this mechanism.
	// A mismatch is rejected by Step rather than silently producing a
	// malformed update.
	Dim int

	// ClipNorm is the per-update L2 clipping bound C. Every released
	// clipped update has Euclidean norm at most ClipNorm.
	ClipNorm float64

	// NoiseMultiplier is the Gaussian noise multiplier sigma in
	// epsilon(alpha) = alpha/(2*sigma^2). The absolute noise standard
	// deviation added to each coordinate is NoiseMultiplier*Sensitivity.
	NoiseMultiplier float64

	// Rate is the Poisson subsampling rate. Zero selects 1.0 (no
	// subsampling). Values in (0,1] enable the sampled Gaussian RDP.
	Rate float64

	// Adjacency selects the sensitivity derivation. The zero value is
	// AdjacencyReplaceOne.
	Adjacency Adjacency

	// Sensitivity optionally overrides the derived L2 sensitivity. When
	// zero, the sensitivity is derived from ClipNorm and Adjacency.
	Sensitivity float64

	// MaxEpsilon is the total (epsilon, delta) privacy budget. A step is
	// rejected when accounting for it would exceed MaxEpsilon.
	MaxEpsilon float64

	// Delta is the target delta for the converted (epsilon, delta)
	// guarantee. It must be strictly between 0 and 1.
	Delta float64

	// Alpha is the RDP order used by the accountant. Zero selects the
	// repository default of 10. It must be greater than 1.
	Alpha float64

	// Rand supplies randomness for the Gaussian sampler. It must be
	// cryptographically secure in production; nil selects crypto/rand.
	// Non-cryptographic readers are accepted only so tests can make the
	// sampler deterministic.
	Rand io.Reader
}

// validate checks the configuration without deriving the sensitivity.
func (c Config) validate() error {
	if c.Dim <= 0 {
		return fmt.Errorf("dpmechanism: Dim must be positive, got %d", c.Dim)
	}
	if err := requirePositive("ClipNorm", c.ClipNorm); err != nil {
		return err
	}
	if err := requirePositive("NoiseMultiplier", c.NoiseMultiplier); err != nil {
		return err
	}
	if c.Rate != 0 && (math.IsNaN(c.Rate) || math.IsInf(c.Rate, 0) || c.Rate <= 0 || c.Rate > 1) {
		return fmt.Errorf("dpmechanism: Rate must be in (0,1] or 0, got %g", c.Rate)
	}
	if c.Sensitivity != 0 && !isPositiveFinite(c.Sensitivity) {
		return fmt.Errorf("dpmechanism: Sensitivity must be positive and finite when set, got %g", c.Sensitivity)
	}
	if err := requirePositive("MaxEpsilon", c.MaxEpsilon); err != nil {
		return err
	}
	if math.IsNaN(c.Delta) || math.IsInf(c.Delta, 0) || c.Delta <= 0 || c.Delta >= 1 {
		return fmt.Errorf("dpmechanism: Delta must be strictly between 0 and 1, got %g", c.Delta)
	}
	if c.Alpha != 0 && (!isPositiveFinite(c.Alpha) || c.Alpha <= 1) {
		return fmt.Errorf("dpmechanism: Alpha must be greater than 1 when set, got %g", c.Alpha)
	}
	switch c.Adjacency {
	case "", AdjacencyReplaceOne, AdjacencyAddRemove:
	default:
		return fmt.Errorf("dpmechanism: unknown Adjacency %q", c.Adjacency)
	}
	return nil
}

// normalizedAdjacency returns the effective adjacency, defaulting the zero
// value to AdjacencyReplaceOne.
func (c Config) normalizedAdjacency() (Adjacency, error) {
	switch c.Adjacency {
	case "", AdjacencyReplaceOne:
		return AdjacencyReplaceOne, nil
	case AdjacencyAddRemove:
		return AdjacencyAddRemove, nil
	default:
		return "", fmt.Errorf("dpmechanism: unknown Adjacency %q", c.Adjacency)
	}
}

// effectiveSensitivity returns the L2 sensitivity of one released update.
// Replace-one uses 2*ClipNorm because two clipped updates can differ by two
// full clipping radii; add-remove uses ClipNorm because only one update is
// present in the symmetric difference.
func (c Config) effectiveSensitivity(adj Adjacency) (float64, error) {
	if c.Sensitivity != 0 {
		return c.Sensitivity, nil
	}
	switch adj {
	case AdjacencyAddRemove:
		return c.ClipNorm, nil
	case AdjacencyReplaceOne:
		return 2 * c.ClipNorm, nil
	default:
		return 0, fmt.Errorf("dpmechanism: unknown Adjacency %q", adj)
	}
}

// requirePositive reports an error unless v is finite and strictly positive.
func requirePositive(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return fmt.Errorf("dpmechanism: %s must be finite and positive, got %g", name, v)
	}
	return nil
}

func isPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// newReader returns cfg.Rand, defaulting to crypto/rand when nil.
func newReader(r io.Reader) io.Reader {
	if r == nil {
		return cryptorand.Reader
	}
	return r
}
