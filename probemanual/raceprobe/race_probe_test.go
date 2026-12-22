package raceprobe

import (
	"sync"
	"testing"
)

// TestUnsynchronizedCounter is a throwaway negative test for the
// required-gates aggregator: it passes under the normal test run and must be
// caught by the race detector. Do not merge; this branch is deleted after the
// negative-test evidence is recorded on #699.
func TestUnsynchronizedCounter(t *testing.T) {
	var counter int
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); counter++ }()
	go func() { defer wg.Done(); counter++ }()
	wg.Wait()
	_ = counter
}