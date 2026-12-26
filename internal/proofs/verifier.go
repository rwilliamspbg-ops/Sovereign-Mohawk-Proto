// @notice: SHA-256 commitment/integrity verification for MOHAWK Runtime.
//
// This package checks that supplied proofData hashes (optionally salted) to
// an expected commitment root. It is a keyed hash-commitment equality check:
// it has none of the properties that make something a zk-SNARK (no
// succinctness relative to a witness, no zero-knowledge property, no
// soundness under a computational hardness assumption beyond SHA-256
// collision/preimage resistance). Earlier revisions of this file and its
// exported names called this "ZK-SNARK Verification Logic" — that was
// inaccurate. For genuine zk-SNARK (Groth16/BN254 pairing) verification, see
// internal/zksnark_verifier.go.
//
// @proof: /proofs/communication.md#Theorem-5-Verification-Complexity
package proofs

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"fmt"
	"sync"
)

type Verifier struct{}

// VerifyProof is the receiver method used by the Aggregator.
func (v *Verifier) VerifyProof(expectedRoot string, proofData []byte, salt [32]byte) (bool, error) {
	return VerifyHashCommitment(expectedRoot, proofData, salt)
}

// VerifyHashCommitment checks that SHA-256(proofData [|| salt]) equals
// expectedRoot. This is a hash-commitment integrity check, not a
// zero-knowledge proof of any kind: it establishes that the caller possesses
// data matching a previously published digest, nothing more (no succinctness
// relative to a larger witness, no hiding property beyond what SHA-256's
// preimage resistance provides).
func VerifyHashCommitment(expectedRoot string, proofData []byte, salt [32]byte) (bool, error) {
	h := sha256.New()
	h.Write(proofData)

	var emptySalt [32]byte
	if salt != emptySalt {
		h.Write(salt[:])
	}

	actualRoot := fmt.Sprintf("%x", h.Sum(nil))
	// Constant-time comparison: the caller-supplied expectedRoot isn't a secret
	// in any current call path (see internal/router.PublishInsight, which takes
	// both expectedRoot and proofData from the same request), but this is an
	// exported, general-purpose verifier - hardening it here is free and avoids
	// relying on that being true for every future caller.
	if subtle.ConstantTimeCompare([]byte(actualRoot), []byte(expectedRoot)) != 1 {
		return false, fmt.Errorf("integrity check failed: expected %s, got %s", expectedRoot, actualRoot)
	}

	return true, nil
}

// VerifyZKProof is a compatibility alias for VerifyHashCommitment, kept
// because test/zk_verifier_test.go and other callers reference it by this
// name. Despite the name, it performs a SHA-256 hash-commitment check, not
// zk-SNARK verification — see the package doc comment above.
//
// Deprecated: call VerifyHashCommitment directly; this name is misleading
// and exists only for backward compatibility with existing call sites.
func VerifyZKProof(expectedRoot string, proofData []byte, salt [32]byte) (bool, error) {
	return VerifyHashCommitment(expectedRoot, proofData, salt)
}

// ProofContext binds a commitment check to a protocol position: the round, the
// aggregation tier, the published commitment, and a single-use nonce. Folding
// it into the digest is what makes a proof non-transferable across rounds and
// what makes an exact replay detectable.
type ProofContext struct {
	Round      string
	Tier       string
	Commitment string
	Nonce      string
}

// proofContextSeenLimit bounds the per-process replay set. It is a fixed-size
// FIFO: once the limit is reached the oldest context key is evicted, so the
// set cannot grow without bound under sustained traffic.
const proofContextSeenLimit = 4096

var (
	proofContextSeenMu    sync.Mutex
	proofContextSeen      = make(map[string]struct{}, proofContextSeenLimit)
	proofContextSeenOrder = make([]string, 0, proofContextSeenLimit)
)

// proofContextBytes returns an injective, length-prefixed encoding of ctx. Each
// field is prefixed with its 4-byte big-endian length so that, e.g.,
// ("ab","c") and ("a","bc") cannot encode to the same bytes.
func proofContextBytes(ctx ProofContext) []byte {
	fields := [...]string{ctx.Round, ctx.Tier, ctx.Commitment, ctx.Nonce}
	var buf bytes.Buffer
	for _, f := range fields {
		var l [4]byte
		binary.BigEndian.PutUint32(l[:], uint32(len(f)))
		buf.Write(l[:])
		buf.WriteString(f)
	}
	return buf.Bytes()
}

// markProofContextSeen records key and reports whether it was newly seen
// (true) or a replay (false). The caller must not hold proofContextSeenMu.
func markProofContextSeen(key string) bool {
	proofContextSeenMu.Lock()
	defer proofContextSeenMu.Unlock()
	if _, ok := proofContextSeen[key]; ok {
		return false
	}
	if len(proofContextSeenOrder) >= proofContextSeenLimit {
		oldest := proofContextSeenOrder[0]
		proofContextSeenOrder = proofContextSeenOrder[1:]
		delete(proofContextSeen, oldest)
	}
	proofContextSeen[key] = struct{}{}
	proofContextSeenOrder = append(proofContextSeenOrder, key)
	return true
}

// VerifyHashCommitmentWithContext is the replay-resistant, context-bound
// variant of VerifyHashCommitment. It checks that
// SHA-256(proofData [|| salt] || proofContextBytes(ctx)) equals expectedRoot and
// then rejects a context whose (Round, Tier, Commitment, Nonce) tuple has
// already been accepted in this process. The first acceptance of a context is
// allowed; any exact replay is refused. Callers must compute expectedRoot with
// the same context (see ProofContextBytes, exported for that purpose).
//
// VerifyHashCommitment, VerifyZKProof and Verifier.VerifyProof are left
// deliberately stateless and unchanged so existing callers keep working.
func VerifyHashCommitmentWithContext(ctx ProofContext, expectedRoot string, proofData []byte, salt [32]byte) (bool, error) {
	h := sha256.New()
	h.Write(proofData)

	var emptySalt [32]byte
	if salt != emptySalt {
		h.Write(salt[:])
	}
	h.Write(proofContextBytes(ctx))

	actualRoot := fmt.Sprintf("%x", h.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(actualRoot), []byte(expectedRoot)) != 1 {
		return false, fmt.Errorf("context-bound integrity check failed: expected %s, got %s", expectedRoot, actualRoot)
	}
	if !markProofContextSeen(string(proofContextBytes(ctx))) {
		return false, fmt.Errorf("proof replay rejected: context already seen (round=%q tier=%q commitment=%q nonce=%q)",
			ctx.Round, ctx.Tier, ctx.Commitment, ctx.Nonce)
	}
	return true, nil
}

// ProofContextBytes exposes the canonical context encoding folded into the
// digest by VerifyHashCommitmentWithContext, so a producer can compute the
// expectedRoot for a given context without duplicating the rule.
func ProofContextBytes(ctx ProofContext) []byte {
	return proofContextBytes(ctx)
}
