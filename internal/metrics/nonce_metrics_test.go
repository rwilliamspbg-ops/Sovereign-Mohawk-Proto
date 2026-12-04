package metrics

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestObserveNonceLifecycleAndRelease(t *testing.T) {
	ObserveNonceLifecycle("unit-committed")
	if got := testutil.ToFloat64(nonceLifecycleTotal.WithLabelValues("unit-committed")); got != 1 {
		t.Fatalf("nonce lifecycle = %v, want 1", got)
	}

	ObserveNonceRelease("unit-release")
	if got := testutil.ToFloat64(nonceReleaseTotal.WithLabelValues("unit-release")); got != 1 {
		t.Fatalf("nonce release = %v, want 1", got)
	}
}
