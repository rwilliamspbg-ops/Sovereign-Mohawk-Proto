package federation

import (
	"math"
	"testing"
)

func TestAggregateRejectsNonFiniteInsteadOfFallback(t *testing.T) {
	config := TierConfig{
		TierID:                 "nonfinite-tier",
		MinQuorumSize:          1,
		ByzantineToleranceFrac: 0.33,
	}
	handler, err := NewRPCHandler(config, ":0")
	if err != nil {
		t.Fatalf("NewRPCHandler: %v", err)
	}

	gradients := make([]*GradientMessage, 6)
	for i := range gradients {
		gradients[i] = gradMsg(string(rune('a'+i)), []float64{1, 2, 3})
	}
	gradients[2] = gradMsg("bad", []float64{math.NaN(), 2, 3})

	result, method := handler.aggregate(gradients)
	if result != nil {
		t.Fatalf("expected nil result on non-finite rejection, got %+v", result)
	}
	if method != "rejected" {
		t.Fatalf("expected method %q, got %q", "rejected", method)
	}
}
