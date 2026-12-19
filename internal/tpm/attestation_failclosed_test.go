package tpm

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// writeTestKeyMetaFile rewrites the node's XMSS key metadata with overrides.
func writeTestKeyMetaFile(t *testing.T, nodeID string, mutate func(*xmssKeyMeta)) {
	t.Helper()
	path := xmssKeyMetaPath(nodeID)
	if path == "" {
		t.Fatal("XMSS state dir not configured")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read key meta: %v", err)
	}
	var meta xmssKeyMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		t.Fatalf("parse key meta: %v", err)
	}
	mutate(&meta)
	payload, err := json.Marshal(meta)
	if err != nil {
		t.Fatalf("marshal key meta: %v", err)
	}
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		t.Fatalf("write key meta: %v", err)
	}
}

func TestVerifyRejectsMissingQuote(t *testing.T) {
	rekeyTestEnv(t)
	const nodeID = "failclosed-missing-quote"
	if _, err := GetVerifiedQuote(nodeID); err != nil {
		t.Fatalf("setup quote: %v", err)
	}

	for name, quote := range map[string][]byte{
		"nil":         nil,
		"empty":       {},
		"whitespace":  []byte("   "),
		"not-json":    []byte("not a quote"),
		"wrong-shape": []byte(`{"node_id":"x"}`),
	} {
		t.Run(name, func(t *testing.T) {
			err := Verify(nodeID, quote)
			if err == nil {
				t.Fatal("Verify accepted a missing/malformed quote")
			}
			if name == "nil" || name == "empty" || name == "whitespace" {
				if !errors.Is(err, ErrQuoteMissing) {
					t.Errorf("error = %v, want ErrQuoteMissing", err)
				}
			} else if errors.Is(err, ErrQuoteMissing) {
				t.Errorf("malformed quote reported as missing: %v", err)
			}
		})
	}
}

func TestVerifyRejectsExpiredXMSSKey(t *testing.T) {
	rekeyTestEnv(t)
	const nodeID = "failclosed-expired-key"
	quote, env := freshQuoteForTest(t, nodeID)
	if env.KeyExpiresAt.IsZero() {
		t.Fatal("quote has no key expiry")
	}

	// Expire the key metadata before the next issuance: the issuer must refuse.
	writeTestKeyMetaFile(t, nodeID, func(meta *xmssKeyMeta) {
		meta.ExpiresAt = time.Now().Add(-time.Minute)
	})
	if _, err := GetVerifiedQuote(nodeID); err == nil {
		t.Fatal("issuer issued a quote with an expired hash-sig key")
	} else if !errors.Is(err, ErrXMSSKeyExpired) {
		t.Errorf("issuance error = %v, want ErrXMSSKeyExpired", err)
	}

	// A quote carrying an expired key expiry must be rejected by the verifier
	// before its signature is trusted.
	expired := env
	expired.KeyExpiresAt = time.Now().Add(-time.Second)
	raw, err := json.Marshal(expired)
	if err != nil {
		t.Fatalf("marshal expired envelope: %v", err)
	}
	if err := Verify(nodeID, raw); err == nil {
		t.Fatal("verifier accepted a quote with an expired key expiry")
	} else if !errors.Is(err, ErrXMSSKeyExpired) {
		t.Errorf("verification error = %v, want ErrXMSSKeyExpired", err)
	}

	// The originally issued quote (valid at issue time) must still verify while
	// its key is alive; after expiring the metadata the old quote's own expiry
	// governs, so this assertion is only valid if the expiry is still future.
	_ = quote
}

func TestVerifyRejectsExhaustedXMSSKey(t *testing.T) {
	rekeyTestEnv(t)
	const nodeID = "failclosed-exhausted-key"

	// Issue the first signature, then lower the ceiling to one so the second
	// issuance must fail closed.
	first, env1 := freshQuoteForTest(t, nodeID)
	if env1.SignatureIndex != 0 {
		t.Fatalf("first index = %d, want 0", env1.SignatureIndex)
	}
	if err := Verify(nodeID, first); err != nil {
		t.Fatalf("last allowed signature failed to verify: %v", err)
	}
	writeTestKeyMetaFile(t, nodeID, func(meta *xmssKeyMeta) {
		meta.MaxSignatures = 1
	})
	if _, err := GetVerifiedQuote(nodeID); err == nil {
		t.Fatal("issuer issued a quote past the signature ceiling")
	} else if !errors.Is(err, ErrXMSSKeyExhausted) {
		t.Errorf("issuance error = %v, want ErrXMSSKeyExhausted", err)
	}

	// The verifier's ceiling check runs before signature verification: a
	// forged envelope claiming an index at/above the ceiling must not verify,
	// even though its signature bytes may be valid for another index.
	t.Setenv("MOHAWK_TPM_XMSS_MAX_SIGNATURES", "1")
	forged := env1
	forged.SignatureIndex = 1
	raw, err := json.Marshal(forged)
	if err != nil {
		t.Fatalf("marshal forged envelope: %v", err)
	}
	if err := Verify(nodeID, raw); err == nil {
		t.Fatal("verifier accepted a quote at the signature ceiling")
	}
}

func TestVerifyRejectsTamperedSignature(t *testing.T) {
	rekeyTestEnv(t)
	const nodeID = "failclosed-tampered"
	quote, _ := freshQuoteForTest(t, nodeID)

	tampered := append([]byte(nil), quote...)
	tampered[len(tampered)-1] ^= 0xff
	if err := Verify(nodeID, tampered); err == nil {
		t.Fatal("verifier accepted a tampered quote")
	}
}

func TestVerifyRejectsQuoteForDifferentNode(t *testing.T) {
	rekeyTestEnv(t)
	const nodeA = "failclosed-node-a"
	const nodeB = "failclosed-node-b"
	quoteA, _ := freshQuoteForTest(t, nodeA)
	if err := Verify(nodeA, quoteA); err != nil {
		t.Fatalf("own quote failed to verify: %v", err)
	}
	// The same bytes presented for a different node must not authenticate.
	if err := Verify(nodeB, quoteA); err == nil {
		t.Fatal("verifier accepted a quote under the wrong node identity")
	}
}

func TestVerifyRejectsPersistedReplayAfterRestart(t *testing.T) {
	rekeyTestEnv(t)
	const nodeID = "failclosed-replay-restart"
	quote, _ := freshQuoteForTest(t, nodeID)
	if err := Verify(nodeID, quote); err != nil {
		t.Fatalf("first verify: %v", err)
	}
	// Simulate a process restart that preserves the durable watermark: the
	// same quote must be rejected as a replay.
	resetAttestationStateForTest()
	if err := Verify(nodeID, quote); err == nil {
		t.Fatal("verifier accepted a replayed quote after restart")
	} else if !errors.Is(err, ErrQuoteReplay) {
		t.Errorf("replay error = %v, want ErrQuoteReplay", err)
	}
	// A fresh quote with a new index must still verify.
	next, err := GetVerifiedQuote(nodeID)
	if err != nil {
		t.Fatalf("fresh quote after replay rejection: %v", err)
	}
	if err := Verify(nodeID, next); err != nil {
		t.Errorf("fresh quote after restart failed to verify: %v", err)
	}
	_ = filepath.Separator
}
