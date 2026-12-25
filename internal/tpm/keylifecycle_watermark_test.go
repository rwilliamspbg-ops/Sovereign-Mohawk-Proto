package tpm

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

// TestVerifierWatermarkIsolatedFromSharedIdentityState pins F-2: the verifier's
// replay watermark must not be read from the shared issuer/enrollment state,
// which contains the agent's local watermark. Without isolation, the first
// remote quote at index 0 is rejected as a replay of the issuer's watermark.
func TestVerifierWatermarkIsolatedFromSharedIdentityState(t *testing.T) {
	idDir := t.TempDir()
	rpDir := t.TempDir()
	t.Setenv("MOHAWK_TPM_IDENTITY_STATE_DIR", idDir)
	t.Setenv("MOHAWK_TPM_REPLAY_WATERMARK_DIR", rpDir)

	const node = "f2-isolation-node"
	sum := sha256.Sum256([]byte(node))
	name := hex.EncodeToString(sum[:]) + xmssWatermarkSuffix
	decoy := filepath.Join(idDir, name)
	if err := os.WriteFile(decoy, []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}

	// The verifier's replay store is empty, so the first quote must not be
	// treated as a replay even though the issuer's watermark sits in the
	// shared identity dir.
	if w, set, err := readWatermark(node); err != nil || set || w != 0 {
		t.Fatalf("readWatermark = (%d,%v,%v), want (0,false,nil): shared issuer watermark leaked", w, set, err)
	}

	// Advancing writes to the verifier's replay dir with last_index+1, and
	// leaves the issuer's watermark untouched.
	if err := advanceWatermark(node, 4); err != nil {
		t.Fatalf("advanceWatermark: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(rpDir, name))
	if err != nil {
		t.Fatalf("verifier watermark not written to replay dir: %v", err)
	}
	if string(raw) != "5" {
		t.Fatalf("verifier watermark = %q, want 5 (last index 4 + 1)", raw)
	}
	raw2, err := os.ReadFile(decoy)
	if err != nil {
		t.Fatalf("issuer watermark missing: %v", err)
	}
	if string(raw2) != "1" {
		t.Fatalf("issuer watermark modified by verifier: %q", raw2)
	}
}
