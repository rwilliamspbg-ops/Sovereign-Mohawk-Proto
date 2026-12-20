// @notice: Implements Byzantine Fault Tolerance for Sovereign Map.
// @proof: /proofs/communication.md#Theorem-1-Byzantine-Resilience
package batch

import (
	"context"
	"fmt"
	"math/big"
	"os"
	"time"

	internalpkg "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/hva"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/metrics"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/proofs"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/tpm"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/zknonce"
)

type Mode int

const (
	ModeHonest Mode = iota
	ModeByzantineMix
)

type Config struct {
	TotalNodes       int
	HonestNodes      int
	MaliciousNodes   int
	RedundancyFactor int
}

type Aggregator struct {
	Config        *Config
	Verifier      *proofs.Verifier
	Verified      bool // Restored for simulation tracking
	FilteredCount int  // Restored for simulation tracking

	// nonceVerified is set by ProcessRoundWithNonce after the nonce gate has
	// reserved, verified, and committed the proof, so the bookkeeping pass can
	// skip re-verification. It is not part of the public/serialized state.
	nonceVerified bool

	// WeightProof, when non-nil, makes ProcessRound verify the round's
	// WeightUpdateCircuit proof (internal.VerifyWeightProof[Against]) —
	// a Groth16 proof bound to the model hashes, dataset commitment, norm
	// bound, DP epsilon, update hash and the gradient/noise witness.
	// WeightStatement, when set, additionally requires the proof's embedded
	// public statement to equal it.
	WeightProof     []byte
	WeightStatement *internalpkg.WeightStatement

	// GradientCommitment/GradientProof use the context-bound
	// DataCommitmentCircuit path (internal.VerifyDataCommitmentRequest),
	// which binds the proof to Round/Tier. Prefer WeightProof: the
	// weight-circuit proof binds the full update; this path is the
	// gradient-commitment compatibility path.
	GradientCommitment *big.Int
	GradientProof      []byte
	Round              uint64
	Tier               uint64

	// NonceStore, when non-nil, requires seeded proofs to go through
	// ProcessRoundWithNonce. The caller supplies the authenticated client ID
	// and epoch to that method; the aggregator never infers identity.
	NonceStore zknonce.Store
}

// NewAggregator initializes the aggregator for the simulation.
func NewAggregator(cfg *Config) *Aggregator {
	return &Aggregator{
		Config:   cfg,
		Verifier: &proofs.Verifier{},
	}
}

// ProcessRound is the legacy compatibility entry point. When a nonce store is
// configured and a seeded proof is present, it fails closed and requires
// ProcessRoundWithNonce.
func (a *Aggregator) ProcessRound(mode Mode) error {
	return a.ProcessRoundContext(context.Background(), mode)
}

// ProcessRoundContext is ProcessRound with a request context for the nonce
// ledger. It preserves the legacy behavior when NonceStore is nil.
func (a *Aggregator) ProcessRoundContext(ctx context.Context, mode Mode) (err error) {
	start := time.Now()
	scenario := fedAvgScenarioLabel(mode)
	tier := fedAvgTierLabel(a.Config.TotalNodes)
	received := int64(a.Config.TotalNodes)
	aggregated := int64(a.Config.HonestNodes)
	filtered := int64(0)

	defer func() {
		durationSec := time.Since(start).Seconds()
		if durationSec <= 0 {
			durationSec = 0.000001
		}

		metrics.ObserveFedAvgRoundDuration(scenario, tier, durationSec)
		metrics.ObserveFedAvgParticipation(scenario, tier, clamp01(float64(a.Config.HonestNodes)/float64(maxInt(1, a.Config.TotalNodes))))
		metrics.ObserveFedAvgStragglers(scenario, tier, a.Config.MaliciousNodes, a.Config.TotalNodes)
		metrics.ObserveFedAvgGradients(scenario, tier, received, aggregated)
		metrics.ObserveFedAvgByzantineFiltered(scenario, tier, filtered)
		metrics.ObserveFedAvgGradientThroughput(scenario, tier, float64(aggregated)/durationSec)

		latencyMs := durationSec * 1000.0
		metrics.ObserveFedAvgRoundLatency(scenario, tier, latencyMs, latencyMs, latencyMs)
		metrics.ObserveFedAvgGradientNorms(scenario, tier, 0.1, 0.5, 1.0)
	}()

	a.Verified = false
	a.FilteredCount = 0

	if a.NonceStore != nil && a.WeightProof != nil && !a.nonceVerified {
		return fmt.Errorf("batch: seeded proof requires ProcessRoundWithNonce when a nonce store is configured")
	}

	// Export the honest setup provenance of each zk verifier every round.
	// This is a setup-story label (single_party_dev today, never a claimed
	// ceremony), not a latency or soundness measurement.
	for _, status := range internalpkg.ZKVerifierStatuses() {
		metrics.ObserveZKSetupProvenance(status)
	}

	honestNodes := a.Config.HonestNodes
	metrics.ObserveConsensus("batch-round", honestNodes, a.Config.TotalNodes)
	if _, err := tpm.VerifyByzantineResilience(a.Config.TotalNodes, a.Config.MaliciousNodes); err != nil {
		return err
	}
	plan, err := hva.BuildPlan(a.Config.TotalNodes, maxInt(1, a.Config.RedundancyFactor))
	if err != nil {
		return err
	}
	metrics.ObserveHVALevels("batch-round", len(plan.Levels))

	// When a gradient commitment is supplied, verify the round's proof against
	// it using the MiMC data-commitment circuit verifier (real Groth16 over a
	// compiled R1CS). Otherwise fall back to the legacy SHA-256-of-empty
	// baseline check, preserving existing behavior.
	if a.WeightProof != nil {
		if a.nonceVerified {
			// The nonce gate verified and committed the proof.
		} else if err := a.verifyWeightProof(); err != nil {
			return err
		}
	} else if a.GradientCommitment != nil {
		commitStatus := internalpkg.DataCommitmentVerifierStatus()
		if err := commitStatus.ValidateProduction(); err != nil {
			metrics.ObserveZKSetupRejection(commitStatus.Verifier, commitStatus.SetupProvenance)
			return err
		}
		ok, err := internalpkg.VerifyDataCommitmentRequest(a.GradientProof, a.GradientCommitment, &a.Round, &a.Tier)
		if err != nil || !ok {
			return fmt.Errorf("zk circuit attestation failure: %v", err)
		}
	} else {
		// Legacy empty-proof baseline is retained only for backward
		// compatibility and is disabled by default. Operators/tests that
		// still need it must opt in explicitly via the environment.
		genesisStatus := internalpkg.GenesisVKVerifierStatus()
		if err := genesisStatus.ValidateProduction(); err != nil {
			metrics.ObserveZKSetupRejection(genesisStatus.Verifier, genesisStatus.SetupProvenance)
			return err
		}
		if os.Getenv("MOHAWK_ALLOW_LEGACY_ATTESTATION") != "1" {
			return fmt.Errorf("zk attestation failure: gradient commitment required (legacy empty-proof fallback disabled)")
		}

		// Baseline SHA256 for an empty proof (prototype default)
		expected := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
		salt := [32]byte{}

		if a.Verifier == nil {
			a.Verifier = &proofs.Verifier{}
		}

		isValid, err := a.Verifier.VerifyProof(expected, []byte(""), salt)
		if err != nil || !isValid {
			return fmt.Errorf("attestation failure: %v", err)
		}
	}

	// Update simulation tracking fields
	if mode == ModeByzantineMix {
		a.FilteredCount = a.Config.MaliciousNodes
		filtered = int64(a.FilteredCount)
	}
	a.Verified = true

	return nil
}

func fedAvgScenarioLabel(mode Mode) string {
	if mode == ModeByzantineMix {
		return "byzantine_mix"
	}
	return "honest"
}

func fedAvgTierLabel(totalNodes int) string {
	switch {
	case totalNodes >= 10000:
		return "10k"
	case totalNodes >= 5000:
		return "5k"
	case totalNodes >= 3000:
		return "3k"
	case totalNodes >= 1500:
		return "1500"
	default:
		return "sub1500"
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func maxInt(a int, b int) int {
	if a > b {
		return a
	}
	return b
}
