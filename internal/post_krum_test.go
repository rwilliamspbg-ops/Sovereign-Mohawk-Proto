package internal

import (
	"math"
	"testing"
)

func quietBiasBatch() [][]float64 {
	// Six honest updates at ~0 and two quiet Byzantine updates at +0.05. The
	// Krum-selected set contains all ten; the post-stage must reduce the bias
	// without re-ranking the batch.
	rows := make([][]float64, 0, 10)
	for i := 0; i < 6; i++ {
		rows = append(rows, []float64{0.0, 0.0})
	}
	rows = append(rows, []float64{0.05, 0.05})
	rows = append(rows, []float64{0.05, 0.05})
	return rows
}

func TestPostKrumDefaultMeanMatchesMean(t *testing.T) {
	updates := quietBiasBatch()
	got, err := PostKrumAggregate(updates, PostKrumMean, 0)
	if err != nil {
		t.Fatalf("PostKrumAggregate(mean) error = %v", err)
	}
	want, err := Mean(updates)
	if err != nil {
		t.Fatalf("Mean error = %v", err)
	}
	if !equalFloat64Slices(got, want) {
		t.Fatalf("PostKrumAggregate(mean) = %v, want mean %v", got, want)
	}
}

func TestPostKrumMedianRemovesQuietBias(t *testing.T) {
	updates := quietBiasBatch()
	mean, err := PostKrumAggregate(updates, PostKrumMean, 0)
	if err != nil {
		t.Fatalf("mean error = %v", err)
	}
	median, err := PostKrumAggregate(updates, PostKrumMedian, 0)
	if err != nil {
		t.Fatalf("median error = %v", err)
	}
	if got := math.Abs(median[0]); got > 1e-12 {
		t.Fatalf("median[0] = %v, want ~0", got)
	}
	if math.Abs(median[0]) >= math.Abs(mean[0]) {
		t.Fatalf("median bias %v is not below mean bias %v", median[0], mean[0])
	}
}

func TestPostKrumTrimRemovesQuietBias(t *testing.T) {
	updates := quietBiasBatch()
	mean, err := PostKrumAggregate(updates, PostKrumMean, 0)
	if err != nil {
		t.Fatalf("mean error = %v", err)
	}
	trim, err := PostKrumAggregate(updates, PostKrumTrim, 0.1)
	if err != nil {
		t.Fatalf("trim error = %v", err)
	}
	if math.Abs(trim[0]) >= math.Abs(mean[0]) {
		t.Fatalf("trim bias %v is not below mean bias %v (n=%d f=%d)", trim[0], mean[0], len(updates), int(math.Ceil(0.1*float64(len(updates)))))
	}
}

func TestPostKrumTrimFractionZeroIsMean(t *testing.T) {
	updates := quietBiasBatch()
	trim, err := PostKrumAggregate(updates, PostKrumTrim, 0)
	if err != nil {
		t.Fatalf("trim(0) error = %v", err)
	}
	mean, err := Mean(updates)
	if err != nil {
		t.Fatalf("mean error = %v", err)
	}
	if !equalFloat64Slices(trim, mean) {
		t.Fatalf("trim(0) = %v, want mean %v", trim, mean)
	}
}

func TestPostKrumInvalidConfigFailsClosed(t *testing.T) {
	updates := quietBiasBatch()
	bad := []struct {
		agg  PostKrumAgg
		trim float64
		want string
	}{
		{PostKrumMean, 0.1, "requires trimFraction 0"},
		{PostKrumMedian, 0.1, "requires trimFraction 0"},
		{PostKrumTrim, -0.01, "must be in"},
		{PostKrumTrim, 0.5, "must be in"},
		{PostKrumTrim, 0.9, "must be in"},
		{PostKrumAgg("bogus"), 0, "unknown post-krum"},
	}
	for _, tc := range bad {
		if _, err := PostKrumAggregate(updates, tc.agg, tc.trim); err == nil {
			t.Errorf("PostKrumAggregate(%q, %v) = nil error, want %s", tc.agg, tc.trim, tc.want)
		}
	}
}

func TestPostKrumTrimTooHighFailsClosed(t *testing.T) {
	updates := quietBiasBatch()
	// n=10, fraction 0.45 -> f=5, leaving an empty window.
	if _, err := PostKrumAggregate(updates, PostKrumTrim, 0.45); err == nil {
		t.Fatal("trim fraction 0.45 for n=10 left an empty window but returned nil error")
	}
}

func TestPostKrumRejectsNonFinite(t *testing.T) {
	updates := quietBiasBatch()
	updates[0][0] = math.NaN()
	if _, err := PostKrumAggregate(updates, PostKrumMedian, 0); err == nil {
		t.Fatal("PostKrumAggregate(median) accepted a NaN component")
	}
}

func TestProcessGradientBatchWithPostMedian(t *testing.T) {
	t.Setenv("MOHAWK_DP_SIGMA", "5")
	agg := NewAggregator(Regional)
	updates := quietBiasBatch()
	got, _, err := agg.ProcessGradientBatchWithPost(updates, len(updates), BatchProcessingOptions{
		PostKrumAgg: string(PostKrumMedian),
	})
	if err != nil {
		t.Fatalf("ProcessGradientBatchWithPost(median) error = %v", err)
	}
	want, err := Median(updates)
	if err != nil {
		t.Fatalf("Median error = %v", err)
	}
	if !equalFloat64Slices(got, want) {
		t.Fatalf("post median = %v, want %v", got, want)
	}
}

func TestProcessGradientBatchWithPostTrim(t *testing.T) {
	t.Setenv("MOHAWK_DP_SIGMA", "5")
	agg := NewAggregator(Regional)
	updates := quietBiasBatch()
	got, _, err := agg.ProcessGradientBatchWithPost(updates, len(updates), BatchProcessingOptions{
		PostKrumAgg:          string(PostKrumTrim),
		PostKrumTrimFraction: 0.1,
	})
	if err != nil {
		t.Fatalf("ProcessGradientBatchWithPost(trim) error = %v", err)
	}
	want, err := TrimmedMean(updates, 1)
	if err != nil {
		t.Fatalf("TrimmedMean error = %v", err)
	}
	if !equalFloat64Slices(got, want) {
		t.Fatalf("post trim = %v, want %v", got, want)
	}
}

func TestProcessGradientBatchWithPostInvalidFailsClosed(t *testing.T) {
	t.Setenv("MOHAWK_DP_SIGMA", "5")
	agg := NewAggregator(Regional)
	updates := quietBiasBatch()
	if _, _, err := agg.ProcessGradientBatchWithPost(updates, len(updates), BatchProcessingOptions{
		PostKrumAgg: "bogus",
	}); err == nil {
		t.Fatal("unknown PostKrumAgg returned nil error")
	}
	if _, _, err := agg.ProcessGradientBatchWithPost(updates, len(updates), BatchProcessingOptions{
		PostKrumAgg:          string(PostKrumTrim),
		PostKrumTrimFraction: 0.9,
	}); err == nil {
		t.Fatal("over-large trim fraction returned nil error")
	}
}

func equalFloat64Slices(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
