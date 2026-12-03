package hybrid

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	internalpkg "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

// ProofScheme identifies supported proof systems.
type ProofScheme string

const (
	SchemeSNARK ProofScheme = "snark"
	SchemeSTARK ProofScheme = "stark"
)

// HybridMode controls how SNARK/STARK are combined.
type HybridMode string

const (
	// ModeAny accepts when at least one back-end produces a sound
	// verification. The SNARK side counts whenever it verifies. The STARK
	// side counts only when the selected STARK back-end provides genuine
	// proof soundness (STARKAssuranceSound or STARKAssuranceExternal); a
	// simulated hash-commitment back-end (simulated_fri, winterfell_mock)
	// can never satisfy acceptance on its own.
	ModeAny HybridMode = "any"
	// ModeBoth requires both back-ends to verify: the SNARK must verify and
	// the STARK back-end must report the proof as valid. This is the
	// strongest policy; it is unchanged by the simulated-STARK hardening
	// because the STARK conjunct is required, not sufficient.
	ModeBoth HybridMode = "both"
	// ModePreferSNARK prefers the SNARK: if the SNARK verifies, the SNARK
	// result decides and the proof set is accepted. The STARK back-end is
	// used only as a fallback, and only when no SNARK proof was supplied at
	// all and the STARK back-end is sound. A supplied-but-invalid SNARK is
	// never downgraded to the STARK side, and a simulated STARK never
	// satisfies acceptance on its own.
	ModePreferSNARK HybridMode = "prefer_snark"
)

// STARK assurance classes. They describe how much cryptographic assurance a
// STARK back-end actually provides for the proofs it accepts.
//
// The default STARK back-ends in this package are DEVELOPMENT SIMULATIONS:
// simulated_fri and winterfell_mock check a SHA-256 hash commitment that any
// party can compute for itself. They prove nothing about the statement, so
// they are reported as simulated and are not allowed to satisfy a hybrid
// acceptance policy on their own.
const (
	// STARKAssuranceSound means the back-end verifies real zk-STARK proofs
	// with genuine soundness.
	STARKAssuranceSound = "sound"
	// STARKAssuranceExternal means the back-end delegates verification to an
	// operator-configured external verifier binary. Trust in that verifier
	// is the operator's, not the requester's.
	STARKAssuranceExternal = "external"
	// STARKAssuranceSimulated means the back-end only checks a hash
	// commitment over attacker-chosen content. It provides no proof of the
	// statement and cannot satisfy acceptance on its own.
	STARKAssuranceSimulated = "simulated"
	// STARKAssuranceUnspecified means the back-end does not declare its
	// assurance. Undeclared back-ends are treated as unsound (fail closed).
	STARKAssuranceUnspecified = "unspecified"
)

// STARKAssuranceProvider is the optional interface a STARK back-end
// implements to declare the assurance it provides. Back-ends that do not
// implement it are reported as STARKAssuranceUnspecified and are treated as
// unsound, so registering a new back-end can never silently widen what a
// proof set needs in order to be accepted.
type STARKAssuranceProvider interface {
	// Assurance returns one of the STARKAssurance* classes.
	Assurance() string
}

// starkAssuranceOf reports the assurance class of a STARK back-end. It
// fails closed: an undeclared back-end is reported as unspecified and is
// never sound enough to satisfy acceptance on its own.
func starkAssuranceOf(verifier STARKVerifier) string {
	if provider, ok := verifier.(STARKAssuranceProvider); ok {
		switch assurance := provider.Assurance(); assurance {
		case STARKAssuranceSound, STARKAssuranceExternal, STARKAssuranceSimulated:
			return assurance
		default:
			return STARKAssuranceUnspecified
		}
	}
	return STARKAssuranceUnspecified
}

// starkAcceptanceCapable reports whether a STARK back-end of the given
// assurance class may satisfy a hybrid acceptance policy by itself.
func starkAcceptanceCapable(assurance string) bool {
	return assurance == STARKAssuranceSound || assurance == STARKAssuranceExternal
}

// STARKAcceptanceCapable reports whether a STARK assurance class (one of the
// STARKAssurance* values) is strong enough to satisfy a hybrid acceptance
// policy on its own. It is exported so server-side callers can apply the
// same rule the verifier applies when they bind a policy to a request.
func STARKAcceptanceCapable(assurance string) bool {
	return starkAcceptanceCapable(assurance)
}

// VerifyRequest defines a hybrid proof verification operation.
type VerifyRequest struct {
	Mode         HybridMode `json:"mode"`
	SNARKProof   []byte     `json:"snark_proof"`
	STARKProof   []byte     `json:"stark_proof"`
	STARKBackend string     `json:"stark_backend"`
	// Commitment is an optional hex-encoded (optionally 0x-prefixed) real
	// per-round Groth16 commitment (see internal/zksnark_circuit_verifier.go).
	// When present, SNARK verification runs against that commitment via the
	// real DataCommitmentCircuit instead of the legacy fixed genesis
	// identity — see internalpkg.ParseCommitmentHex for parsing semantics.
	Commitment string `json:"commitment,omitempty"`
}

// VerifyResult reports per-scheme status and final policy decision.
type VerifyResult struct {
	SNARKValid   bool   `json:"snark_valid"`
	STARKValid   bool   `json:"stark_valid"`
	Accepted     bool   `json:"accepted"`
	Policy       string `json:"policy"`
	SNARKBackend string `json:"snark_backend,omitempty"`
	STARKBackend string `json:"stark_backend"`

	// Setup provenance of the SNARK verifier that produced SNARKValid.
	// setup_provenance is one of single_party_dev | mpc_phase2 |
	// universal_srs. When verifier_placeholder is true the SNARK path is the
	// fixed, content-free genesisVK identity with no circuit behind it; its
	// conservative provenance is single_party_dev but no setup was run at all.
	Verifier            string `json:"verifier,omitempty"`
	SetupProvenance     string `json:"setup_provenance,omitempty"`
	VerifierPlaceholder bool   `json:"verifier_placeholder,omitempty"`

	// STARKAssurance reports how much assurance the STARK back-end that
	// produced STARKValid actually provides. It is one of sound | external |
	// simulated | unspecified. "simulated" means the back-end only checked a
	// hash commitment over caller-chosen content (a development simulation,
	// NOT a zk-STARK), so it carries no proof of the statement.
	STARKAssurance string `json:"stark_assurance,omitempty"`
	// STARKSimulated is true when the STARK back-end that produced
	// STARKValid is a simulated hash-commitment check rather than a real
	// zk-STARK verification. A simulated STARK is never sufficient to
	// accept a proof set on its own; the flag exists so callers can log and
	// alert on it.
	STARKSimulated bool `json:"stark_simulated,omitempty"`
	// AcceptedBy names the back-end(s) whose verification satisfied the
	// policy: "snark", "stark", "both", or "" when the proof set was
	// rejected. It is only set when Accepted is true.
	AcceptedBy string `json:"accepted_by,omitempty"`
}

// SNARKVerifier abstracts zk-SNARK verification backend. commitment is
// optional: nil means verify against the legacy fixed genesis identity;
// non-nil means verify the proof against that real per-round commitment via
// the DataCommitmentCircuit (see internal/zksnark_circuit_verifier.go).
type SNARKVerifier interface {
	Verify(proof []byte, commitment *big.Int) (bool, error)
}

// STARKVerifier abstracts zk-STARK verification backend.
type STARKVerifier interface {
	BackendName() string
	Verify(proof []byte) (bool, error)
}

// SNARKAccelerator provides an optional fast-path verifier for SNARK proofs.
type SNARKAccelerator interface {
	BackendName() string
	Verify(ctx context.Context, proof []byte) (bool, error)
}

var (
	registryMu         sync.RWMutex
	starkBackends                    = map[string]STARKVerifier{}
	defaultSNARKBridge SNARKVerifier = snarkVerifier{}
	snarkAccelMu       sync.RWMutex
	snarkAccelerator   SNARKAccelerator
)

var allowedExternalVerifierBinaries = map[string]struct{}{
	"python":            {},
	"python3":           {},
	"node":              {},
	"stark-verify":      {},
	"snark-verify":      {},
	"winterfell-verify": {},
}

// shellMetacharacters is the set rejected in an externally configured command.
// It is written as separate one-character literals rather than one escaped
// string so escape drift cannot silently change the set. An earlier revision
// wrote the newline/CR escapes with doubled backslashes inside a single
// literal; Go decoded that to backslash + 'n' + backslash + 'r', so the check
// rejected the letters 'n' and 'r' and every allowlisted binary above (all of
// python, python3, node, stark-verify, snark-verify, winterfell-verify contain
// one) was refused, making the external-command paths unreachable.
const shellMetacharacters = "|&;<>`" + "\\" + "\n" + "\r"

func init() {
	RegisterSTARKBackend(friVerifier{})
	RegisterSTARKBackend(winterfellVerifier{})
	if cmd := strings.TrimSpace(os.Getenv("MOHAWK_STARK_VERIFY_CMD")); cmd != "" {
		RegisterSTARKBackend(externalCommandVerifier{command: cmd})
	}
	if cmd := strings.TrimSpace(os.Getenv("MOHAWK_SNARK_ACCEL_VERIFY_CMD")); cmd != "" {
		RegisterSNARKAccelerator(externalSNARKAccelerator{command: cmd})
	}
}

// RegisterSNARKAccelerator sets the optional accelerator used before CPU fallback.
func RegisterSNARKAccelerator(accelerator SNARKAccelerator) {
	snarkAccelMu.Lock()
	defer snarkAccelMu.Unlock()
	snarkAccelerator = accelerator
}

func currentSNARKAccelerator() SNARKAccelerator {
	snarkAccelMu.RLock()
	defer snarkAccelMu.RUnlock()
	return snarkAccelerator
}

// RegisterSTARKBackend adds or replaces a STARK backend in the global registry.
func RegisterSTARKBackend(verifier STARKVerifier) {
	if verifier == nil || verifier.BackendName() == "" {
		return
	}
	registryMu.Lock()
	defer registryMu.Unlock()
	starkBackends[verifier.BackendName()] = verifier
}

// AvailableSTARKBackends returns all registered backend names.
func AvailableSTARKBackends() []string {
	registryMu.RLock()
	defer registryMu.RUnlock()
	out := make([]string, 0, len(starkBackends))
	for name := range starkBackends {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func resolveSTARKBackend(name string) (STARKVerifier, string, error) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	if name == "" {
		name = strings.TrimSpace(os.Getenv("MOHAWK_DEFAULT_STARK_BACKEND"))
		if name == "" {
			name = "simulated_fri"
		}
	}
	verifier, ok := starkBackends[name]
	if !ok {
		return nil, "", fmt.Errorf("unknown stark backend %q", name)
	}
	return verifier, name, nil
}

// VerifyHybrid runs both proof verifiers and evaluates according to Mode.
func VerifyHybrid(req VerifyRequest) (VerifyResult, error) {
	if req.Mode == "" {
		req.Mode = ModePreferSNARK
	}
	starkVerifier, starkBackend, err := resolveSTARKBackend(req.STARKBackend)
	if err != nil {
		return VerifyResult{}, err
	}
	commitment, err := internalpkg.ParseCommitmentHex(req.Commitment)
	if err != nil {
		return VerifyResult{}, fmt.Errorf("invalid commitment: %w", err)
	}
	snarkOK, snarkBackend, snarkErr := verifySNARKWithAcceleration(req.SNARKProof, commitment)
	starkOK, starkErr := starkVerifier.Verify(req.STARKProof)

	// How much assurance does the selected STARK back-end actually provide?
	// The built-in back-ends (simulated_fri, winterfell_mock) only check a
	// SHA-256 hash commitment over caller-chosen content: that is a
	// development simulation, NOT a zk-STARK, and anyone can forge it.
	starkAssurance := starkAssuranceOf(starkVerifier)
	starkSound := starkAcceptanceCapable(starkAssurance)

	result := VerifyResult{
		SNARKValid:     snarkOK,
		STARKValid:     starkOK,
		Policy:         string(req.Mode),
		SNARKBackend:   snarkBackend,
		STARKBackend:   starkBackend,
		STARKAssurance: starkAssurance,
		STARKSimulated: starkAssurance == STARKAssuranceSimulated,
	}

	// Report which verifier actually decided SNARKValid and how its VK was
	// generated. A commitment routes to the circuit-bound data-commitment
	// verifier; the no-commitment path is the genesisVK placeholder only.
	snarkStatus := internalpkg.GenesisVKVerifierStatus()
	if commitment != nil {
		snarkStatus = internalpkg.DataCommitmentVerifierStatus()
	}
	result.Verifier = snarkStatus.Verifier
	result.SetupProvenance = string(snarkStatus.SetupProvenance)
	result.VerifierPlaceholder = snarkStatus.Placeholder
	if err := snarkStatus.ValidateProduction(); err != nil {
		return result, err
	}

	// Policy evaluation.
	//
	// The STARK side only counts towards acceptance when the selected STARK
	// back-end is actually sound (a real zk-STARK verifier, or an
	// operator-configured external verifier). The built-in simulated_fri and
	// winterfell_mock back-ends are SHA-256 hash-commitment simulations:
	// they are forgeable by anyone, so they can never, on their own, make a
	// proof set acceptable. This closes the request-selected policy
	// downgrade where a bogus SNARK plus a self-generated hash commitment
	// was accepted under ModeAny / ModePreferSNARK.
	snarkSupplied := len(req.SNARKProof) > 0
	starkCounts := starkOK && starkSound

	switch req.Mode {
	case ModeBoth:
		// Both back-ends must verify. The STARK conjunct is required, not
		// sufficient, so a simulated STARK cannot weaken this policy; the
		// SNARK still has to verify on its own.
		result.Accepted = snarkOK && starkOK
		if result.Accepted {
			result.AcceptedBy = "snark"
			if starkCounts {
				result.AcceptedBy = "both"
			}
		}
	case ModeAny:
		// Accept when either side is sound: the SNARK counts whenever it
		// verifies; the STARK counts only if the back-end is sound.
		result.Accepted = snarkOK || starkCounts
		switch {
		case snarkOK && starkCounts:
			result.AcceptedBy = "both"
		case snarkOK:
			result.AcceptedBy = "snark"
		case starkCounts:
			result.AcceptedBy = "stark"
		}
	case ModePreferSNARK:
		// Genuinely prefer the SNARK: when a SNARK proof is supplied, the
		// SNARK result decides and there is no downgrade to the STARK side
		// when the supplied SNARK fails. The STARK back-end is consulted
		// only as a fallback when no SNARK proof was supplied at all, and
		// only when that back-end is sound.
		if snarkSupplied {
			result.Accepted = snarkOK
			if result.Accepted {
				result.AcceptedBy = "snark"
			}
		} else {
			result.Accepted = starkCounts
			if result.Accepted {
				result.AcceptedBy = "stark"
			}
		}
	default:
		return VerifyResult{}, fmt.Errorf("unsupported hybrid mode: %s", req.Mode)
	}

	if !result.Accepted {
		return result, errors.Join(
			fmt.Errorf("hybrid policy %q rejected proof set", req.Mode),
			snarkErr,
			starkErr,
			starkPolicyDiagnostic(req, result),
		)
	}
	return result, nil
}

// starkPolicyDiagnostic explains, in the returned error, why a STARK-side
// verification did not (and could not) satisfy the requested policy. It
// keeps the simulated nature of the built-in STARK back-ends visible in logs
// instead of silently reporting a hash commitment as if it were a zk-STARK.
func starkPolicyDiagnostic(req VerifyRequest, result VerifyResult) error {
	if !result.STARKValid || result.STARKAssurance == STARKAssuranceSound {
		return nil
	}
	switch result.STARKAssurance {
	case STARKAssuranceSimulated:
		return fmt.Errorf(
			"stark backend %q is a simulated hash-commitment development backend, not a zk-STARK; "+
				"it cannot satisfy hybrid policy %q on its own",
			result.STARKBackend, req.Mode)
	case STARKAssuranceUnspecified:
		return fmt.Errorf(
			"stark backend %q does not declare its assurance; treating it as unsound for hybrid policy %q",
			result.STARKBackend, req.Mode)
	default:
		return nil
	}
}

func verifySNARKWithAcceleration(proof []byte, commitment *big.Int) (bool, string, error) {
	accel := currentSNARKAccelerator()
	// Accelerators are opaque proof-bytes-over-stdin backends with no
	// concept of a commitment — routing a commitment-bound verification
	// request through one would silently ignore the commitment and could
	// report success against the wrong (or no) statement. When a
	// commitment is supplied, go straight to the CPU path, which does
	// understand it.
	if accel != nil && commitment == nil {
		timeout := 2 * time.Second
		if raw := strings.TrimSpace(os.Getenv("MOHAWK_SNARK_ACCEL_TIMEOUT")); raw != "" {
			if parsed, err := time.ParseDuration(raw); err == nil && parsed > 0 {
				timeout = parsed
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		ok, err := accel.Verify(ctx, proof)
		if err == nil {
			return ok, accel.BackendName(), nil
		}
		cpuOK, cpuErr := defaultSNARKBridge.Verify(proof, commitment)
		return cpuOK, "cpu_fallback", errors.Join(fmt.Errorf("snark accelerator %s failed: %w", accel.BackendName(), err), cpuErr)
	}
	ok, err := defaultSNARKBridge.Verify(proof, commitment)
	return ok, "cpu", err
}

type snarkVerifier struct{}

func (snarkVerifier) Verify(proof []byte, commitment *big.Int) (bool, error) {
	if commitment != nil {
		return internalpkg.VerifyDataCommitmentProof(proof, commitment)
	}
	if len(proof) == 0 {
		return false, fmt.Errorf("snark proof missing")
	}
	if len(proof) < 128 {
		proof = append(proof, make([]byte, 128-len(proof))...)
	}
	ok, err := internalpkg.VerifyProof(proof, nil)
	if err != nil {
		return false, fmt.Errorf("snark verify failed: %w", err)
	}
	return ok, nil
}

// friVerifier implements a real SHA256 Merkle-commitment STARK verifier.
//
// Proof wire format (minimum 64 bytes):
//
//	[0:32]  — Merkle root (SHA256 of the remaining bytes)
//	[32:N]  — Committed content (polynomial evaluation transcript)
//
// Verification: SHA256(proof[32:]) must equal proof[0:32].
// This enforces a genuine cryptographic binding between the root commitment
// and the proof transcript—any tampering of content invalidates the root.
//
// GenFRIProof returns bytes satisfying this layout for any content.
type friVerifier struct{}

func (friVerifier) BackendName() string { return "simulated_fri" }

// Assurance declares this back-end SIMULATED. It checks a SHA-256 hash
// commitment over caller-chosen content; it performs no zero-knowledge
// verification and its proofs are trivially forgeable. It therefore never
// satisfies a hybrid acceptance policy on its own.
func (friVerifier) Assurance() string { return STARKAssuranceSimulated }

func (friVerifier) Verify(proof []byte) (bool, error) {
	const minProofBytes = 64 // 32-byte root + at least 32 bytes of content
	if len(proof) == 0 {
		return false, fmt.Errorf("stark proof missing")
	}
	if len(proof) < minProofBytes {
		return false, fmt.Errorf("stark proof too short: got %d bytes, need %d (root[32]+content[32+])",
			len(proof), minProofBytes)
	}
	root := proof[0:32]
	content := proof[32:]
	expected := sha256.Sum256(content)
	if string(root) != string(expected[:]) {
		return false, fmt.Errorf("FRI commitment mismatch: root does not match SHA256(transcript)")
	}
	return true, nil
}

// GenFRIProof creates a well-formed FRI proof over the given content bytes.
// Returns proof = SHA256(content) || content.
func GenFRIProof(content []byte) []byte {
	root := sha256.Sum256(content)
	result := make([]byte, 32+len(content))
	copy(result[:32], root[:])
	copy(result[32:], content)
	return result
}

// winterfellVerifier implements a stricter STARK backend with domain-separated
// Merkle commitment (Winterfell-style AIR transcript binding).
//
// Proof wire format (minimum 96 bytes):
//
//	[0:32]  — Merkle root = SHA256("winterfell-v1:" || proof[32:])
//	[32:N]  — AIR transcript (polynomial evaluation claims, at least 64 bytes)
//
// The "winterfell-v1:" domain separator prevents cross-protocol replay attacks
// between FRI and Winterfell proof systems.
type winterfellVerifier struct{}

func (winterfellVerifier) BackendName() string { return "winterfell_mock" }

// Assurance declares this back-end SIMULATED. Despite the Winterfell-style
// domain-separated Merkle transcript, it is still a SHA-256 hash commitment
// over caller-chosen bytes with no zero-knowledge verification behind it, so
// its proofs are forgeable and it never satisfies acceptance on its own.
func (winterfellVerifier) Assurance() string { return STARKAssuranceSimulated }

func (winterfellVerifier) Verify(proof []byte) (bool, error) {
	const minProofBytes = 96 // 32-byte root + at least 64 bytes of AIR transcript
	const domainSep = "winterfell-v1:"
	if len(proof) == 0 {
		return false, fmt.Errorf("winterfell stark proof missing")
	}
	if len(proof) < minProofBytes {
		return false, fmt.Errorf("winterfell proof too short: got %d bytes, need %d (root[32]+transcript[64+])",
			len(proof), minProofBytes)
	}
	root := proof[0:32]
	transcript := proof[32:]
	h := sha256.New()
	h.Write([]byte(domainSep))
	h.Write(transcript)
	expected := h.Sum(nil)
	if string(root) != string(expected) {
		return false, fmt.Errorf("winterfell commitment mismatch: root does not match SHA256(%q || transcript)",
			domainSep)
	}
	return true, nil
}

// GenWinterfellProof creates a well-formed Winterfell proof over the given transcript bytes.
// Returns proof = SHA256("winterfell-v1:" || transcript) || transcript.
func GenWinterfellProof(transcript []byte) []byte {
	const domainSep = "winterfell-v1:"
	h := sha256.New()
	h.Write([]byte(domainSep))
	h.Write(transcript)
	root := h.Sum(nil)
	result := make([]byte, 32+len(transcript))
	copy(result[:32], root)
	copy(result[32:], transcript)
	return result
}

type externalCommandVerifier struct {
	command string
}

func parseExternalCommand(raw string) (string, []string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil, fmt.Errorf("external command is not configured")
	}
	if strings.ContainsAny(raw, shellMetacharacters) {
		return "", nil, fmt.Errorf("external command contains shell metacharacters")
	}
	parts := strings.FieldsFunc(raw, unicode.IsSpace)
	if len(parts) == 0 {
		return "", nil, fmt.Errorf("external command is empty")
	}
	bin, err := sanitizeExternalExecutable(parts[0])
	if err != nil {
		return "", nil, err
	}
	return bin, parts[1:], nil
}

func sanitizeExternalExecutable(raw string) (string, error) {
	bin := strings.TrimSpace(raw)
	if bin == "" {
		return "", fmt.Errorf("external executable is empty")
	}
	if strings.Contains(bin, "\x00") {
		return "", fmt.Errorf("external executable contains NUL byte")
	}
	base := filepath.Base(filepath.Clean(bin))
	if base == "." || base == "" {
		return "", fmt.Errorf("external executable is invalid")
	}
	if _, ok := allowedExternalVerifierBinaries[base]; !ok {
		return "", fmt.Errorf("external executable %q is not allowlisted", base)
	}
	return base, nil
}

func (externalCommandVerifier) BackendName() string { return "external_cmd" }

// Assurance declares this back-end EXTERNAL: verification is delegated to an
// operator-configured verifier binary (see MOHAWK_STARK_VERIFY_CMD). The
// trust decision is the operator's, not the requester's, so this back-end may
// satisfy acceptance on its own — unlike the built-in hash-commitment
// simulations.
func (externalCommandVerifier) Assurance() string { return STARKAssuranceExternal }

func (v externalCommandVerifier) Verify(proof []byte) (bool, error) {
	if len(proof) == 0 {
		return false, fmt.Errorf("external stark proof missing")
	}
	if strings.TrimSpace(v.command) == "" {
		return false, fmt.Errorf("external stark verify command is not configured")
	}
	timeout := 5 * time.Second
	if raw := strings.TrimSpace(os.Getenv("MOHAWK_STARK_VERIFY_TIMEOUT")); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil && parsed > 0 {
			timeout = parsed
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	bin, args, err := parseExternalCommand(v.command)
	if err != nil {
		return false, err
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stdin = strings.NewReader(string(proof))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return false, fmt.Errorf("external stark backend failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	response := strings.TrimSpace(strings.ToLower(string(out)))
	if response == "" || response == "ok" || response == "valid" || response == "true" {
		return true, nil
	}
	if strings.Contains(response, "invalid") || strings.Contains(response, "false") {
		return false, fmt.Errorf("external stark backend reported invalid proof")
	}
	return true, nil
}

type externalSNARKAccelerator struct {
	command string
}

func (externalSNARKAccelerator) BackendName() string { return "external_accelerator" }

func (v externalSNARKAccelerator) Verify(ctx context.Context, proof []byte) (bool, error) {
	if len(proof) == 0 {
		return false, fmt.Errorf("accelerated snark proof missing")
	}
	if strings.TrimSpace(v.command) == "" {
		return false, fmt.Errorf("accelerated snark command is not configured")
	}
	bin, args, err := parseExternalCommand(v.command)
	if err != nil {
		return false, err
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stdin = strings.NewReader(string(proof))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return false, fmt.Errorf("accelerated snark backend failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	response := strings.TrimSpace(strings.ToLower(string(out)))
	if response == "" || response == "ok" || response == "valid" || response == "true" {
		return true, nil
	}
	if strings.Contains(response, "invalid") || strings.Contains(response, "false") {
		return false, nil
	}
	return true, nil
}
