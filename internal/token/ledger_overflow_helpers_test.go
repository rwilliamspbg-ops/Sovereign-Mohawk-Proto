package token

import "testing"

// TestCheckedAddInt64Boundary pins the pure adder at both ends of int64: the
// largest representable sum succeeds, the first sum past it is rejected, and a
// rejection never returns a wrapped value. These cases are exhaustive around
// the edges and include the 9e18 magnitudes the ledger's near-max tests use.
func TestCheckedAddInt64Boundary(t *testing.T) {
	tests := []struct {
		name string
		a, b int64
		want int64
		ok   bool
	}{
		{"max_plus_zero", maxInt64, 0, maxInt64, true},
		{"max_plus_one", maxInt64, 1, 0, false},
		{"max_plus_max", maxInt64, maxInt64, 0, false},
		{"max_plus_minus_one", maxInt64, -1, maxInt64 - 1, true},
		{"max_minus_one_plus_one", maxInt64 - 1, 1, maxInt64, true},
		{"min_plus_zero", minInt64, 0, minInt64, true},
		{"min_plus_minus_one", minInt64, -1, 0, false},
		{"min_plus_minus_max", minInt64, -maxInt64, 0, false},
		{"min_plus_max", minInt64, maxInt64, -1, true},
		{"min_plus_one", minInt64, 1, minInt64 + 1, true},
		{"max_minus_one_plus_max", maxInt64 - 1, maxInt64, 0, false},
		{"large_positive_sum", 5_000_000_000_000_000_000, 4_000_000_000_000_000_000, 9_000_000_000_000_000_000, true},
		{"large_positive_overflow", 5_000_000_000_000_000_000, 5_000_000_000_000_000_000, 0, false},
		{"large_negative_sum", -5_000_000_000_000_000_000, -4_000_000_000_000_000_000, -9_000_000_000_000_000_000, true},
		{"large_negative_overflow", -5_000_000_000_000_000_000, -5_000_000_000_000_000_000, 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := checkedAddInt64(tt.a, tt.b)
			if ok != tt.ok {
				t.Fatalf("checkedAddInt64(%d, %d) ok = %v, want %v", tt.a, tt.b, ok, tt.ok)
			}
			if ok && got != tt.want {
				t.Fatalf("checkedAddInt64(%d, %d) = %d, want %d", tt.a, tt.b, got, tt.want)
			}
			if !ok && got != 0 {
				t.Fatalf("checkedAddInt64(%d, %d) = %d on rejection, want the zero value (no wrapped result)", tt.a, tt.b, got)
			}
		})
	}
}

// TestCheckedSubInt64Boundary is the subtraction counterpart, including the
// MinInt64 underflow and the MaxInt64 - (-1) overflow that a burn or a
// transfer-of-negative-shape could otherwise hit.
func TestCheckedSubInt64Boundary(t *testing.T) {
	tests := []struct {
		name string
		a, b int64
		want int64
		ok   bool
	}{
		{"min_minus_zero", minInt64, 0, minInt64, true},
		{"min_minus_one", minInt64, 1, 0, false},
		{"min_minus_minus_one", minInt64, -1, minInt64 + 1, true},
		{"min_minus_max", minInt64, maxInt64, 0, false},
		{"min_minus_min", minInt64, minInt64, 0, true},
		{"max_minus_zero", maxInt64, 0, maxInt64, true},
		{"max_minus_one", maxInt64, 1, maxInt64 - 1, true},
		{"max_minus_minus_one", maxInt64, -1, 0, false},
		{"max_minus_max", maxInt64, maxInt64, 0, true},
		{"large_subtract", 9_000_000_000_000_000_000, 4_000_000_000_000_000_000, 5_000_000_000_000_000_000, true},
		{"large_negative_subtract", -5_000_000_000_000_000_000, -4_000_000_000_000_000_000, -1_000_000_000_000_000_000, true},
		{"large_negative_subtract_underflow", -5_000_000_000_000_000_000, 5_000_000_000_000_000_000, 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := checkedSubInt64(tt.a, tt.b)
			if ok != tt.ok {
				t.Fatalf("checkedSubInt64(%d, %d) ok = %v, want %v", tt.a, tt.b, ok, tt.ok)
			}
			if ok && got != tt.want {
				t.Fatalf("checkedSubInt64(%d, %d) = %d, want %d", tt.a, tt.b, got, tt.want)
			}
			if !ok && got != 0 {
				t.Fatalf("checkedSubInt64(%d, %d) = %d on rejection, want the zero value (no wrapped result)", tt.a, tt.b, got)
			}
		})
	}
}
