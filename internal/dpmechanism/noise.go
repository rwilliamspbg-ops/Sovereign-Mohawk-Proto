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
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"math"
)

// GaussianNoise returns n independent samples from N(0, stddev^2). It uses
// the Box-Muller transform, consuming two uniforms per pair and emitting both
// normals; the final unused normal is discarded for odd n.
//
// rng must be cryptographically secure in production. A nil reader selects
// crypto/rand. Readers backed by math/rand or other deterministic sources are
// accepted for tests only; using one in a deployed mechanism would destroy
// the privacy guarantee.
func GaussianNoise(n int, stddev float64, rng io.Reader) ([]float64, error) {
	if n < 0 {
		return nil, fmt.Errorf("dpmechanism: sample count must be non-negative, got %d", n)
	}
	if math.IsNaN(stddev) || math.IsInf(stddev, 0) || stddev <= 0 {
		return nil, fmt.Errorf("dpmechanism: stddev must be finite and positive, got %g", stddev)
	}
	if rng == nil {
		rng = rand.Reader
	}

	noise := make([]float64, n)
	for i := 0; i < n; {
		u1, err := unitOpenInterval(rng)
		if err != nil {
			return nil, fmt.Errorf("dpmechanism: read Gaussian randomness: %w", err)
		}
		u2, err := unitOpenInterval(rng)
		if err != nil {
			return nil, fmt.Errorf("dpmechanism: read Gaussian randomness: %w", err)
		}

		// Box-Muller: R = sqrt(-2 ln U1), Theta = 2*pi*U2.
		radius := math.Sqrt(-2 * math.Log(u1))
		theta := 2 * math.Pi * u2
		noise[i] = stddev * radius * math.Cos(theta)
		i++
		if i < n {
			noise[i] = stddev * radius * math.Sin(theta)
			i++
		}
	}
	return noise, nil
}

// unitOpenInterval returns a uniform float in (0,1] from eight random bytes.
// Mapping [0,1) to (0,1] keeps log(u) finite for the Box-Muller transform.
func unitOpenInterval(rng io.Reader) (float64, error) {
	var buf [8]byte
	if _, err := io.ReadFull(rng, buf[:]); err != nil {
		return 0, err
	}
	u := float64(binary.BigEndian.Uint64(buf[:])) / 18446744073709551616.0 // 2^64
	return 1 - u, nil
}
