package hybrid

import (
	"strings"
	"testing"

	internalpkg "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

// These tests pin the hybrid acceptance policy so that a request-selected
// mode can never be used to downgrade what a proof set must prove.
//
// The security property under test: the built-in "STARK" back-ends
// (simulated_fri, winterfell_mock) are NOT zk-STARKs. They check a SHA-256
// hash commitment over caller-chosen content, which anyone can compute for
// themselves. A proof set whose only valid component is such a commitment
// must therefore never be accepted, under any mode.
//
// Attack shape that used to succeed:
//	invalid SNARK (128 zero bytes) + self-generated 64-byte SHA-256
//	commitment, submitted with mode="any" -> accepted=true.
//
// A sound STARK back-end (one that declares STARKAssuranceSound or
// STARKAssuranceExternal) is still allowed to satisfy acceptance on its own;
// a simulated one is not.

// forgedSTARK returns a well-formed simulated_fri proof over attacker-chosen
// content. It satisfies the simulated_fri commitment check exactly like a
// legitimate proof would, which is precisely why it must not be trusted as a
// proof of the update.
func forgedSTARK() []byte {
	return GenFRIProof([]byte("attacker chosen content padded to the minimum length!!!!!!"))
}

// invalidSNARK returns 128 bytes that are not a valid Groth16 proof.
func invalidSNARK() []byte {
	return make([]byte, 128)
}

// TestPolicySimulatedSTARKCannotSatisfyAcceptance is the core regression.
// A bogus SNARK plus a self-generated hash commitment must be rejected under
// every mode.
func TestPolicySimulatedSTARKCannotSatisfyAcceptance(t *testing.T) {
	for _, mode := range []HybridMode{ModeAny, ModePreferSNARK, ModeBoth} {
		t.Run(string(mode), func(t *testing.T) {
			res, err := VerifyHybrid(VerifyRequest{
				Mode:       mode,
				SNARKProof: invalidSNARK(),
				STARKProof: forgedSTARK(),
			})
			if err == nil {
				t.Fatalf("mode %q ACCEPTED a forged proof set: %+v", mode, res)
			}
			if res.Accepted {
				t.Fatalf("mode %q reported accepted=true for an invalid SNARK plus a forged SHA-256 commitment: %+v", mode, res)
			}
			if res.SNARKValid {
				t.Errorf("SNARKValid = true, want false")
			}
			if !strings.Contains(err.Error(), "hybrid policy") {
				t.Errorf("error = %q, want it to mention the hybrid policy rejection", err.Error())
			}
		})
	}
}

// TestPolicyModeAnyRejectsForgeableSTARKOnly covers regression (a) exactly:
// under ModeAny the simulated STARK must not satisfy acceptance.
func TestPolicyModeAnyRejectsForgeableSTARKOnly(t *testing.T) {
	res, err := VerifyHybrid(VerifyRequest{
		Mode:       ModeAny,
		SNARKProof: invalidSNARK(),
		STARKProof: forgedSTARK(),
	})
	if err == nil {
		t.Fatalf("ModeAny ACCEPTED a bogus SNARK plus a forgeable SHA-256 commitment: %+v", res)
	}
	if res.Accepted {
		t.Fatalf("ModeAny reported accepted=true: %+v", res)
	}
	t.Logf("ModeAny rejected as required: snark_valid=%v stark_valid=%v accepted=%v policy=%q verifier=%q placeholder=%v stark_assurance=%q",
		res.SNARKValid, res.STARKValid, res.Accepted, res.Policy, res.Verifier, res.VerifierPlaceholder, res.STARKAssurance)
}

// TestPolicyModePreferSNARKRejectsForgeableSTARKOnly covers regression (b):
// ModePreferSNARK must not be a synonym for ModeAny, and must not accept a
// forgeable STARK.
func TestPolicyModePreferSNARKRejectsForgeableSTARKOnly(t *testing.T) {
	res, err := VerifyHybrid(VerifyRequest{
		Mode:       ModePreferSNARK,
		SNARKProof: invalidSNARK(),
		STARKProof: forgedSTARK(),
	})
	if err == nil {
		t.Fatalf("ModePreferSNARK ACCEPTED a bogus SNARK plus a forgeable SHA-256 commitment: %+v", res)
	}
	if res.Accepted {
		t.Fatalf("ModePreferSNARK reported accepted=true: %+v", res)
	}
	if res.Policy != string(ModePreferSNARK) {
		t.Errorf("Policy = %q, want %q", res.Policy, ModePreferSNARK)
	}
	t.Logf("ModePreferSNARK rejected as required: snark_valid=%v stark_valid=%v accepted=%v", res.SNARKValid, res.STARKValid, res.Accepted)
}

// TestPolicyModeBothStillRequiresSNARK covers regression (c): ModeBoth keeps
// requiring both sides, so an invalid SNARK is still fatal.
func TestPolicyModeBothStillRequiresSNARK(t *testing.T) {
	res, err := VerifyHybrid(VerifyRequest{
		Mode:       ModeBoth,
		SNARKProof: invalidSNARK(),
		STARKProof: forgedSTARK(),
	})
	if err == nil {
		t.Fatalf("ModeBoth ACCEPTED an invalid SNARK: %+v", res)
	}
	if res.Accepted {
		t.Fatalf("ModeBoth reported accepted=true with an invalid SNARK: %+v", res)
	}
	if !strings.Contains(err.Error(), `hybrid policy "both" rejected proof set`) {
		t.Errorf("error = %q, want the both-policy rejection", err.Error())
	}
}

// TestPolicyPreferSNARKPrefersSNARKOverSTARK shows ModePreferSNARK is no
// longer a synonym for ModeAny: when a SNARK proof IS supplied, the SNARK
// result decides and the STARK side is never used to rescue a failing SNARK.
func TestPolicyPreferSNARKPrefersSNARKOverSTARK(t *testing.T) {
	res, err := VerifyHybrid(VerifyRequest{
		Mode:       ModePreferSNARK,
		SNARKProof: invalidSNARK(),
		STARKProof: forgedSTARK(),
	})
	if err == nil || res.Accepted {
		t.Fatalf("ModePreferSNARK downgraded to the STARK side: err=%v result=%+v", err, res)
	}
	if res.AcceptedBy != "" {
		t.Errorf("AcceptedBy = %q, want empty for a rejected proof set", res.AcceptedBy)
	}
}

// TestPolicyPreferSNARKUsesSNARKWhenValid shows the preferred path: a valid
// SNARK alone decides the proof set, and the result records that the SNARK
// was the accepting back-end.
func TestPolicyPreferSNARKUsesSNARKWhenValid(t *testing.T) {
	snarkProof, snarkCommitment := circuitSNARKFixture(t)
	res, err := VerifyHybrid(VerifyRequest{
		Mode:       ModePreferSNARK,
		SNARKProof: snarkProof,
		Commitment: snarkCommitment,
	})
	if err != nil {
		t.Fatalf("VerifyHybrid: %v", err)
	}
	if !res.Accepted {
		t.Fatalf("Accepted = false, want true for a valid SNARK-only proof set: %+v", res)
	}
	if res.AcceptedBy != "snark" {
		t.Errorf("AcceptedBy = %q, want %q", res.AcceptedBy, "snark")
	}
}

// TestPolicyValidSNARKOnlySetIsAccepted covers regression (d): a genuinely
// valid SNARK-only proof set is accepted, while the retired content-free
// genesisVK identity is rejected. The valid case uses the real,
// circuit-bound DataCommitmentCircuit proof.
func TestPolicyValidSNARKOnlySetIsAccepted(t *testing.T) {
	t.Run("retired genesisVK proof is rejected", func(t *testing.T) {
		// Regression: the content-free identity must not satisfy a hybrid
		// policy even when the policy would otherwise accept a SNARK.
		res, err := VerifyHybrid(VerifyRequest{
			Mode:       ModeAny,
			SNARKProof: internalpkg.GenesisProofBytes(),
		})
		if err == nil {
			t.Fatalf("expected rejection, got %+v", res)
		}
		if res.Accepted || res.SNARKValid {
			t.Fatalf("retired genesisVK proof must not be accepted: %+v", res)
		}
	})

	t.Run("circuit-bound DataCommitmentCircuit proof", func(t *testing.T) {
		preimage := internalpkg.DataCommitmentDigest([]byte("hybrid-policy-valid-snark"))
		proofBytes, commitment, err := internalpkg.ProveDataCommitment(preimage)
		if err != nil {
			t.Fatalf("ProveDataCommitment: %v", err)
		}

		res, err := VerifyHybrid(VerifyRequest{
			Mode:       ModeAny,
			SNARKProof: proofBytes,
			Commitment: "0x" + commitment.Text(16),
		})
		if err != nil {
			t.Fatalf("VerifyHybrid: %v", err)
		}
		if !res.Accepted || !res.SNARKValid {
			t.Fatalf("expected a genuine circuit-bound SNARK-only proof set to be accepted: %+v", res)
		}
		if res.VerifierPlaceholder {
			t.Errorf("VerifierPlaceholder = true, want false for the circuit-bound verifier")
		}
		if res.AcceptedBy != "snark" {
			t.Errorf("AcceptedBy = %q, want %q", res.AcceptedBy, "snark")
		}
	})
}

// TestPolicyForgedSTARKIsReportedAsSimulated covers regression (e): the
// forged STARK must remain DETECTABLE and reportable as simulated so callers
// can log and alert on it.
func TestPolicyForgedSTARKIsReportedAsSimulated(t *testing.T) {
	res, err := VerifyHybrid(VerifyRequest{
		Mode:       ModeAny,
		SNARKProof: invalidSNARK(),
		STARKProof: forgedSTARK(),
	})
	if err == nil {
		t.Fatalf("expected rejection, got %+v", res)
	}
	if !res.STARKValid {
		t.Fatalf("STARKValid = false: the simulated commitment check itself must still report its result so the forgery is observable")
	}
	if res.STARKAssurance != STARKAssuranceSimulated {
		t.Errorf("STARKAssurance = %q, want %q", res.STARKAssurance, STARKAssuranceSimulated)
	}
	if !res.STARKSimulated {
		t.Error("STARKSimulated = false, want true")
	}
	if res.STARKBackend != "simulated_fri" {
		t.Errorf("STARKBackend = %q, want simulated_fri", res.STARKBackend)
	}
	// The rejection error must name the simulated nature of the back-end so
	// operators reading logs are not told a zk-STARK was checked.
	if !strings.Contains(err.Error(), "simulated") {
		t.Errorf("error = %q, want it to report the STARK back-end as simulated", err.Error())
	}
}

// TestPolicyWinterfellMockIsAlsoSimulated pins that the other built-in
// hash-commitment back-end is treated the same way.
func TestPolicyWinterfellMockIsAlsoSimulated(t *testing.T) {
	proof := GenWinterfellProof([]byte("attacker chosen winterfell-style transcript"))
	res, err := VerifyHybrid(VerifyRequest{
		Mode:         ModeAny,
		SNARKProof:   invalidSNARK(),
		STARKProof:   proof,
		STARKBackend: "winterfell_mock",
	})
	if err == nil || res.Accepted {
		t.Fatalf("winterfell_mock must not satisfy acceptance on its own: err=%v result=%+v", err, res)
	}
	if res.STARKAssurance != STARKAssuranceSimulated {
		t.Errorf("STARKAssurance = %q, want %q", res.STARKAssurance, STARKAssuranceSimulated)
	}
	if !res.STARKSimulated {
		t.Error("STARKSimulated = false, want true")
	}
}

// TestPolicySoundSTARKBackendCanStillSatisfyAcceptance proves the fix is not
// a blanket ban on the STARK side: a back-end that declares real soundness
// may still carry a proof set on its own.
func TestPolicySoundSTARKBackendCanStillSatisfyAcceptance(t *testing.T) {
	RegisterSTARKBackend(soundSTARKVerifier{})
	defer RegisterSTARKBackend(fakeSTARKVerifier{name: "policy_sound_backend", ok: false})

	res, err := VerifyHybrid(VerifyRequest{
		Mode:         ModeAny,
		SNARKProof:   invalidSNARK(),
		STARKProof:   []byte("proof handled by the sound backend"),
		STARKBackend: "policy_sound_backend",
	})
	if err != nil {
		t.Fatalf("VerifyHybrid: %v", err)
	}
	if !res.Accepted {
		t.Fatalf("Accepted = false, want true for a sound STARK back-end: %+v", res)
	}
	if res.AcceptedBy != "stark" {
		t.Errorf("AcceptedBy = %q, want %q", res.AcceptedBy, "stark")
	}
	if res.STARKAssurance != STARKAssuranceSound {
		t.Errorf("STARKAssurance = %q, want %q", res.STARKAssurance, STARKAssuranceSound)
	}
	if res.STARKSimulated {
		t.Error("STARKSimulated = true, want false for a sound back-end")
	}
}

// TestPolicyUndeclaredBackendFailsClosed checks that a back-end which does
// not declare its assurance is treated as unsound.
func TestPolicyUndeclaredBackendFailsClosed(t *testing.T) {
	RegisterSTARKBackend(fakeSTARKVerifier{name: "policy_undeclared_backend", ok: true})
	defer RegisterSTARKBackend(fakeSTARKVerifier{name: "policy_undeclared_backend", ok: false})

	res, err := VerifyHybrid(VerifyRequest{
		Mode:         ModeAny,
		SNARKProof:   invalidSNARK(),
		STARKProof:   []byte("anything"),
		STARKBackend: "policy_undeclared_backend",
	})
	if err == nil || res.Accepted {
		t.Fatalf("an undeclared (unsound) STARK back-end must not satisfy acceptance: err=%v result=%+v", err, res)
	}
	if res.STARKAssurance != STARKAssuranceUnspecified {
		t.Errorf("STARKAssurance = %q, want %q", res.STARKAssurance, STARKAssuranceUnspecified)
	}
}

// TestPolicyPreferSNARKFallsBackToSoundSTARK shows the defined fallback: with
// NO SNARK proof supplied at all, ModePreferSNARK may still accept on a sound
// STARK back-end. A simulated back-end still cannot.
func TestPolicyPreferSNARKFallsBackToSoundSTARK(t *testing.T) {
	RegisterSTARKBackend(soundSTARKVerifier{})
	defer RegisterSTARKBackend(fakeSTARKVerifier{name: "policy_sound_backend", ok: false})

	res, err := VerifyHybrid(VerifyRequest{
		Mode:         ModePreferSNARK,
		STARKProof:   []byte("proof handled by the sound backend"),
		STARKBackend: "policy_sound_backend",
	})
	if err != nil {
		t.Fatalf("VerifyHybrid: %v", err)
	}
	if !res.Accepted {
		t.Fatalf("Accepted = false, want true: with no SNARK supplied a sound STARK back-end is the fallback: %+v", res)
	}
	if res.AcceptedBy != "stark" {
		t.Errorf("AcceptedBy = %q, want %q", res.AcceptedBy, "stark")
	}

	// Same request against the simulated default back-end: rejected.
	res, err = VerifyHybrid(VerifyRequest{
		Mode:       ModePreferSNARK,
		STARKProof: forgedSTARK(),
	})
	if err == nil || res.Accepted {
		t.Fatalf("a simulated STARK must not satisfy the ModePreferSNARK fallback: err=%v result=%+v", err, res)
	}
}

// soundSTARKVerifier is a stand-in for a real zk-STARK back-end: it declares
// STARKAssuranceSound, so it may satisfy an acceptance policy on its own.
type soundSTARKVerifier struct{}

func (soundSTARKVerifier) BackendName() string { return "policy_sound_backend" }
func (soundSTARKVerifier) Assurance() string   { return STARKAssuranceSound }
func (soundSTARKVerifier) Verify([]byte) (bool, error) {
	return true, nil
}

// TestStarkAssuranceClassification pins the assurance classification of the
// built-in back-ends and the fail-closed default.
func TestStarkAssuranceClassification(t *testing.T) {
	cases := []struct {
		verifier STARKVerifier
		want     string
	}{
		{friVerifier{}, STARKAssuranceSimulated},
		{winterfellVerifier{}, STARKAssuranceSimulated},
		{externalCommandVerifier{}, STARKAssuranceExternal},
		{soundSTARKVerifier{}, STARKAssuranceSound},
		// A back-end that declares nothing is unspecified, never sound.
		{fakeSTARKVerifier{name: "x", ok: true}, STARKAssuranceUnspecified},
	}
	for _, tc := range cases {
		if got := starkAssuranceOf(tc.verifier); got != tc.want {
			t.Errorf("starkAssuranceOf(%T) = %q, want %q", tc.verifier, got, tc.want)
		}
	}

	for _, assurance := range []string{STARKAssuranceSound, STARKAssuranceExternal} {
		if !starkAcceptanceCapable(assurance) {
			t.Errorf("starkAcceptanceCapable(%q) = false, want true", assurance)
		}
	}
	for _, assurance := range []string{STARKAssuranceSimulated, STARKAssuranceUnspecified, "", "bogus"} {
		if starkAcceptanceCapable(assurance) {
			t.Errorf("starkAcceptanceCapable(%q) = true, want false", assurance)
		}
	}
}
