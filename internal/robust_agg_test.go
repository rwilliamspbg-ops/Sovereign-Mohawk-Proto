package internal

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"sort"
	"testing"
)

// refTrimmedMean is an independent naive implementation used as the oracle for
// the randomized tests: per coordinate, sort a copy, drop f lowest + f highest,
// average the rest (plain mean when the window is empty).
func refTrimmedMean(updates [][]float64, f int) []float64 {
	n := len(updates)
	dim := len(updates[0])
	out := make([]float64, dim)
	for j := 0; j < dim; j++ {
		col := make([]float64, n)
		for i := 0; i < n; i++ {
			col[i] = updates[i][j]
		}
		sort.Float64s(col)
		if n <= 2*f {
			sum := 0.0
			for _, v := range col {
				sum += v
			}
			out[j] = sum / float64(n)
			continue
		}
		sum := 0.0
		for _, v := range col[f : n-f] {
			sum += v
		}
		out[j] = sum / float64(n-2*f)
	}
	return out
}

// refMedian is the independent naive median oracle (middle value, or the mean
// of the two middle values for even n).
func refMedian(updates [][]float64) []float64 {
	n := len(updates)
	dim := len(updates[0])
	out := make([]float64, dim)
	mid := n / 2
	for j := 0; j < dim; j++ {
		col := make([]float64, n)
		for i := 0; i < n; i++ {
			col[i] = updates[i][j]
		}
		sort.Float64s(col)
		if n%2 == 1 {
			out[j] = col[mid]
			continue
		}
		out[j] = (col[mid-1] + col[mid]) / 2
	}
	return out
}

func nearEqual(a, b []float64, tol float64) error {
	if len(a) != len(b) {
		return fmt.Errorf("length mismatch: got %d want %d", len(a), len(b))
	}
	for j := range a {
		scale := math.Max(1, math.Max(math.Abs(a[j]), math.Abs(b[j])))
		if math.Abs(a[j]-b[j]) > tol*scale {
			return fmt.Errorf("component %d: got %.17g want %.17g (diff %.3g)", j, a[j], b[j], math.Abs(a[j]-b[j]))
		}
	}
	return nil
}

func TestTrimmedMeanKnownValues(t *testing.T) {
	updates := [][]float64{
		{1, 2, 3, 4},
		{2, 4, 6, 8},
		{3, 6, 9, 12},
		{100, 200, 300, 400},
		{-5, -1, 0, 7},
		{0, 0, 0, 0},
	}
	// Per coordinate the sorted values are [-5,0,1,2,3,100], [-1,0,2,4,6,200],
	// [0,0,3,6,9,300], [0,4,7,8,12,400]; dropping the two lowest and two
	// highest leaves [1,2], [2,4], [3,6], [7,8].
	got, err := TrimmedMean(updates, 2)
	if err != nil {
		t.Fatalf("TrimmedMean: %v", err)
	}
	want := []float64{1.5, 3, 4.5, 7.5}
	if err := nearEqual(got, want, 0); err != nil {
		t.Fatalf("TrimmedMean mismatch: %v", err)
	}
}

func TestMedianKnownValues(t *testing.T) {
	updates := [][]float64{
		{1, 2, 3, 4},
		{2, 4, 6, 8},
		{3, 6, 9, 12},
		{100, 200, 300, 400},
		{-5, -1, 0, 7},
	}
	// n=5 (odd): per coordinate the sorted middle values are 2, 4, 6, 8.
	got, err := Median(updates)
	if err != nil {
		t.Fatalf("Median: %v", err)
	}
	want := []float64{2, 4, 6, 8}
	if err := nearEqual(got, want, 0); err != nil {
		t.Fatalf("Median mismatch: %v", err)
	}

	// n=6 (even): average the two middle values (1+2)/2, (2+4)/2, (3+6)/2,
	// (7+8)/2 for the same columns as TestTrimmedMeanKnownValues.
	even := append(updates, []float64{0, 0, 0, 0})
	gotEven, err := Median(even)
	if err != nil {
		t.Fatalf("Median(even): %v", err)
	}
	wantEven := []float64{1.5, 3, 4.5, 7.5}
	if err := nearEqual(gotEven, wantEven, 0); err != nil {
		t.Fatalf("Median(even) mismatch: %v", err)
	}
}

func TestTrimmedMeanFallsBackToMeanWhenWindowEmpty(t *testing.T) {
	updates := [][]float64{
		{1, -2},
		{3, 4},
		{5, 6},
	}
	mean, err := Mean(updates)
	if err != nil {
		t.Fatalf("Mean: %v", err)
	}
	// n=3: f>=2 is the degenerate window (n <= 2f) and must fall back to the
	// mean; f=1 is NOT degenerate and must trim to the single middle value.
	for _, f := range []int{2, 3} {
		got, err := TrimmedMean(updates, f)
		if err != nil {
			t.Fatalf("TrimmedMean(f=%d): %v", f, err)
		}
		if err := nearEqual(got, mean, 0); err != nil {
			t.Fatalf("TrimmedMean(f=%d) should equal the plain mean when n <= 2f: %v", f, err)
		}
	}
	trimmed, err := TrimmedMean(updates, 1)
	if err != nil {
		t.Fatalf("TrimmedMean(f=1): %v", err)
	}
	if err := nearEqual(trimmed, []float64{3, 4}, 0); err != nil {
		t.Fatalf("TrimmedMean(f=1) with n=3 should be the middle value per coordinate: %v", err)
	}
}

func TestTrimmedMeanFZeroEqualsMean(t *testing.T) {
	updates := make([][]float64, 7)
	for i := range updates {
		updates[i] = []float64{float64(i*3 - 5), float64(i*i - 3), -float64(i) * 100}
	}
	trimmed, err := TrimmedMean(updates, 0)
	if err != nil {
		t.Fatalf("TrimmedMean(f=0): %v", err)
	}
	mean, err := Mean(updates)
	if err != nil {
		t.Fatalf("Mean: %v", err)
	}
	if err := nearEqual(trimmed, mean, 0); err != nil {
		t.Fatalf("TrimmedMean(f=0) should equal Mean: %v", err)
	}
}

func TestSingleUpdate(t *testing.T) {
	one := [][]float64{{1.5, -2.25, 3}}
	trimmed, err := TrimmedMean(one, 0)
	if err != nil {
		t.Fatalf("TrimmedMean: %v", err)
	}
	if err := nearEqual(trimmed, one[0], 0); err != nil {
		t.Fatalf("TrimmedMean single update: %v", err)
	}
	median, err := Median(one)
	if err != nil {
		t.Fatalf("Median: %v", err)
	}
	if err := nearEqual(median, one[0], 0); err != nil {
		t.Fatalf("Median single update: %v", err)
	}
}

func TestRobustAggregationsRejectInvalidInputs(t *testing.T) {
	valid := [][]float64{{1, 2}, {3, 4}}
	cases := []struct {
		name    string
		updates [][]float64
		f       int
	}{
		{"empty", nil, 0},
		{"empty-updates", [][]float64{}, 0},
		{"ragged", [][]float64{{1, 2}, {3}}, 0},
		{"zero-dimension", [][]float64{{}, {}}, 0},
		{"nan", [][]float64{{1, math.NaN()}, {3, 4}}, 0},
		{"positive-inf", [][]float64{{1, math.Inf(1)}, {3, 4}}, 0},
		{"negative-inf", [][]float64{{1, math.Inf(-1)}, {3, 4}}, 0},
	}
	for _, tc := range cases {
		if got, err := TrimmedMean(tc.updates, tc.f); err == nil {
			t.Errorf("TrimmedMean(%s): expected an error, got %v", tc.name, got)
		}
		if got, err := Median(tc.updates); err == nil {
			t.Errorf("Median(%s): expected an error, got %v", tc.name, got)
		}
		if got, err := Mean(tc.updates); err == nil {
			t.Errorf("Mean(%s): expected an error, got %v", tc.name, got)
		}
	}
	if got, err := TrimmedMean(valid, -1); err == nil {
		t.Errorf("TrimmedMean(f=-1): expected an error, got %v", got)
	}
}

func TestMeanHandlesOverflowingSum(t *testing.T) {
	// The naive sum overflows float64, but the true mean (1e308) is finite.
	updates := [][]float64{{1e308, 0}, {1e308, 0}}
	got, err := Mean(updates)
	if err != nil {
		t.Fatalf("Mean: %v", err)
	}
	want := []float64{1e308, 0}
	if err := nearEqual(got, want, 0); err != nil {
		t.Fatalf("Mean overflow path mismatch: %v", err)
	}
}

func TestRobustAggregationsMatchReference(t *testing.T) {
	rng := rand.New(rand.NewSource(20261221))
	for trial := 0; trial < 300; trial++ {
		n := 1 + rng.Intn(40)
		dim := 1 + rng.Intn(8)
		updates := make([][]float64, n)
		for i := range updates {
			updates[i] = make([]float64, dim)
			for j := range updates[i] {
				// Occasional large magnitudes exercise non-trivial sums without
				// risking overflow in the reference itself.
				if rng.Intn(20) == 0 {
					updates[i][j] = float64(rng.Intn(1001)+1000) * 1e150
				} else {
					updates[i][j] = rng.NormFloat64() * math.Pow(10, float64(rng.Intn(6)-3))
				}
			}
		}
		f := rng.Intn(minInt(4, (n-1)/2) + 1)

		gotTrimmed, err := TrimmedMean(updates, f)
		if err != nil {
			t.Fatalf("trial %d: TrimmedMean: %v", trial, err)
		}
		if err := nearEqual(gotTrimmed, refTrimmedMean(updates, f), 1e-12); err != nil {
			t.Fatalf("trial %d (n=%d dim=%d f=%d): TrimmedMean mismatch: %v", trial, n, dim, f, err)
		}

		gotMedian, err := Median(updates)
		if err != nil {
			t.Fatalf("trial %d: Median: %v", trial, err)
		}
		if err := nearEqual(gotMedian, refMedian(updates), 1e-12); err != nil {
			t.Fatalf("trial %d (n=%d dim=%d): Median mismatch: %v", trial, n, dim, err)
		}
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func FuzzRobustAggregations(f *testing.F) {
	f.Add([]byte(`{"updates":[[1,2],[3,4]],"f":1}`))
	f.Add([]byte(`{"updates":[],"f":0}`))
	f.Add([]byte(`{"updates":[[1]],"f":0}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		var req struct {
			Updates [][]float64 `json:"updates"`
			F       int         `json:"f"`
		}
		if err := json.Unmarshal(data, &req); err != nil {
			return
		}
		check := func(name string, got []float64, err error) {
			t.Helper()
			if err != nil {
				return
			}
			if len(req.Updates) == 0 || len(req.Updates[0]) == 0 {
				t.Fatalf("%s: success on an empty matrix", name)
			}
			if len(got) != len(req.Updates[0]) {
				t.Fatalf("%s: got %d components, want %d", name, len(got), len(req.Updates[0]))
			}
			for j, v := range got {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Fatalf("%s: component %d is non-finite (%v) for finite input", name, j, v)
				}
			}
		}
		gotTrimmed, errTrimmed := TrimmedMean(req.Updates, req.F)
		check("TrimmedMean", gotTrimmed, errTrimmed)
		gotMedian, errMedian := Median(req.Updates)
		check("Median", gotMedian, errMedian)
	})
}

func robustTestLiveBatch(bias float64, seed int64) [][]float64 {
	// Six honest gradients uniform in [0,2) and two Byzantine gradients at
	// 1+bias with small jitter. The live honest cloud is broad, so the robust
	// filter keeps the coherent low-bias Byzantine vectors (contributing their
	// 2/8 weight) while still dropping separated Byzantine vectors; the test
	// averages the aggregate over many seeds against the true center 1.
	rng := rand.New(rand.NewSource(seed))
	batch := make([][]float64, 8)
	for i := 0; i < 6; i++ {
		v := make([]float64, 128)
		for j := range v {
			v[j] = rng.Float64() * 2
		}
		batch[i] = v
	}
	for i := 0; i < 2; i++ {
		v := make([]float64, 128)
		for j := range v {
			v[j] = 1 + bias + (rng.Float64()-0.5)*0.02
		}
		batch[6+i] = v
	}
	return batch
}

func robustTestMean(updates [][]float64) []float64 {
	dim := len(updates[0])
	out := make([]float64, dim)
	for _, g := range updates {
		for j := range g {
			out[j] += g[j]
		}
	}
	for j := range out {
		out[j] /= float64(len(updates))
	}
	return out
}

func robustTestMaxAbs(a, b []float64) float64 {
	m := 0.0
	for i := range a {
		if d := math.Abs(a[i] - b[i]); d > m {
			m = d
		}
	}
	return m
}

func TestRobustAggregateDropsGrossOutliers(t *testing.T) {
	updates := make([][]float64, 8)
	for i := 0; i < 6; i++ {
		v := make([]float64, 8)
		for j := range v {
			v[j] = float64(i*8+j) / 100
		}
		updates[i] = v
	}
	for i := 0; i < 2; i++ {
		v := make([]float64, 8)
		for j := range v {
			v[j] = 1e6 + float64(i)
		}
		updates[6+i] = v
	}
	agg, kept, err := RobustAggregate(updates, 2)
	if err != nil {
		t.Fatalf("RobustAggregate: %v", err)
	}
	if len(kept) != 6 {
		t.Fatalf("kept = %v, want 6 honest updates", kept)
	}
	for _, idx := range kept {
		if idx < 0 || idx > 5 {
			t.Fatalf("kept includes Byzantine index %d: %v", idx, kept)
		}
	}
	want := robustTestMean(updates[:6])
	if got := robustTestMaxAbs(agg, want); got > 1e-12 {
		t.Fatalf("aggregate = %v, want honest mean %v (max diff %g)", agg, want, got)
	}
}

func TestRobustAggregateLowBiasBounded(t *testing.T) {
	cases := []struct {
		bias float64
	}{
		{bias: 0.01},
		{bias: 0.05},
	}
	const seeds = 2000
	for _, tc := range cases {
		tc := tc
		t.Run(fmt.Sprintf("bias_%.2f", tc.bias), func(t *testing.T) {
			var sum []float64
			for j := 0; j < 128; j++ {
				sum = append(sum, 0)
			}
			seedRng := rand.New(rand.NewSource(0x5EED))
			for s := 0; s < seeds; s++ {
				batch := robustTestLiveBatch(tc.bias, seedRng.Int63())
				agg, _, err := RobustAggregate(batch, 2)
				if err != nil {
					t.Fatalf("RobustAggregate: %v", err)
				}
				for j := range sum {
					sum[j] += agg[j] - 1
				}
			}
			maxBias := 0.0
			for j := range sum {
				if d := math.Abs(sum[j] / float64(seeds)); d > maxBias {
					maxBias = d
				}
			}
			wantBound := 2.0/8.0*tc.bias + 0.01
			if maxBias > wantBound {
				t.Fatalf("mean aggregate bias over %d seeds = %.6f, want <= %.6f (2/8*bias + tolerance)", seeds, maxBias, wantBound)
			}
		})
	}
}

func TestRobustAggregateDropsSeparatedBias(t *testing.T) {
	const seeds = 500
	for s := 0; s < seeds; s++ {
		batch := robustTestLiveBatch(2.0, int64(s)*1000003+3)
		agg, kept, err := RobustAggregate(batch, 2)
		if err != nil {
			t.Fatalf("seed %d: RobustAggregate: %v", s, err)
		}
		for _, idx := range kept {
			if idx >= 6 {
				t.Fatalf("seed %d: kept Byzantine index %d in %v", s, idx, kept)
			}
		}
		want := robustTestMean(batch[:6])
		if got := robustTestMaxAbs(agg, want); got > 1e-12 {
			t.Fatalf("seed %d: aggregate = %v, want honest mean %v (max diff %g)", s, agg, want, got)
		}
	}
}

func TestRobustAggregateKeepsIdenticalGradients(t *testing.T) {
	updates := make([][]float64, 8)
	for i := range updates {
		updates[i] = []float64{1, 2, 3}
	}
	agg, kept, err := RobustAggregate(updates, 2)
	if err != nil {
		t.Fatalf("RobustAggregate: %v", err)
	}
	if len(kept) != 8 {
		t.Fatalf("kept = %v, want all 8 identical updates", kept)
	}
	want := []float64{1, 2, 3}
	if got := robustTestMaxAbs(agg, want); got > 1e-12 {
		t.Fatalf("aggregate = %v, want %v", agg, want)
	}
}

func TestRobustAggregateRejectsInvalidInputs(t *testing.T) {
	cases := []struct {
		name    string
		updates [][]float64
		f       int
	}{
		{"empty", nil, 0},
		{"ragged", [][]float64{{1, 2}, {3}}, 0},
		{"nan", [][]float64{{1, math.NaN()}, {3, 4}}, 0},
		{"inf", [][]float64{{1, math.Inf(1)}, {3, 4}}, 0},
		{"f-ge-n", [][]float64{{1}, {2}}, 2},
	}
	for _, tc := range cases {
		if _, _, err := RobustAggregate(tc.updates, tc.f); err == nil {
			t.Errorf("%s: expected an error", tc.name)
		}
	}
}
