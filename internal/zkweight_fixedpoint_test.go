package internal

import (
	"math"
	"math/big"
	"testing"
)

// The representable real-valued range of EncodeFixedPoint is the OPEN interval
// |v| < 2^31. Scaling by 2^32 maps 2^31 to exactly 2^63, which is not a
// representable int64 component (the circuit range-checks components to
// -2^63 <= c < 2^63), and int64(2^63) overflows to math.MinInt64. So both
// +2^31 and -2^31 must be rejected with an error.
//
// The largest accepted |v| is the largest float64 strictly below 2^31, namely
// 2^31 - 2^-21; its scaled value 2^63 - 2^11 still fits in an int64.
func TestEncodeFixedPointBoundary(t *testing.T) {
	const limit = float64(1 << 31) // 2^31, exactly representable in float64

	t.Run("boundary is rejected", func(t *testing.T) {
		for _, v := range []float64{limit, -limit} {
			got, err := EncodeFixedPoint(v)
			if err == nil {
				t.Fatalf("EncodeFixedPoint(%v) = %v, want error (|v| must be < 2^31)", v, got)
			}
		}
	})

	t.Run("beyond boundary is rejected", func(t *testing.T) {
		for _, v := range []float64{
			math.Nextafter(limit, math.Inf(1)),
			math.Nextafter(-limit, math.Inf(-1)),
			limit + 0.5,
			-limit - 0.5,
			1e18, -1e18, 1e300, -1e300,
		} {
			if got, err := EncodeFixedPoint(v); err == nil {
				t.Fatalf("EncodeFixedPoint(%v) = %v, want error", v, got)
			}
		}
	})

	t.Run("largest accepted value below 2^31 round-trips", func(t *testing.T) {
		// The ulp just below 2^31 is 2^-22, so the largest float64 strictly
		// below 2^31 is 2^31 - 2^-22.
		v := math.Nextafter(limit, 0)
		got, err := EncodeFixedPoint(v)
		if err != nil {
			t.Fatalf("EncodeFixedPoint(%v) error = %v, want success", v, err)
		}
		// (2^31 - 2^-22) * 2^32 = 2^63 - 2^10, exactly representable as int64.
		want := new(big.Int).Sub(big.NewInt(0).Lsh(big.NewInt(1), 63), big.NewInt(1<<10))
		if got.Cmp(want) != 0 {
			t.Fatalf("EncodeFixedPoint(%v) = %v, want %v", v, got, want)
		}
	})

	t.Run("in-range values are unchanged", func(t *testing.T) {
		const scale = int64(1) << WeightFixedPointShift // 2^32
		cases := []struct {
			name string
			v    float64
			want int64
		}{
			{"zero", 0, 0},
			{"negative zero", math.Copysign(0, -1), 0},
			{"half", 0.5, scale / 2},
			{"negative half", -0.5, -(scale / 2)},
			{"one", 1.0, scale},
			{"negative one", -1.0, -scale},
			{"small fraction", 1e-9, 4},
			{"negative small fraction", -1e-9, -4},
			{"two", 2.0, 2 * scale},
			{"negative two", -2.0, -2 * scale},
			{"max int32", 2147483647.0, 2147483647 * scale},
			{"negative max int32", -2147483647.0, -2147483647 * scale},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				got, err := EncodeFixedPoint(c.v)
				if err != nil {
					t.Fatalf("EncodeFixedPoint(%v) error = %v, want success", c.v, err)
				}
				if got.Cmp(big.NewInt(c.want)) != 0 {
					t.Fatalf("EncodeFixedPoint(%v) = %v, want %d", c.v, got, c.want)
				}
			})
		}
	})

	t.Run("non-finite values are rejected", func(t *testing.T) {
		for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
			if got, err := EncodeFixedPoint(v); err == nil {
				t.Fatalf("EncodeFixedPoint(%v) = %v, want error", v, got)
			}
		}
	})
}
