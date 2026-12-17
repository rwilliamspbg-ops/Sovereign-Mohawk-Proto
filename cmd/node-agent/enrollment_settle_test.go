package main

import (
	"testing"
	"time"
)

// TestEnrollmentSettleDelay pins the MOHAWK_ENROLLMENT_SETTLE_MS contract: the
// pause between provisioning a quote's enrollment record and submitting the
// attestation is disabled by default, honours a positive millisecond value, and
// falls back to disabled on non-positive or unparsable input so a misconfigured
// value never stalls the supervised round.
func TestEnrollmentSettleDelay(t *testing.T) {
	cases := []struct {
		name string
		env  string
		want time.Duration
	}{
		{"unset", "", 0},
		{"positive", "3000", 3 * time.Second},
		{"one_ms", "1", time.Millisecond},
		{"zero", "0", 0},
		{"negative", "-5", 0},
		{"unparsable", "not-a-number", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("MOHAWK_ENROLLMENT_SETTLE_MS", tc.env)
			if got := enrollmentSettleDelay(); got != tc.want {
				t.Fatalf("enrollmentSettleDelay() with MOHAWK_ENROLLMENT_SETTLE_MS=%q = %v, want %v", tc.env, got, tc.want)
			}
		})
	}
}
