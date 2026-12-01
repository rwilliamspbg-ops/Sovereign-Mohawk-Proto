package zkprovenance

import (
	"strings"
	"testing"
)

func TestProvenanceVocabulary(t *testing.T) {
	for _, p := range []Provenance{SinglePartyDev, MPCPase2, UniversalSRS} {
		if !p.Valid() {
			t.Fatalf("documented provenance %q reported invalid", p)
		}
	}
	for _, p := range []Provenance{"", "mpc", "MPC_PHASE2", "trusted"} {
		if p.Valid() {
			t.Fatalf("undocumented provenance %q reported valid", p)
		}
	}
	if SinglePartyDev.ProductionSafe() {
		t.Fatal("single_party_dev must never be production-safe")
	}
	if !MPCPase2.ProductionSafe() || !UniversalSRS.ProductionSafe() {
		t.Fatal("real-ceremony provenances must be production-safe")
	}
}

func TestValidateForProductionFailsClosedForDevKey(t *testing.T) {
	t.Setenv(EnvProductionMode, "1")
	err := ValidateForProduction("weight-update-circuit-seeded", SinglePartyDev)
	if err == nil {
		t.Fatal("production mode accepted single_party_dev; expected fail closed")
	}
	if !strings.Contains(err.Error(), "FAIL CLOSED") {
		t.Fatalf("error should say FAIL CLOSED, got %v", err)
	}

	// The same key is allowed in a dev process: no gate means no claim of
	// production security, and the lazy setup path keeps working.
	t.Setenv(EnvProductionMode, "")
	if err := ValidateForProduction("weight-update-circuit-seeded", SinglePartyDev); err != nil {
		t.Fatalf("dev mode rejected dev key: %v", err)
	}
}

func TestValidateForProductionAcceptsRealCeremonyValues(t *testing.T) {
	t.Setenv(EnvProductionMode, "true")
	for _, p := range []Provenance{MPCPase2, UniversalSRS} {
		if err := ValidateForProduction("weight-update-circuit-seeded", p); err != nil {
			t.Fatalf("production rejected %q: %v", p, err)
		}
	}
	if err := ValidateForProduction("weight-update-circuit-seeded", "unknown"); err == nil {
		t.Fatal("unknown provenance accepted")
	}
}

func TestStatusDerivesProductionSafety(t *testing.T) {
	dev := NewStatus("weight-update-circuit-seeded", "WeightUpdateCircuitSeeded", SinglePartyDev, false)
	if dev.ProductionSafe || dev.SetupProvenance != SinglePartyDev {
		t.Fatalf("bad dev status: %+v", dev)
	}
	placeholder := NewStatus("genesisVK", "", SinglePartyDev, true)
	if !placeholder.Placeholder || placeholder.ProductionSafe {
		t.Fatalf("bad placeholder status: %+v", placeholder)
	}
	t.Setenv(EnvProductionMode, "1")
	if err := placeholder.ValidateProduction(); err == nil {
		t.Fatal("placeholder verifier must fail closed in production")
	}
}
