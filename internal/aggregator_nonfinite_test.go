package internal

import (
	"math"
	"testing"
)

func TestProcessGradientBatchAsyncFallbackRejectsNonFinite(t *testing.T) {
	t.Setenv("MOHAWK_DP_SIGMA", "5")
	agg := NewAggregator(Regional)
	updates := make([][]float64, 6)
	for i := range updates {
		updates[i] = []float64{1, 2, 3}
	}
	updates[3][0] = math.NaN()

	_, err := agg.ProcessGradientBatch(updates, 100, BatchProcessingOptions{
		ByzantineF:          1,
		MultiKrumM:          3,
		EnableAsyncFallback: true,
	})
	if err == nil {
		t.Fatal("expected non-finite input rejection, got nil error")
	}
}
