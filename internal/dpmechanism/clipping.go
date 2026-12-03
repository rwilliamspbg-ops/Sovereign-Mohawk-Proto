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

// GradientNorm returns the Euclidean norm of v using a scaling trick so that
// very large or very small components do not overflow or underflow the
// sum of squares. It returns 0 for an empty slice.
func GradientNorm(v []float64) float64 {
	max := 0.0
	for _, x := range v {
		a := math.Abs(x)
		if a > max {
			max = a
		}
	}
	if max == 0 {
		return 0
	}
	var sumSq float64
	for _, x := range v {
		y := x / max
		sumSq += y * y
	}
	return max * math.Sqrt(sumSq)
}

// ClipVector returns a copy of v scaled to have Euclidean norm at most
// clipNorm. It returns the original norm and whether clipping occurred.
//
// The returned slice is always newly allocated, so the caller may retain or
// mutate it without affecting v. An error is returned if clipNorm is not
// positive and finite or if v contains a non-finite value: clipping a NaN or
// Inf vector would produce a silently meaningless update.
func ClipVector(v []float64, clipNorm float64) ([]float64, float64, bool, error) {
	if math.IsNaN(clipNorm) || math.IsInf(clipNorm, 0) || clipNorm <= 0 {
		return nil, 0, false, fmt.Errorf("dpmechanism: clip norm must be finite and positive, got %g", clipNorm)
	}

	norm := GradientNorm(v)
	if math.IsNaN(norm) || math.IsInf(norm, 0) {
		return nil, 0, false, fmt.Errorf("dpmechanism: gradient norm is not finite (%g)", norm)
	}

	clipped := make([]float64, len(v))
	if norm <= clipNorm {
		copy(clipped, v)
		return clipped, norm, false, nil
	}

	scale := clipNorm / norm
	for i, x := range v {
		clipped[i] = x * scale
	}
	return clipped, norm, true, nil
}
