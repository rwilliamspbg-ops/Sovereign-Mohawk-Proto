package internal

import (
	"math"
	"sort"
	"testing"
)

// testKrumScore mirrors the Go Multi-Krum score: the sum of the smallest
// n-f-2 squared distances from the candidate. It is a test oracle for the
// adversarial-clustering row (42), whose Lean theorem is model-level and whose
// Go-facing content is not machine-checked by the runtime.
func testKrumScore(updates [][]float64, idx, neighbors int) float64 {
	dists := make([]float64, 0, len(updates)-1)
	for j := range updates {
		if j == idx {
			continue
		}
		dists = append(dists, squaredL2(updates[idx], updates[j]))
	}
	sort.Float64s(dists)
	if neighbors > len(dists) {
		neighbors = len(dists)
	}
	sum := 0.0
	for _, d := range dists[:neighbors] {
		sum += d
	}
	return sum
}

// TestKrumAdversarialSeparationNegativeControl is the matrix row 42 negative
// control: n=5, f=1, H={0,1,2,3}, Far={4}, r=0, D=1, all gradients equal.
// Every Krum score is 0, so the separated Far candidate is tied for the
// minimum; dropping the separation hypothesis lets a Far candidate win. This
// pins why the separation hypothesis is load-bearing.
func TestKrumAdversarialSeparationNegativeControl(t *testing.T) {
	updates := [][]float64{
		{0, 0},
		{0, 0},
		{0, 0},
		{0, 0},
		{0, 0}, // Far candidate, not separated
	}
	const f = 1
	neighbors := len(updates) - f - 2
	if neighbors != 2 {
		t.Fatalf("neighbors = %d, want 2", neighbors)
	}
	scores := make([]float64, len(updates))
	for i := range updates {
		scores[i] = testKrumScore(updates, i, neighbors)
	}
	for i, s := range scores {
		if s != 0 {
			t.Errorf("score[%d] = %v, want 0 for the all-equal negative control", i, s)
		}
	}
	min := math.Inf(1)
	for _, s := range scores {
		if s < min {
			min = s
		}
	}
	if scores[4] != min {
		t.Fatalf("Far candidate score = %v, minimum = %v; the negative control must let a tied Far candidate be a minimizer", scores[4], min)
	}
}

// TestKrumAdversarialSeparationPositive pins the positive direction of row 42:
// with a genuinely separated Far candidate (honest cluster at 0, Far at 100,
// n=6, f=1), the Far score is strictly above every honest score and the
// minimizer is honest, not Far. The separation hypothesis is what rules the
// Far candidate out.
func TestKrumAdversarialSeparationPositive(t *testing.T) {
	updates := [][]float64{
		{0, 0},
		{0, 0},
		{0, 0},
		{0, 0},
		{0, 0},
		{100, 100}, // Far, separated by D=100
	}
	const f = 1
	neighbors := len(updates) - f - 2
	if neighbors != 3 {
		t.Fatalf("neighbors = %d, want 3", neighbors)
	}
	scores := make([]float64, len(updates))
	for i := range updates {
		scores[i] = testKrumScore(updates, i, neighbors)
	}
	for i := 0; i < 5; i++ {
		if scores[i] != 0 {
			t.Errorf("honest score[%d] = %v, want 0", i, scores[i])
		}
	}
	if !(scores[5] > scores[0]) {
		t.Fatalf("Far score = %v, honest score = %v; the separated Far candidate must not minimize", scores[5], scores[0])
	}
	min := math.Inf(1)
	for _, s := range scores {
		if s < min {
			min = s
		}
	}
	if scores[5] == min {
		t.Fatalf("separated Far candidate is a minimizer; separation must exclude it")
	}
	for i := 0; i < 5; i++ {
		if scores[i] == min {
			return // an honest candidate minimizes; acceptable
		}
	}
	t.Fatalf("no honest candidate minimizes; the separated Far candidate must be excluded")
}
