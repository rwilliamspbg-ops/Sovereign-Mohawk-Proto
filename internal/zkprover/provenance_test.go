package zkprover

import (
	"context"
	"strings"
	"testing"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/zkprovenance"
)

// The provenance gate must run before the prover is touched. Using a nil
// prover makes the two outcomes distinguishable: in production the caller
// gets the fail-closed provenance error; in dev it reaches the nil-prover
// guard.
func TestProduceWeightProofFailsClosedOnDevSetupInProduction(t *testing.T) {
	t.Setenv(zkprovenance.EnvProductionMode, "1")
	_, _, err := ProduceWeightProof(context.Background(), nil, PublicInputs{}, PrivateInputs{})
	if err == nil {
		t.Fatal("production mode produced a proof with a single_party_dev setup provenance")
	}
	if !strings.Contains(err.Error(), "FAIL CLOSED") || !strings.Contains(err.Error(), string(zkprovenance.SinglePartyDev)) {
		t.Fatalf("expected a fail-closed provenance error, got %v", err)
	}
}

func TestProduceWeightProofDevModeReachesProver(t *testing.T) {
	t.Setenv(zkprovenance.EnvProductionMode, "")
	if zkprovenance.IsProductionMode() {
		t.Skip("built with the production tag; dev-mode gate cannot be exercised")
	}
	_, _, err := ProduceWeightProof(context.Background(), nil, PublicInputs{}, PrivateInputs{})
	if err == nil || !strings.Contains(err.Error(), "nil prover") {
		t.Fatalf("dev mode should reach the nil-prover check, got %v", err)
	}
}
