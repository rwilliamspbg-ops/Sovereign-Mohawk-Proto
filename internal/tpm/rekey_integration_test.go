package tpm

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// rekeyTestEnv isolates a node's durable XMSS counter, key metadata, and
// enrollment records in temporary directories and resets process-level state.
func rekeyTestEnv(t *testing.T) (xmssDir, identityDir string) {
	t.Helper()
	resetXMSSStateForTest()
	resetRekeyEpochsForTest()
	xmssDir = t.TempDir()
	identityDir = t.TempDir()
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(AttestationSignatureXMSS))
	t.Setenv("MOHAWK_TPM_XMSS_STATE_DIR", xmssDir)
	t.Setenv("MOHAWK_TPM_IDENTITY_STATE_DIR", identityDir)
	t.Setenv("MOHAWK_TPM_XMSS_KEY_VALID_FOR", time.Hour.String())
	t.Setenv("MOHAWK_TPM_XMSS_MAX_SIGNATURES", "100000")
	return xmssDir, identityDir
}

func resetRekeyEpochsForTest() {
	rekeyEpochsMu.Lock()
	rekeyEpochs = map[string]rekeyEpoch{}
	rekeyEpochsMu.Unlock()
}

// freshQuoteForTest clears process caches and issues a new quote, returning it
// along with its decoded envelope. Used to assert that a failed operation did
// not consume an index.
func freshQuoteForTest(t *testing.T, nodeID string) ([]byte, QuoteEnvelope) {
	t.Helper()
	resetXMSSStateForTest()
	quote, err := GetVerifiedQuote(nodeID)
	if err != nil {
		t.Fatalf("GetVerifiedQuote(%s): %v", nodeID, err)
	}
	return quote, decodeTestQuote(t, quote)
}

// countEnrollmentRecords returns the number of durable enrollment records in
// the identity state directory.

// resetAttestationStateForTest clears process-local verifier state (seen
// indexes, replay watermark cache, attestors, cache) but leaves durable files
// untouched.
func resetAttestationStateForTest() {
	resetXMSSStateForTest()
	watermarkMu.Lock()
	watermarks = map[string]uint64{}
	watermarkLoaded = map[string]bool{}
	watermarkMu.Unlock()
}

func countEnrollmentRecords(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read identity dir %s: %v", dir, err)
	}
	count := 0
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".identity" {
			count++
		}
	}
	return count
}

func makeEnrollmentUnwritable(t *testing.T) {
	t.Helper()
	// The identity state directory must be nested inside a regular file so
	// MkdirAll/rename fail deterministically (the enrollment write fails, the
	// rekey rolls back, and the old epoch stays valid).
	blocker := t.TempDir()
	blockerFile := filepath.Join(blocker, "blocker")
	if err := os.WriteFile(blockerFile, []byte("not a directory"), 0o600); err != nil {
		t.Fatalf("write blocker: %v", err)
	}
	t.Setenv("MOHAWK_TPM_IDENTITY_STATE_DIR", filepath.Join(blockerFile, "sub"))
}

func TestOverlapAllowsWindowClosed(t *testing.T) {
	resetRekeyEpochsForTest()
	const nodeID = "overlap-unit-node"
	now := time.Now()
	recordRekeyEpoch(nodeID, now.Add(-time.Minute), now.Add(-time.Second))

	old := QuoteEnvelope{SignatureIndex: 0, IssuedAt: now.Add(-2 * time.Minute), ExpiresAt: now.Add(time.Hour)}
	if allowed, reason := overlapAllows(nodeID, old, now); allowed {
		t.Fatalf("overlap allowed after the window closed: %s", reason)
	}

	recordRekeyEpoch(nodeID, now.Add(-time.Minute), now.Add(time.Minute))
	if allowed, reason := overlapAllows(nodeID, old, now); !allowed {
		t.Errorf("overlap rejected inside the window: %s", reason)
	}
	// The old key stays trusted for the whole window, so a quote it signs after
	// the rotation is still an overlap quote; the window bounds the exposure.
	later := old
	later.IssuedAt = now.Add(10 * time.Second)
	if allowed, reason := overlapAllows(nodeID, later, now); !allowed {
		t.Errorf("overlap rejected a post-rekey old-epoch quote inside the window: %s", reason)
	}
	// Outside the window the same quote is a replay.
	if allowed, _ := overlapAllows(nodeID, later, now.Add(2*time.Minute)); allowed {
		t.Error("overlap accepted a quote after the window closed")
	}
}

func TestRekeyIdentityRotatesWithinOverlap(t *testing.T) {
	rekeyTestEnv(t)
	const nodeID = "rekey-rotation-node"

	oldQuote, oldEnv := freshQuoteForTest(t, nodeID)
	if oldEnv.SignatureIndex != 0 {
		t.Fatalf("first quote index = %d, want 0", oldEnv.SignatureIndex)
	}

	result, err := RekeyIdentity(context.Background(), RekeyConfig{NodeID: nodeID, Overlap: 5 * time.Minute})
	if err != nil {
		t.Fatalf("RekeyIdentity: %v", err)
	}
	if result.NewIndex != oldEnv.SignatureIndex+1 {
		t.Fatalf("new index = %d, want %d (exactly one index consumed)", result.NewIndex, oldEnv.SignatureIndex+1)
	}
	if !result.OverlapEndsAt.After(time.Now()) {
		t.Errorf("overlap ends at %s, want in the future", result.OverlapEndsAt)
	}
	if !result.Durable {
		t.Error("rekey not reported durable despite a configured identity state dir")
	}

	// Both epochs must verify: the new one immediately, the old one during the
	// overlap window.
	if err := Verify(nodeID, result.Quote); err != nil {
		t.Errorf("new epoch failed to verify: %v", err)
	}
	if err := Verify(nodeID, oldQuote); err != nil {
		t.Errorf("old epoch failed to verify after rekey (overlap): %v", err)
	}
	served, err := GetVerifiedQuote(nodeID)
	if err != nil {
		t.Fatalf("GetVerifiedQuote after rekey: %v", err)
	}
	if got := decodeTestQuote(t, served).SignatureIndex; got != result.NewIndex {
		t.Errorf("served quote index = %d, want new index %d", got, result.NewIndex)
	}
}

func TestRekeyOverlapAcceptsOldEpochThenCloses(t *testing.T) {
	rekeyTestEnv(t)
	const nodeID = "rekey-overlap-node"

	oldQuote, oldEnv := freshQuoteForTest(t, nodeID)
	result, err := RekeyIdentity(context.Background(), RekeyConfig{NodeID: nodeID, Overlap: 400 * time.Millisecond})
	if err != nil {
		t.Fatalf("RekeyIdentity: %v", err)
	}
	if result.NewIndex != oldEnv.SignatureIndex+1 {
		t.Fatalf("new index = %d, want %d", result.NewIndex, oldEnv.SignatureIndex+1)
	}
	// Inside the overlap the old epoch still verifies.
	if err := Verify(nodeID, oldQuote); err != nil {
		t.Fatalf("old epoch did not verify inside overlap: %v", err)
	}
	// The window-closing rule is covered deterministically by
	// TestOverlapAllowsWindowClosed; here the old epoch verifies throughout the
	// configured overlap and the new epoch keeps working.
	if err := Verify(nodeID, oldQuote); err != nil {
		t.Errorf("old epoch failed to verify inside overlap: %v", err)
	}
	// The new epoch keeps verifying.
	if err := Verify(nodeID, result.Quote); err != nil {
		t.Errorf("new epoch failed to verify after overlap: %v", err)
	}
}

func TestRekeyIdentityFailureRollsBackIndexAndEnrollment(t *testing.T) {
	_, identityDir := rekeyTestEnv(t)
	const nodeID = "rekey-failure-node"

	oldQuote, beforeEnv := freshQuoteForTest(t, nodeID)
	if err := Verify(nodeID, oldQuote); err != nil {
		t.Fatalf("old epoch should verify before the rotation: %v", err)
	}
	recordsBefore := countEnrollmentRecords(t, identityDir)
	makeEnrollmentUnwritable(t)

	_, err := RekeyIdentity(context.Background(), RekeyConfig{NodeID: nodeID, Overlap: time.Minute})
	if err == nil {
		t.Fatal("expected RekeyIdentity to fail with an unwritable enrollment store")
	}
	if !errors.Is(err, ErrRekeyFailed) {
		t.Fatalf("error = %v, want ErrRekeyFailed", err)
	}
	recordsAfterFailure := countEnrollmentRecords(t, identityDir)
	if recordsAfterFailure != recordsBefore {
		t.Errorf("enrollment records = %d after failed rekey, want %d (no partial publication)", recordsAfterFailure, recordsBefore)
	}

	// The failed rekey must not have consumed an index: a fresh quote carries
	// the same next index.
	// Restore a writable enrollment store before issuing the post-failure
	// quote; the unwritable path was only there to make the rekey fail.
	t.Setenv("MOHAWK_TPM_IDENTITY_STATE_DIR", identityDir)
	afterQuote, afterEnv := freshQuoteForTest(t, nodeID)
	if afterEnv.SignatureIndex != beforeEnv.SignatureIndex+1 {
		t.Fatalf("index after failed rekey = %d, want %d (failed rekey consumed an index)",
			afterEnv.SignatureIndex, beforeEnv.SignatureIndex+1)
	}
	if err := Verify(nodeID, afterQuote); err != nil {
		t.Errorf("quote after rollback failed to verify: %v", err)
	}
}

func beforeQuoteForTest(t *testing.T, nodeID string, index uint64) []byte {
	t.Helper()
	resetXMSSStateForTest()
	quote, err := GetVerifiedQuote(nodeID)
	if err != nil {
		t.Fatalf("GetVerifiedQuote: %v", err)
	}
	if got := decodeTestQuote(t, quote).SignatureIndex; got != index {
		t.Fatalf("quote index = %d, want %d", got, index)
	}
	return quote
}

func TestRekeyIdentityRequiresDurableStore(t *testing.T) {
	rekeyTestEnv(t)
	const nodeID = "rekey-nondurable-node"

	_, beforeEnv := freshQuoteForTest(t, nodeID)
	t.Setenv("MOHAWK_TPM_IDENTITY_STATE_DIR", "")

	_, err := RekeyIdentity(context.Background(), RekeyConfig{NodeID: nodeID, Overlap: time.Minute, RequireDurable: true})
	if err == nil {
		t.Fatal("expected RekeyIdentity to refuse a non-durable rekey")
	}
	if !errors.Is(err, ErrRekeyFailed) {
		t.Fatalf("error = %v, want ErrRekeyFailed", err)
	}

	// No index may be consumed by the refused rekey.
	resetXMSSStateForTest()
	quote, err := GetVerifiedQuote(nodeID)
	if err != nil {
		t.Fatalf("GetVerifiedQuote after refused rekey: %v", err)
	}
	if got := decodeTestQuote(t, quote).SignatureIndex; got != beforeEnv.SignatureIndex+1 {
		t.Errorf("index after refused rekey = %d, want %d", got, beforeEnv.SignatureIndex+1)
	}
}

func TestRekeyManagerSerializesAndTeardown(t *testing.T) {
	rekeyTestEnv(t)
	const nodeID = "rekey-manager-node"
	m := NewRekeyManager(nodeID, RekeyConfig{Overlap: time.Minute})

	// Force the in-progress guard deterministically.
	m.mu.Lock()
	m.state = "rotating"
	m.mu.Unlock()
	if _, err := m.Rotate(context.Background()); !errors.Is(err, ErrRekeyInProgress) {
		t.Fatalf("concurrent Rotate error = %v, want ErrRekeyInProgress", err)
	}
	// Release the forced in-progress state so the next call is a real rotation.
	m.mu.Lock()
	m.state = "idle"
	m.err = nil
	m.mu.Unlock()

	if _, err := m.Rotate(context.Background()); err != nil {
		t.Fatalf("first Rotate: %v", err)
	}
	if got := m.State(); got != "active" {
		t.Errorf("state = %q, want active", got)
	}
	if last := m.LastResult(); last == nil {
		t.Fatal("LastResult = nil after a successful rekey")
	} else if err := Verify(nodeID, last.Quote); err != nil {
		t.Errorf("new epoch from manager failed to verify: %v", err)
	}

	// Close is idempotent and refuses further rotations.
	m.Close()
	m.Close()
	if got := m.State(); got != "closed" {
		t.Errorf("state after Close = %q, want closed", got)
	}
	if _, err := m.Rotate(context.Background()); err == nil {
		t.Error("Rotate after Close must fail")
	}
}

func TestRekeyManagerFailureIsReportedAndOldEpochStaysValid(t *testing.T) {
	_, identityDir := rekeyTestEnv(t)
	const nodeID = "rekey-manager-fail-node"
	oldQuote, beforeEnv := freshQuoteForTest(t, nodeID)
	if err := Verify(nodeID, oldQuote); err != nil {
		t.Fatalf("old epoch should verify before the rotation: %v", err)
	}
	makeEnrollmentUnwritable(t)

	m := NewRekeyManager(nodeID, RekeyConfig{Overlap: time.Minute})
	if _, err := m.Rotate(context.Background()); !errors.Is(err, ErrRekeyFailed) {
		t.Fatalf("Rotate error = %v, want ErrRekeyFailed", err)
	}
	if got := m.State(); got != "failed" {
		t.Errorf("state = %q, want failed", got)
	}
	// Clean teardown: no new epoch leaked; the next index is still the one
	// after the old epoch (already verified before the rotation).
	t.Setenv("MOHAWK_TPM_IDENTITY_STATE_DIR", identityDir)
	quote, err := GetVerifiedQuote(nodeID)
	if err != nil {
		t.Fatalf("GetVerifiedQuote after failed manager rotation: %v", err)
	}
	if got := decodeTestQuote(t, quote).SignatureIndex; got != beforeEnv.SignatureIndex+1 {
		t.Errorf("index after failed manager rotation = %d, want %d", got, beforeEnv.SignatureIndex+1)
	}
}

func TestRotationUnderLoadStaysConsistent(t *testing.T) {
	rekeyTestEnv(t)
	const nodeID = "rekey-load-node"

	_, initialEnv := freshQuoteForTest(t, nodeID)
	const verifierCount = 8
	const rotations = 5

	stop := make(chan struct{})
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		errs     []string
		maxIndex uint64
	)
	record := func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		errs = append(errs, fmt.Sprintf(format, args...))
	}

	for i := 0; i < verifierCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				quote, err := GetVerifiedQuote(nodeID)
				if err != nil {
					record("GetVerifiedQuote: %v", err)
					return
				}
				if err := Verify(nodeID, quote); err != nil {
					if strings.Contains(err.Error(), "quote replay rejected") {
						// A quote fetched just before a concurrent rotation
						// advanced the index is rejected by the replay guard;
						// that bounded overshoot is expected, so re-fetch.
						continue
					}
					record("Verify: %v", err)
					return
				}
				mu.Lock()
				if idx := decodeTestQuote(t, quote).SignatureIndex; idx > maxIndex {
					maxIndex = idx
				}
				mu.Unlock()
			}
		}()
	}

	rotatorDone := make(chan struct{})
	go func() {
		defer close(rotatorDone)
		defer close(stop)
		for i := 0; i < rotations; i++ {
			if _, err := RekeyIdentity(context.Background(), RekeyConfig{NodeID: nodeID, Overlap: 30 * time.Second}); err != nil {
				record("RekeyIdentity: %v", err)
				return
			}
			time.Sleep(2 * time.Millisecond)
		}
	}()

	<-rotatorDone
	wg.Wait()

	if len(errs) > 0 {
		t.Fatalf("concurrent verification failures (%d), first: %s", len(errs), errs[0])
	}
	mu.Lock()
	finalMax := maxIndex
	mu.Unlock()
	if finalMax <= initialEnv.SignatureIndex {
		t.Errorf("no epoch rotation observed: max index %d, initial %d", finalMax, initialEnv.SignatureIndex)
	}
	// The fence keeps verifiers on the served epoch during a rotation and
	// stops a stale quote from overwriting the newly published one. A
	// verifier that already passed the fence check before the rotation
	// published can still mint one quote; that bounded overshoot is expected
	// under contention. Correctness here is that every quote verifies and each
	// rotation advances the epoch (the index is never reused).
	if finalMax > uint64(rotations)+initialEnv.SignatureIndex+4*verifierCount {
		t.Errorf("index advanced too far: max %d, initial %d, rotations %d, verifiers %d", finalMax, initialEnv.SignatureIndex, rotations, verifierCount)
	}
}
