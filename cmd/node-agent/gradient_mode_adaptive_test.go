package main

import (
	"math"
	"reflect"
	"testing"
)

func TestGradientModeAdaptiveColluding(t *testing.T) {
	const liveBias = 0.5
	const liveCenter = 1.0 + liveBias

	t.Setenv("MOHAWK_GRADIENT_BIAS", "0.5")

	adaptiveA := generateGradientVector("node-a", 7, "adaptive")
	adaptiveB := generateGradientVector("node-b", 7, "adaptive")
	colludingA := generateGradientVector("node-a", 7, "colluding")
	colludingB := generateGradientVector("node-b", 7, "colluding")
	targeting := generateGradientVector("node-c", 7, "krum-targeting")
	equiv := generateGradientVector("node-d", 7, "equivocation")

	if !reflect.DeepEqual(adaptiveA, generateGradientVector("node-a", 7, "adaptive")) {
		t.Fatal("adaptive gradient is not deterministic for a fixed node/round")
	}
	if !reflect.DeepEqual(colludingA, colludingB) {
		t.Fatal("colluding gradients for different Byzantine nodes differ; expected a tight fake cluster")
	}
	if !reflect.DeepEqual(colludingA, targeting) {
		t.Fatal("krum-targeting gradient differs from colluding; expected the same tight fake cluster")
	}
	for i, v := range colludingA {
		if v != liveCenter {
			t.Errorf("colluding[%d] = %v, want %v", i, v, liveCenter)
		}
	}
	for i, v := range adaptiveA {
		if math.Abs(v-liveCenter) > 0.0100001 {
			t.Errorf("adaptive[%d] = %v, outside the +/-0.01 jitter around center %v", i, v, liveCenter)
		}
	}
	if reflect.DeepEqual(adaptiveA, adaptiveB) {
		t.Error("adaptive gradients for different nodes are identical; expected per-node jitter")
	}
	for i, v := range equiv {
		if v != liveCenter && v != -liveCenter {
			t.Errorf("equivocation[%d] = %v, want +%v or -%v", i, v, liveCenter, liveCenter)
		}
	}
}
