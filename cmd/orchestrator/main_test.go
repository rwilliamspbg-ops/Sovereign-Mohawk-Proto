package main

import "testing"

func TestResolveAttestationWorkerCount(t *testing.T) {
	tests := []struct {
		name       string
		configured string
		numCPU     int
		want       int
	}{
		{name: "default", configured: "", numCPU: 16, want: 128},
		{name: "override", configured: "32", numCPU: 16, want: 32},
		{name: "override above cpu", configured: "64", numCPU: 16, want: 64},
		{name: "cpu above override", configured: "8", numCPU: 16, want: 16},
		{name: "cpu above default", configured: "", numCPU: 256, want: 256},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("MOHAWK_ATTESTATION_WORKERS", tt.configured)
			if got := resolveAttestationWorkerCount(tt.numCPU); got != tt.want {
				t.Fatalf("resolveAttestationWorkerCount(%d, %q) = %d, want %d", tt.numCPU, tt.configured, got, tt.want)
			}
		})
	}
}

// TestJobQueueCapacityForAttestationCohort pins the queue sizing that
// accompanies the 128-worker attestation pool. The old 100-slot queue was
// smaller than the maximum concurrent cohort plus retries; /attest requests
// could block even with a free worker. A regression here must fail loudly.
func TestJobQueueCapacityForAttestationCohort(t *testing.T) {
	if got := cap(JobQueue); got != 512 {
		t.Fatalf("cap(JobQueue) = %d, want 512 (max attestation cohort 128 plus retries)", got)
	}
}
