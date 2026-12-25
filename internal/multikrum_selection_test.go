package internal

import (
	"testing"
)

// TestMultiKrumSelectionCountsAndByzantineFiltering pins the live orchestrator's
// m semantics: m is the number of selected gradients, not a Byzantine count.
// The old 2026-12-25 multihost run used m=2 with 8 agents and therefore selected
// only 2 of 8 gradients every round; these cases make that failure mode explicit
// and show that m=n-f (6 for n=8, f=2) is the exact-f configuration.
//
// This is a synthetic clear-outlier unit test, not a Byzantine-safety proof:
// Multi-Krum's guarantee depends on the gradient distribution and the f bound.
func TestMultiKrumSelectionCountsAndByzantineFiltering(t *testing.T) {
	honest := make([][]float64, 6)
	for i := range honest {
		honest[i] = []float64{
			0.10 + float64(i)*0.01,
			0.20 + float64(i)*0.02,
			0.30 + float64(i)*0.03,
		}
	}
	byzantine := [][]float64{
		{1e6, 0, 0},
		{0, 1e6, 0},
	}
	updates := append(append([][]float64{}, honest...), byzantine...)
	honestIdx := map[int]bool{0: true, 1: true, 2: true, 3: true, 4: true, 5: true}

	contains := func(xs []int, want int) bool {
		for _, x := range xs {
			if x == want {
				return true
			}
		}
		return false
	}

	cases := []struct {
		name            string
		m               int
		wantSelected    int
		wantFiltered    int
		wantByzFiltered bool
		wantExactHonest bool
	}{
		{name: "m2_underselects", m: 2, wantSelected: 2, wantFiltered: 6, wantByzFiltered: true},
		{name: "m4_filters_byz_and_two_honest", m: 4, wantSelected: 4, wantFiltered: 4, wantByzFiltered: true},
		{name: "m6_exact_f_selects_all_honest", m: 6, wantSelected: 6, wantFiltered: 2, wantByzFiltered: true, wantExactHonest: true},
		{name: "m8_is_capped_to_n_minus_f", m: 8, wantSelected: 6, wantFiltered: 2, wantByzFiltered: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, selected, _, err := MultiKrumAggregate(updates, 2, tc.m)
			if err != nil {
				t.Fatalf("MultiKrumAggregate(f=2,m=%d) error = %v", tc.m, err)
			}
			if len(selected) != tc.wantSelected {
				t.Fatalf("selected = %v (len %d), want %d", selected, len(selected), tc.wantSelected)
			}
			if got := len(updates) - len(selected); got != tc.wantFiltered {
				t.Fatalf("filtered = %d, want %d", got, tc.wantFiltered)
			}
			for _, idx := range selected {
				if !honestIdx[idx] {
					t.Fatalf("selected Byzantine index %d; selected=%v", idx, selected)
				}
			}
			if tc.wantByzFiltered {
				for _, idx := range []int{6, 7} {
					if contains(selected, idx) {
						t.Fatalf("Byzantine index %d was selected; selected=%v", idx, selected)
					}
				}
			}
			if tc.wantExactHonest {
				seen := make(map[int]bool, len(selected))
				for _, idx := range selected {
					seen[idx] = true
				}
				for i := 0; i < 6; i++ {
					if !seen[i] {
						t.Fatalf("exact-f selected = %v, want all six honest {0,1,2,3,4,5}", selected)
					}
				}
			}
		})
	}
}

// TestMultiKrumCleanEightHonestM6 checks the no-Byzantine baseline: with 8 honest
// gradients and m=6, Multi-Krum selects 6 honest gradients and filters 2 honest
// gradients. That is expected under the n-f cap, but it is not "all 8 were used".
func TestMultiKrumCleanEightHonestM6(t *testing.T) {
	updates := make([][]float64, 8)
	for i := range updates {
		updates[i] = []float64{
			0.10 + float64(i)*0.01,
			0.20 + float64(i)*0.02,
			0.30 + float64(i)*0.03,
		}
	}
	_, selected, _, err := MultiKrumAggregate(updates, 2, 6)
	if err != nil {
		t.Fatalf("MultiKrumAggregate(f=2,m=6) error = %v", err)
	}
	if len(selected) != 6 {
		t.Fatalf("selected = %v (len %d), want 6", selected, len(selected))
	}
	if got := len(updates) - len(selected); got != 2 {
		t.Fatalf("filtered = %d, want 2", got)
	}
	for _, idx := range selected {
		if idx < 0 || idx >= len(updates) {
			t.Fatalf("selected index %d out of range", idx)
		}
	}
}
