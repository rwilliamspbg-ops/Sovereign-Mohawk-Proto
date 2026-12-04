package batch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	internalpkg "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/metrics"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/zknonce"
)

// SeededNonceGate enforces one-time acceptance of seeded weight proofs. It is
// the production acceptance boundary for Aggregator.ProcessRoundWithNonce.
//
// Lifecycle: reserve before verification, commit only after the proof verifies,
// and release a reservation on any definitive failure. A committed nonce is
// bound to the SHA-256 of the exact encoded proof; a repeat of the same proof is
// idempotent, while a different proof for the same key is a replay.
type SeededNonceGate struct {
	Store zknonce.Store

	// Verify verifies the encoded proof against the expected statement. It
	// defaults to the repository verifier and is injectable for lifecycle
	// tests that do not run a 30-second trusted setup. Production callers must
	// use the default verifier; do not substitute a hash-based or unsigned check.
	Verify func(ctx context.Context, proof []byte, statement *internalpkg.WeightStatement) (bool, error)
}

// NewSeededNonceGate returns a gate backed by store. The store must be a
// linearizable, durable ledger (see docs/ZK_NONCE_LIFECYCLE_POLICY.md).
func NewSeededNonceGate(store zknonce.Store) *SeededNonceGate {
	return &SeededNonceGate{Store: store, Verify: verifySeededProof}
}

func verifySeededProof(_ context.Context, proof []byte, statement *internalpkg.WeightStatement) (bool, error) {
	if statement == nil {
		return internalpkg.VerifyWeightProof(proof)
	}
	return internalpkg.VerifyWeightProofAgainst(proof, *statement)
}

// Accept verifies proof and commits its nonce. It fails closed when the store,
// authenticated client ID, epoch, seeded proof, or expected statement is
// missing. On verification or commit failure it releases the reservation; a
// released nonce is not reusable. A repeat of the same committed proof is
// idempotent and does not re-verify or re-reserve.
func (g *SeededNonceGate) Accept(ctx context.Context, clientID string, epoch uint64, proof []byte, statement *internalpkg.WeightStatement) (zknonce.Record, error) {
	if g == nil || g.Store == nil {
		return zknonce.Record{}, errors.New("batch: nonce store is required")
	}
	if strings.TrimSpace(clientID) == "" {
		return zknonce.Record{}, errors.New("batch: authenticated client ID is required")
	}
	if epoch == 0 {
		return zknonce.Record{}, errors.New("batch: epoch is required")
	}
	if len(proof) < 4 || string(proof[:4]) != "SMSD" {
		return zknonce.Record{}, errors.New("batch: proof is not a seeded proof")
	}
	if statement == nil {
		return zknonce.Record{}, errors.New("batch: expected statement is required")
	}

	_, decoded, err := internalpkg.DecodeWeightSeededProof(proof)
	if err != nil {
		return zknonce.Record{}, fmt.Errorf("batch: decode seeded proof: %w", err)
	}
	nonce, err := zknonce.NonceFromField(decoded.RoundNonce)
	if err != nil {
		return zknonce.Record{}, fmt.Errorf("batch: invalid seeded nonce: %w", err)
	}
	key := zknonce.Key{ClientID: clientID, Epoch: epoch, Nonce: nonce}
	if err := key.Valid(); err != nil {
		return zknonce.Record{}, err
	}
	proofHash := sha256.Sum256(proof)

	// Idempotent retry: a committed key with the same proof hash is already
	// accepted. Do not verify or reserve again.
	if rec, err := g.Store.Lookup(ctx, key); err == nil {
		switch rec.Status {
		case zknonce.StatusCommitted:
			if rec.ProofHash == proofHash {
				metrics.ObserveNonceLifecycle("idempotent")
				return rec, nil
			}
			metrics.ObserveNonceLifecycle("replay")
			return zknonce.Record{}, fmt.Errorf("batch: nonce already committed with a different proof: %w", zknonce.ErrReplay)
		case zknonce.StatusReserved:
			metrics.ObserveNonceLifecycle("replay")
			return zknonce.Record{}, fmt.Errorf("batch: nonce already reserved: %w", zknonce.ErrReplay)
		}
	}

	token, err := zknonce.NewGuard(g.Store).Begin(ctx, clientID, epoch, nonce)
	if err != nil {
		metrics.ObserveNonceLifecycle("rejected")
		return zknonce.Record{}, err
	}

	committed := false
	defer func() {
		if committed {
			return
		}
		if relErr := token.Release(context.Background(), "verification_failed"); relErr != nil {
			log.Printf("WARN: nonce release failed client=%s epoch=%d nonce_hash=%s proof_hash=%s: %v",
				shortClientID(clientID), epoch, shortHash(nonce[:]), shortHash(proofHash[:]), relErr)
			metrics.ObserveNonceRelease("error")
			return
		}
		metrics.ObserveNonceRelease("verification_failed")
	}()

	verify := g.Verify
	if verify == nil {
		verify = verifySeededProof
	}
	ok, err := verify(ctx, proof, statement)
	if err != nil || !ok {
		metrics.ObserveNonceLifecycle("rejected")
		if err == nil {
			err = errors.New("seeded proof verification failed")
		}
		return zknonce.Record{}, fmt.Errorf("batch: seeded proof verification failed: %w", err)
	}
	if err := token.Commit(ctx, proofHash); err != nil {
		metrics.ObserveNonceLifecycle("rejected")
		return zknonce.Record{}, fmt.Errorf("batch: commit nonce: %w", err)
	}
	committed = true
	metrics.ObserveNonceLifecycle("committed")
	return token.Record(), nil
}

// ProcessRoundWithNonce is the production acceptance path for a seeded weight
// proof. clientID and epoch must come from the authenticated request/connection;
// they are never read from the proof and must not be invented. The method
// reserves the nonce, verifies the proof, commits it, and then runs the normal
// round bookkeeping. The unguarded ProcessRound fails closed when a nonce store
// is configured and a seeded proof is present.
func (a *Aggregator) ProcessRoundWithNonce(ctx context.Context, clientID string, epoch uint64, mode Mode) error {
	if a.NonceStore == nil {
		return errors.New("batch: nonce store is required for ProcessRoundWithNonce")
	}
	if a.WeightProof == nil {
		return errors.New("batch: weight proof is required")
	}
	if len(a.WeightProof) < 4 || string(a.WeightProof[:4]) != "SMSD" {
		return errors.New("batch: weight proof is not seeded")
	}
	if a.WeightStatement == nil {
		return errors.New("batch: expected weight statement is required")
	}
	if err := a.acceptSeededProof(ctx, clientID, epoch); err != nil {
		return err
	}
	a.nonceVerified = true
	defer func() { a.nonceVerified = false }()
	return a.ProcessRoundContext(ctx, mode)
}

func (a *Aggregator) acceptSeededProof(ctx context.Context, clientID string, epoch uint64) error {
	if a.NonceStore == nil {
		return errors.New("batch: nonce store is required")
	}
	gate := NewSeededNonceGate(a.NonceStore)
	if _, err := gate.Accept(ctx, clientID, epoch, a.WeightProof, a.WeightStatement); err != nil {
		return err
	}
	return nil
}

func shortClientID(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:8])
}

func shortHash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// verifyWeightProof runs the repository's existing weight-circuit verification,
// preserving the setup-provenance and proof-verification metrics. It is shared
// by the legacy ProcessRound path and the nonce-gated path so verification
// semantics do not drift.
func (a *Aggregator) verifyWeightProof() error {
	weightStatus := internalpkg.WeightVerifierStatus()
	if len(a.WeightProof) >= 4 && string(a.WeightProof[:4]) == "SMSD" {
		weightStatus = internalpkg.WeightSeededVerifierStatus()
	}
	if err := weightStatus.ValidateProduction(); err != nil {
		metrics.ObserveZKSetupRejection(weightStatus.Verifier, weightStatus.SetupProvenance)
		return err
	}
	var ok bool
	var err error
	proofStart := time.Now()
	if a.WeightStatement != nil {
		ok, err = internalpkg.VerifyWeightProofAgainst(a.WeightProof, *a.WeightStatement)
	} else {
		ok, err = internalpkg.VerifyWeightProof(a.WeightProof)
	}
	metrics.ObserveProofVerification("weight-update-circuit", err == nil && ok,
		float64(time.Since(proofStart).Microseconds())/1000.0)
	if err != nil || !ok {
		return fmt.Errorf("zk weight circuit attestation failure: %v", err)
	}
	return nil
}
