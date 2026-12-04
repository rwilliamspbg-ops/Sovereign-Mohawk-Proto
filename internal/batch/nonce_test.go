package batch

import (
	"context"
	"errors"
	"math/big"
	"strings"
	"testing"

	internalpkg "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/zknonce"
)

func testNonce(seed byte) zknonce.Nonce {
	var n zknonce.Nonce
	for i := range n {
		n[i] = byte(int(seed) + i*7)
	}
	if n == (zknonce.Nonce{}) {
		n[0] = 1
	}
	return n
}

func mustSeededProof(t *testing.T, nonce zknonce.Nonce, body string) []byte {
	t.Helper()
	stmt := internalpkg.WeightSeededStatement{
		ModelHashBefore:   big.NewInt(1),
		ModelHashAfter:    big.NewInt(2),
		DatasetCommitment: big.NewInt(3),
		GradNormBound:     big.NewInt(4),
		DPEpsilon:         big.NewInt(5),
		NoiseNormBound:    big.NewInt(6),
		UpdateHash:        big.NewInt(7),
		SecretCommit:      big.NewInt(8),
		RoundNonce:        zknonce.FieldFromNonce(nonce),
	}
	encoded, err := internalpkg.EncodeWeightSeededProof([]byte(body), stmt)
	if err != nil {
		t.Fatalf("EncodeWeightSeededProof: %v", err)
	}
	return encoded
}

func testStatement() *internalpkg.WeightStatement {
	// The lifecycle tests inject a verifier, so the statement value is not
	// interpreted; it only satisfies the gate's explicit-statement contract.
	return &internalpkg.WeightStatement{}
}

func TestSeededNonceGate_DuplicateNonceRejected(t *testing.T) {
	ctx := context.Background()
	store := zknonce.NewMemoryStore()
	gate := NewSeededNonceGate(store)

	verifyCalls := 0
	gate.Verify = func(context.Context, []byte, *internalpkg.WeightStatement) (bool, error) {
		verifyCalls++
		return true, nil
	}

	nonce := testNonce(1)
	proof := mustSeededProof(t, nonce, "proof-1")
	stmt := testStatement()
	if _, err := gate.Accept(ctx, "client-a", 7, proof, stmt); err != nil {
		t.Fatalf("first accept: %v", err)
	}
	if verifyCalls != 1 {
		t.Fatalf("verify calls after first accept = %d, want 1", verifyCalls)
	}

	// Same nonce, different proof: the key is committed, so this is a replay.
	// The verifier must not run; the duplicate is rejected before verification.
	duplicate := mustSeededProof(t, nonce, "proof-2")
	if _, err := gate.Accept(ctx, "client-a", 7, duplicate, stmt); !errors.Is(err, zknonce.ErrReplay) {
		t.Fatalf("duplicate nonce error = %v, want ErrReplay", err)
	}
	if verifyCalls != 1 {
		t.Fatalf("verify calls after duplicate = %d, want 1 (guard bypassed?)", verifyCalls)
	}
}

func TestSeededNonceGate_IdempotentCommit(t *testing.T) {
	ctx := context.Background()
	store := zknonce.NewMemoryStore()
	gate := NewSeededNonceGate(store)

	verifyCalls := 0
	gate.Verify = func(context.Context, []byte, *internalpkg.WeightStatement) (bool, error) {
		verifyCalls++
		return true, nil
	}

	nonce := testNonce(2)
	proof := mustSeededProof(t, nonce, "proof-idempotent")
	stmt := testStatement()
	first, err := gate.Accept(ctx, "client-b", 3, proof, stmt)
	if err != nil {
		t.Fatalf("first accept: %v", err)
	}
	second, err := gate.Accept(ctx, "client-b", 3, proof, stmt)
	if err != nil {
		t.Fatalf("idempotent retry: %v", err)
	}
	if second.Status != zknonce.StatusCommitted || second.ProofHash != first.ProofHash {
		t.Fatalf("idempotent record = %+v, first = %+v", second, first)
	}
	if verifyCalls != 1 {
		t.Fatalf("verify calls after idempotent retry = %d, want 1", verifyCalls)
	}
	if st := store.Stats(); st.Size != 1 || st.Committed != 1 {
		t.Fatalf("store stats = %+v, want one committed entry", st)
	}
}

func TestSeededNonceGate_FailureReleases(t *testing.T) {
	ctx := context.Background()
	store := zknonce.NewMemoryStore()
	gate := NewSeededNonceGate(store)

	gate.Verify = func(context.Context, []byte, *internalpkg.WeightStatement) (bool, error) {
		return false, errors.New("bad proof")
	}

	nonce := testNonce(3)
	proof := mustSeededProof(t, nonce, "proof-failure")
	if _, err := gate.Accept(ctx, "client-c", 4, proof, testStatement()); err == nil {
		t.Fatal("accept with failing verifier succeeded")
	}

	key := zknonce.Key{ClientID: "client-c", Epoch: 4, Nonce: nonce}
	rec, err := store.Lookup(ctx, key)
	if err != nil {
		t.Fatalf("lookup after failure: %v", err)
	}
	if rec.Status != zknonce.StatusReleased {
		t.Fatalf("status = %s, want released", rec.Status)
	}
	if rec.Reason != "verification_failed" {
		t.Fatalf("reason = %q, want verification_failed", rec.Reason)
	}

	// A released nonce is not reusable, even with the same proof.
	if _, err := gate.Accept(ctx, "client-c", 4, proof, testStatement()); err == nil {
		t.Fatal("accepted a released nonce")
	}

	// A fresh nonce is a fresh reservation and must succeed.
	gate.Verify = func(context.Context, []byte, *internalpkg.WeightStatement) (bool, error) {
		return true, nil
	}
	altNonce := testNonce(4)
	altProof := mustSeededProof(t, altNonce, "proof-after-release")
	if _, err := gate.Accept(ctx, "client-c", 4, altProof, testStatement()); err != nil {
		t.Fatalf("accept with fresh nonce: %v", err)
	}
}

func TestSeededNonceGate_ReservesBeforeVerify(t *testing.T) {
	ctx := context.Background()
	store := zknonce.NewMemoryStore()
	gate := NewSeededNonceGate(store)

	nonce := testNonce(5)
	key := zknonce.Key{ClientID: "client-d", Epoch: 6, Nonce: nonce}
	verifyCalls := 0
	gate.Verify = func(ctx context.Context, _ []byte, _ *internalpkg.WeightStatement) (bool, error) {
		// If the guard is bypassed or the order is wrong, this lookup fails
		// and the acceptance fails; the test would catch that.
		rec, err := store.Lookup(ctx, key)
		if err != nil || rec.Status != zknonce.StatusReserved {
			return false, errors.New("nonce was not reserved before verification")
		}
		verifyCalls++
		return true, nil
	}

	proof := mustSeededProof(t, nonce, "proof-order")
	if _, err := gate.Accept(ctx, "client-d", 6, proof, testStatement()); err != nil {
		t.Fatalf("accept with reserve-before-verify check: %v", err)
	}
	if verifyCalls != 1 {
		t.Fatalf("verify calls = %d, want 1", verifyCalls)
	}
}

func TestSeededNonceGate_RequiresIdentityAndSeededProof(t *testing.T) {
	ctx := context.Background()
	store := zknonce.NewMemoryStore()
	gate := NewSeededNonceGate(store)

	verifierCalls := 0
	gate.Verify = func(context.Context, []byte, *internalpkg.WeightStatement) (bool, error) {
		verifierCalls++
		return true, nil
	}

	nonce := testNonce(6)
	proof := mustSeededProof(t, nonce, "proof-invalid-input")
	stmt := testStatement()

	if _, err := gate.Accept(ctx, "", 7, proof, stmt); err == nil {
		t.Fatal("empty client ID accepted")
	}
	if _, err := gate.Accept(ctx, "client-e", 0, proof, stmt); err == nil {
		t.Fatal("zero epoch accepted")
	}
	if _, err := gate.Accept(ctx, "client-e", 7, []byte("NOTSEEDED"), stmt); err == nil {
		t.Fatal("non-seeded proof accepted")
	}
	if _, err := gate.Accept(ctx, "client-e", 7, proof, nil); err == nil {
		t.Fatal("nil statement accepted")
	}
	if verifierCalls != 0 {
		t.Fatalf("verifier ran %d times for invalid inputs, want 0", verifierCalls)
	}
	if st := store.Stats(); st.Size != 0 {
		t.Fatalf("store size = %d after invalid inputs, want 0", st.Size)
	}
}

func TestProcessRoundNonceStoreRequiresGuardedPath(t *testing.T) {
	agg := NewAggregator(&Config{TotalNodes: 10, HonestNodes: 10, MaliciousNodes: 0})
	agg.NonceStore = zknonce.NewMemoryStore()
	// The legacy ProcessRound must fail closed before touching this proof when
	// a nonce store is configured; it must not fall back to unguarded verify.
	agg.WeightProof = []byte("SMSD-not-a-real-proof")

	err := agg.ProcessRound(ModeHonest)
	if err == nil {
		t.Fatal("ProcessRound with a nonce store and seeded proof succeeded; expected fail-closed")
	}
	if !strings.Contains(err.Error(), "ProcessRoundWithNonce") {
		t.Fatalf("error = %v, want fail-closed message naming ProcessRoundWithNonce", err)
	}
}
