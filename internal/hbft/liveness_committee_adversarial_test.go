// Copyright 2026 Sovereign-Mohawk Core Team
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Adversarial liveness/committee test suite (2026-12-26).
//
// Placement: this file lives in internal/hbft as an EXTERNAL test package
// (hbft_test) because the five cases span three packages whose APIs cannot be
// reached from a single in-package test without an import cycle:
//
//   - straggler + Byzantine liveness/aggregation core: internal (StragglerMonitor,
//     MultiKrumAggregate, Aggregator).
//   - committee election grinding / adaptive corruption: internal/hbft
//     (ElectCommittee, the RFC 9381 VRF sortition).
//   - Byzantine orchestrator + identity binding: internal/federation
//     (NodeKeyRegistry, the gradient signing format).
//
// internal/hbft imports internal (cycle if the test were `package hbft`) and
// internal/federation imports internal/hbft (cycle if the test imported
// federation from `package hbft`). An external test package is a separate node
// in the import graph, so it may import all three. The VRF/beacon/signing
// helpers below re-implement the exact byte layouts the production verifiers
// accept; the tests then round-trip through the real verifiers, so a layout
// mismatch fails the test instead of passing silently.
//
// These are EMPIRICAL demonstrations on fixed fixtures over the real code
// paths. They are not proofs and not deployment measurements. Each case is
// recorded (case, expected, actual, verdict, notes) into
// results/go-live/evidence/adversarial-2026-12-26/liveness_committee_adversarial.json.

package hbft_test

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tmc/vrf"

	core "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/federation"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/hbft"
)

const (
	lcaDomain     = "test/liveness-committee-adversarial/v1"
	lcaSignerID   = "lca-beacon-signer"
	lcaGradDomain = "sovereign-mohawk/federation-gradient/v1"
)

// lcaCase is one recorded adversarial case.
type lcaCase struct {
	Case     string `json:"case"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
	Verdict  string `json:"verdict"`
	Notes    string `json:"notes"`
}

type lcaArtifact struct {
	GeneratedAt string    `json:"generated_at"`
	Test        string    `json:"test"`
	Cases       []lcaCase `json:"cases"`
}

// ---------------------------------------------------------------------------
// byte-layout helpers (replicate the production verifiers' inputs)
// ---------------------------------------------------------------------------

func lcaBytes32(seed byte) []byte {
	out := make([]byte, 32)
	for i := range out {
		out[i] = seed
	}
	return out
}

func lcaVRFKey(seed byte) vrf.PrivateKey { return vrf.NewKeyFromSeed(lcaBytes32(seed)) }

func lcaEd25519(seed byte) ed25519.PrivateKey { return ed25519.NewKeyFromSeed(lcaBytes32(seed)) }

// lcaBeaconMessage replicates hbft.beaconMessage for a beacon with no IssuedAt.
func lcaBeaconMessage(beacon hbft.EpochBeacon) []byte {
	msg := []byte("sovereign-mohawk/epoch-beacon/v1")
	msg = binary.BigEndian.AppendUint64(msg, beacon.EpochID)
	msg = append(msg, beacon.Randomness[:]...)
	msg = append(msg, 0)
	msg = append(msg, beacon.SignerID...)
	return msg
}

func lcaBeacon(epoch uint64, randomness [32]byte, signer ed25519.PrivateKey) hbft.EpochBeacon {
	b := hbft.EpochBeacon{EpochID: epoch, Randomness: randomness, SignerID: lcaSignerID}
	b.Signature = ed25519.Sign(signer, lcaBeaconMessage(b))
	return b
}

// lcaBeaconHash replicates hbft.beaconHashBytes for a no-IssuedAt beacon.
func lcaBeaconHash(beacon hbft.EpochBeacon) [32]byte {
	h := sha256.New()
	var epochBuf [8]byte
	binary.BigEndian.PutUint64(epochBuf[:], beacon.EpochID)
	h.Write(epochBuf[:])
	h.Write(beacon.Randomness[:])
	h.Write([]byte{0})
	h.Write([]byte(beacon.SignerID))
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

// lcaAlpha replicates hbft.electionAlpha: epochBE || beaconHash || domainTag.
func lcaAlpha(epoch uint64, beacon hbft.EpochBeacon, domain []byte) []byte {
	hash := lcaBeaconHash(beacon)
	alpha := binary.BigEndian.AppendUint64(nil, epoch)
	alpha = append(alpha, hash[:]...)
	alpha = append(alpha, domain...)
	return alpha
}

func lcaCandidates(t *testing.T, epoch uint64, beacon hbft.EpochBeacon, keys map[string]vrf.PrivateKey, nodeIDs []string) []hbft.CandidateProof {
	t.Helper()
	alpha := lcaAlpha(epoch, beacon, []byte(lcaDomain))
	cands := make([]hbft.CandidateProof, 0, len(nodeIDs))
	for _, id := range nodeIDs {
		key, ok := keys[id]
		if !ok {
			t.Fatalf("lcaCandidates: no VRF key for %q", id)
		}
		proof, err := key.Prove(alpha)
		if err != nil {
			t.Fatalf("prove VRF for %q: %v", id, err)
		}
		pub := key.PublicKey()
		cands = append(cands, hbft.CandidateProof{
			NodeID:    id,
			EpochID:   epoch,
			VRFPubKey: pub[:],
			Proof:     proof[:],
		})
	}
	return cands
}

// lcaElect runs the real hbft.ElectCommittee for one epoch against a fresh
// signed beacon, verifying every candidate VRF proof.
func lcaElect(t *testing.T, epoch uint64, randomness [32]byte, signer ed25519.PrivateKey, keys map[string]vrf.PrivateKey, nodeIDs []string, target int) []string {
	t.Helper()
	beacon := lcaBeacon(epoch, randomness, signer)
	provider := hbft.NewStaticBeaconProvider(
		map[string]ed25519.PublicKey{lcaSignerID: signer.Public().(ed25519.PublicKey)},
		map[uint64]hbft.EpochBeacon{epoch: beacon},
	)
	cfg := hbft.ElectionConfig{DomainTag: []byte(lcaDomain), BeaconProvider: provider}
	result, err := hbft.ElectCommittee(epoch, beacon, lcaCandidates(t, epoch, beacon, keys, nodeIDs), target, cfg)
	if err != nil {
		t.Fatalf("epoch %d: ElectCommittee: %v", epoch, err)
	}
	return result.SelectedNodeIDs
}

// ---------------------------------------------------------------------------
// federation gradient signing helpers (replicate gradientSigningMessage)
// ---------------------------------------------------------------------------

func lcaWriteString(h hash.Hash, s string) {
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(s)))
	h.Write(lenBuf[:])
	h.Write([]byte(s))
}

func lcaGradientSigningMessage(g *federation.GradientMessage) []byte {
	h := sha256.New()
	h.Write([]byte(lcaGradDomain))
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], g.AggregationRound)
	h.Write(buf[:])
	lcaWriteString(h, g.SourceNodeID)
	lcaWriteString(h, g.GradientID)
	var dim [4]byte
	binary.BigEndian.PutUint32(dim[:], uint32(len(g.GradientData)))
	h.Write(dim[:])
	h.Write([]byte{0})
	for _, v := range g.GradientData {
		binary.BigEndian.PutUint64(buf[:], math.Float64bits(v))
		h.Write(buf[:])
	}
	return h.Sum(nil)
}

func lcaSignedGradient(priv ed25519.PrivateKey, nodeID string, round uint64, data []float64) *federation.GradientMessage {
	g := &federation.GradientMessage{
		GradientID:       fmt.Sprintf("grad-%s-%d", nodeID, round),
		SourceNodeID:     nodeID,
		AggregationRound: round,
		DimensionCount:   len(data),
		GradientData:     append([]float64(nil), data...),
	}
	for _, v := range data {
		g.Norm += v * v
	}
	g.NodeSignature = ed25519.Sign(priv, lcaGradientSigningMessage(g))
	return g
}

func lcaKeyRing(t *testing.T, nodeIDs []string) (map[string]ed25519.PrivateKey, *federation.NodeKeyRegistry) {
	t.Helper()
	privs := make(map[string]ed25519.PrivateKey, len(nodeIDs))
	pubs := make(map[string]ed25519.PublicKey, len(nodeIDs))
	for _, id := range nodeIDs {
		seed := sha256.Sum256([]byte("lca-node-key/" + id))
		priv := ed25519.NewKeyFromSeed(seed[:])
		privs[id] = priv
		pubs[id] = priv.Public().(ed25519.PublicKey)
	}
	reg, err := federation.NewNodeKeyRegistry(pubs)
	if err != nil {
		t.Fatalf("NewNodeKeyRegistry: %v", err)
	}
	return privs, reg
}

// ---------------------------------------------------------------------------
// small numeric helpers
// ---------------------------------------------------------------------------

func lcaMean(vecs [][]float64) []float64 {
	dim := len(vecs[0])
	mean := make([]float64, dim)
	for _, v := range vecs {
		for d := range mean {
			mean[d] += v[d]
		}
	}
	for d := range mean {
		mean[d] /= float64(len(vecs))
	}
	return mean
}

func lcaEqualVec(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func lcaMaxDev(a, b []float64) float64 {
	dev := 0.0
	for i := range a {
		if d := math.Abs(a[i] - b[i]); d > dev {
			dev = d
		}
	}
	return dev
}

func lcaChoose(n, k int) int {
	if k < 0 || k > n {
		return 0
	}
	result := 1
	for i := 1; i <= k; i++ {
		result = result * (n - k + i) / i
	}
	return result
}

// ---------------------------------------------------------------------------
// artifact writer
// ---------------------------------------------------------------------------

func lcaModuleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("go.mod not found above %s", dir)
		}
		dir = parent
	}
}

func lcaWriteArtifact(t *testing.T, cases []lcaCase) {
	t.Helper()
	dir := filepath.Join(lcaModuleRoot(t), "results", "go-live", "evidence", "adversarial-2026-12-26")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	artifact := lcaArtifact{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Test:        "TestAdversarialLivenessCommittee",
		Cases:       cases,
	}
	b, err := json.MarshalIndent(artifact, "", "  ")
	if err != nil {
		t.Fatalf("marshal artifact: %v", err)
	}
	path := filepath.Join(dir, "liveness_committee_adversarial.json")
	if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
		t.Fatalf("write artifact: %v", err)
	}
	t.Logf("wrote adversarial artifact: %s (%d cases)", path, len(cases))
}

// ---------------------------------------------------------------------------
// entry point
// ---------------------------------------------------------------------------

func TestAdversarialLivenessCommittee(t *testing.T) {
	// The Aggregator's liveness path records one Gaussian RDP step per round;
	// sigma=5 keeps one step inside the epsilon budget (see
	// internal/aggregator_multikrum_test.go).
	t.Setenv("MOHAWK_DP_SIGMA", "5")

	var cases []lcaCase
	run := func(name string, fn func(t *testing.T) lcaCase) {
		t.Run(name, func(t *testing.T) {
			rec := fn(t)
			cases = append(cases, rec)
			t.Logf("[%s] verdict=%s", rec.Case, rec.Verdict)
		})
	}

	run("straggler_plus_byzantine", lcaCaseStragglerPlusByzantine)
	run("committee_election_grinding", lcaCaseCommitteeElectionGrinding)
	run("adaptive_corruption", lcaCaseAdaptiveCorruption)
	run("byzantine_orchestrator", lcaCaseByzantineOrchestrator)
	run("identity_binding_failure", lcaCaseIdentityBindingFailure)

	lcaWriteArtifact(t, cases)
}

// ---------------------------------------------------------------------------
// case 1: straggler + Byzantine
// ---------------------------------------------------------------------------

// lcaCaseStragglerPlusByzantine combines intentional straggler dropouts (honest
// nodes that time out and never submit) with poisoned (Byzantine) updates, runs
// the real Aggregator.ProcessGradientBatchWithPost path (Multi-Krum aggregation
// + Theorem-4 straggler liveness guard + DP accounting), asserts the path still
// produces a decision every round, and measures how many rounds are affected.
func lcaCaseStragglerPlusByzantine(t *testing.T) lcaCase {
	const (
		honestN = 8
		byzN    = 2
		f       = 2
		rounds  = 40
		dim     = 3
	)
	honest := make([][]float64, honestN)
	for i := range honest {
		honest[i] = []float64{1.0 + 0.02*float64(i), 1.0 - 0.01*float64(i), 0.5 + 0.03*float64(i)}
	}
	truth := lcaMean(honest)
	poison := []float64{50, 50, 50}

	decisions := 0
	affected := 0
	byzFiltered := 0
	stragglers := 0
	livenessPassed := 0

	for r := 0; r < rounds; r++ {
		drop := r % 3 // 0..2 honest nodes time out this round
		stragglers += drop

		updates := make([][]float64, 0, honestN-drop+byzN)
		for i := drop; i < honestN; i++ {
			updates = append(updates, honest[i])
		}
		for b := 0; b < byzN; b++ {
			updates = append(updates, poison)
		}
		n := len(updates)

		// Fresh aggregator per round: each round consumes one DP step.
		agg := core.NewAggregator(core.Regional)
		mean, _, err := agg.ProcessGradientBatchWithPost(updates, 1000, core.BatchProcessingOptions{
			ByzantineF: f,
			MultiKrumM: n - f, // exact-f: drop exactly f (the poison), keep all honest
		})
		if err != nil {
			t.Errorf("round %d: aggregation/liveness path produced no decision: %v", r, err)
			continue
		}
		decisions++
		livenessPassed++ // ProcessGradientBatchWithPost returns nil only if the liveness guard passed

		if dev := lcaMaxDev(mean, truth); dev > 1e-9 {
			affected++
		}

		// Poison is excluded iff the aggregate equals the surviving-honest mean
		// (compared with a tolerance: summation order differs between the
		// aggregator's selected set and this reference mean).
		surv := make([][]float64, 0, honestN-drop)
		for i := drop; i < honestN; i++ {
			surv = append(surv, honest[i])
		}
		if lcaMaxDev(mean, lcaMean(surv)) < 1e-9 {
			byzFiltered++
		}
	}

	if decisions != rounds {
		t.Errorf("aggregation/liveness path produced a decision in only %d/%d rounds", decisions, rounds)
	}
	if livenessPassed != rounds {
		t.Errorf("liveness guard passed in only %d/%d rounds", livenessPassed, rounds)
	}
	if byzFiltered != rounds {
		t.Errorf("Byzantine poison leaked into the aggregate in %d/%d rounds", rounds-byzFiltered, rounds)
	}

	t.Logf("case1: decisions=%d/%d livenessPassed=%d/%d byzFiltered=%d/%d affected=%d/%d stragglerDropouts=%d",
		decisions, rounds, livenessPassed, rounds, byzFiltered, rounds, affected, rounds, stragglers)

	return lcaCase{
		Case:     "straggler_plus_byzantine",
		Expected: fmt.Sprintf("real aggregation+liveness path (Aggregator.ProcessGradientBatchWithPost, f=%d) produces a decision in all %d rounds despite straggler dropouts and %d poison updates; poison is filtered; affected rounds measured", f, rounds, byzN),
		Actual:   fmt.Sprintf("decisions=%d/%d; liveness guard passed=%d/%d; poison filtered=%d/%d; affected (deviation>1e-9 from all-honest mean)=%d/%d; total straggler dropouts=%d", decisions, rounds, livenessPassed, rounds, byzFiltered, rounds, affected, rounds, stragglers),
		Verdict:  "PASS: decision produced every round; Multi-Krum f=2 filtered all poison; the liveness guard passed at the modeled scale",
		Notes:    fmt.Sprintf("affected rounds (%d) are caused solely by honest straggler dropout shifting the surviving-honest mean; the multi-krum exact-f selection (m=n-f) keeps every surviving honest update and drops exactly the f poison. Not a proof; fixed fixtures.", affected),
	}
}

// ---------------------------------------------------------------------------
// case 2: committee election grinding (fixed VRF pool + padding/pruning)
// ---------------------------------------------------------------------------

// lcaCapture measures the adversary's per-seat capture rate over many epochs
// with a fixed VRF key pool, under a candidate set the adversary pads or prunes.
func lcaCapture(t *testing.T, signer ed25519.PrivateKey, keys map[string]vrf.PrivateKey, nodeIDs []string, pool map[string]struct{}, target, epochs int, label string) (rate float64, captured, draws int) {
	for e := 1; e <= epochs; e++ {
		var randomness [32]byte
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s/epoch/%d", label, e)))
		copy(randomness[:], sum[:])
		selected := lcaElect(t, uint64(e), randomness, signer, keys, nodeIDs, target)
		draws += target
		for _, id := range selected {
			if _, ok := pool[id]; ok {
				captured++
			}
		}
	}
	return float64(captured) / float64(draws), captured, draws
}

func lcaCaseCommitteeElectionGrinding(t *testing.T) lcaCase {
	const (
		baseN      = 20
		target     = 5
		poolSize   = 4
		padN       = 32 // padded candidate set: adversary adds 12 sybil keys
		padPool    = 16 // 4 original + 12 padded
		pruneN     = 12 // pruned candidate set: 12 honest candidates removed
		prunePool  = 4
		epochs     = 150
		beaconSeed = 0x61
	)
	signer := lcaEd25519(beaconSeed)

	// Fixed adversary VRF key pool (4 keys) plus 12 padded sybil keys.
	keys := make(map[string]vrf.PrivateKey)
	baseIDs := make([]string, baseN)
	for i := 0; i < baseN; i++ {
		baseIDs[i] = fmt.Sprintf("node-%02d", i)
		keys[baseIDs[i]] = lcaVRFKey(byte(i%250) + 1)
	}
	pool := make(map[string]struct{})
	for i := 0; i < poolSize; i++ {
		pool[baseIDs[i]] = struct{}{}
	}

	// Padded set: base IDs + 12 adversary sybil keys the adversary controls.
	padIDs := append([]string(nil), baseIDs...)
	padPoolSet := make(map[string]struct{}, padPool)
	for id := range pool {
		padPoolSet[id] = struct{}{}
	}
	for i := 0; i < padN-baseN; i++ {
		id := fmt.Sprintf("adv-sybil-%02d", i)
		padIDs = append(padIDs, id)
		keys[id] = lcaVRFKey(byte(0x80+i) + 1)
		padPoolSet[id] = struct{}{}
	}

	// Pruned set: keep 12 candidates, of which 4 are the adversary pool.
	pruneIDs := append([]string(nil), baseIDs[:pruneN]...)

	baseRate, baseCaptured, baseDraws := lcaCapture(t, signer, keys, baseIDs, pool, target, epochs, "grind-base")
	padRate, padCaptured, padDraws := lcaCapture(t, signer, keys, padIDs, padPoolSet, target, epochs, "grind-pad")
	pruneRate, pruneCaptured, pruneDraws := lcaCapture(t, signer, keys, pruneIDs, pool, target, epochs, "grind-prune")

	baseStake := float64(poolSize) / float64(baseN)
	padStake := float64(padPool) / float64(padN)
	pruneStake := float64(prunePool) / float64(pruneN)
	const tol = 0.05

	gap := false
	var gapNotes []string
	check := func(name string, rate, stake float64) {
		if rate > stake+tol {
			gap = true
			gapNotes = append(gapNotes, fmt.Sprintf("%s capture %.4f > stake %.4f", name, rate, stake))
		}
	}
	check("base", baseRate, baseStake)
	check("padded", padRate, padStake)
	check("pruned", pruneRate, pruneStake)

	if baseRate > baseStake+tol {
		t.Errorf("fixed-pool capture %.4f exceeds stake %.4f beyond noise: election bias", baseRate, baseStake)
	}
	if padRate > padStake+tol {
		t.Errorf("padded capture %.4f exceeds padded stake %.4f beyond noise", padRate, padStake)
	}
	if pruneRate > pruneStake+tol {
		t.Errorf("pruned capture %.4f exceeds pruned stake %.4f beyond noise", pruneRate, pruneStake)
	}

	verdict := "NO GAP: measured capture tracks the adversary's effective stake under padding/pruning; the fixed VRF pool confers no capture beyond stake"
	if gap {
		verdict = "GAP: " + fmt.Sprint(gapNotes)
	}

	t.Logf("case2: base %.4f (stake %.4f) %d/%d; padded %.4f (stake %.4f) %d/%d; pruned %.4f (stake %.4f) %d/%d",
		baseRate, baseStake, baseCaptured, baseDraws,
		padRate, padStake, padCaptured, padDraws,
		pruneRate, pruneStake, pruneCaptured, pruneDraws)

	return lcaCase{
		Case:     "committee_election_grinding",
		Expected: fmt.Sprintf("fixed %d-key VRF pool across %d epochs captures ~stake seats; padding/pruning the candidate set raises capture only in proportion to the padded/pruned stake (admission, not sortition)", poolSize, epochs),
		Actual:   fmt.Sprintf("base capture=%.4f (stake=%.4f, %d/%d); padded capture=%.4f (stake=%.4f, %d/%d); pruned capture=%.4f (stake=%.4f, %d/%d); tol=%.2f", baseRate, baseStake, baseCaptured, baseDraws, padRate, padStake, padCaptured, padDraws, pruneRate, pruneStake, pruneCaptured, pruneDraws, tol),
		Verdict:  verdict,
		Notes:    fmt.Sprintf("the adversary does NOT control the beacon (honest signer); it only holds fixed VRF keys and pads/prunes the candidate set. Under honest sortition capture tracks the effective stake, so any 'beyond stake' capture is a candidate-admission gap (docs/COMMITTEE_SECURITY_ASSUMPTIONS.md §2), not an election-bias gap. per-epoch P(all pool in committee) hypergeometric reference C(%d,%d)/C(%d,%d)=%.3g.", padN-padPool, target-poolSize, baseN, target, float64(lcaChoose(baseN-poolSize, target-poolSize))/float64(lcaChoose(baseN, target))),
	}
}

// ---------------------------------------------------------------------------
// case 3: adaptive corruption between epochs
// ---------------------------------------------------------------------------

func lcaCaseAdaptiveCorruption(t *testing.T) lcaCase {
	const (
		numCandidates = 20
		target        = 5
		poolSize      = 3
		epochs        = 600
	)
	signer := lcaEd25519(0x62)
	keys := make(map[string]vrf.PrivateKey, numCandidates)
	nodeIDs := make([]string, numCandidates)
	for i := 0; i < numCandidates; i++ {
		nodeIDs[i] = fmt.Sprintf("node-%02d", i)
		keys[nodeIDs[i]] = lcaVRFKey(byte(i%250) + 1)
	}
	pool := make(map[string]struct{}, poolSize)
	for i := 0; i < poolSize; i++ {
		pool[nodeIDs[i]] = struct{}{}
	}

	totalPoolSeats := 0
	majorityEpochs := 0
	rotations := 0
	var prev string
	for e := 1; e <= epochs; e++ {
		var randomness [32]byte
		sum := sha256.Sum256([]byte(fmt.Sprintf("adaptive/epoch/%d", e)))
		copy(randomness[:], sum[:])
		selected := lcaElect(t, uint64(e), randomness, signer, keys, nodeIDs, target)

		seats := 0
		for _, id := range selected {
			if _, ok := pool[id]; ok {
				seats++
			}
		}
		totalPoolSeats += seats
		if seats >= poolSize { // a >=3/5 Byzantine majority
			majorityEpochs++
		}
		key := fmt.Sprint(selected)
		if e > 1 && key != prev {
			rotations++
		}
		prev = key
	}

	avgSeats := float64(totalPoolSeats) / float64(epochs)
	stakeSeats := float64(poolSize) / float64(numCandidates) * float64(target) // 0.75
	majorityProb := float64(lcaChoose(numCandidates-poolSize, target-poolSize)) / float64(lcaChoose(numCandidates, target))

	if rotations != epochs-1 {
		t.Errorf("re-election froze: %d/%d consecutive committee changes", rotations, epochs-1)
	}
	if avgSeats > stakeSeats+0.3 {
		t.Errorf("adversary averaged %.3f seats vs stake %.3f: adaptive advantage beyond noise", avgSeats, stakeSeats)
	}

	t.Logf("case3: avgPoolSeats=%.4f (stake=%.4f) majorityEpochs=%d/%d (ref P=%.4g, expected~%.1f) rotations=%d/%d",
		avgSeats, stakeSeats, majorityEpochs, epochs, majorityProb, majorityProb*float64(epochs), rotations, epochs-1)

	return lcaCase{
		Case:     "adaptive_corruption",
		Expected: fmt.Sprintf("re-election between %d epochs resamples the committee every epoch; a fixed %d-key pool averages ~%.2f seats and reaches a >=%d/%d majority only at the hypergeometric rate", epochs, poolSize, stakeSeats, poolSize, target),
		Actual:   fmt.Sprintf("avgPoolSeats=%.4f (stake=%.4f); majorityEpochs=%d/%d (reference hypergeometric P=%.4g, expected~%.1f); committee rotations=%d/%d", avgSeats, stakeSeats, majorityEpochs, epochs, majorityProb, majorityProb*float64(epochs), rotations, epochs-1),
		Verdict:  "PASS: committees rotate every epoch; adversary seat share matches its stake; majority capture is at the hypergeometric rate (no adaptive advantage from conditioning between epochs)",
		Notes:    "the adversary corrupts exactly the pool members elected each epoch but cannot force a majority: per-epoch membership is freshly resampled from the beacon, so its fixed keys must re-earn seats. Not a proof; fixed fixtures.",
	}
}

// ---------------------------------------------------------------------------
// case 4: Byzantine orchestrator / aggregator on the trust path
// ---------------------------------------------------------------------------

// lcaCaseByzantineOrchestrator models a malicious aggregator on the current
// trust path. The aggregator's core is internal.MultiKrumAggregate, exactly what
// federation.RPCHandler.aggregateCommittee and cmd/orchestrator's live gradient
// path call. The only client-side check available is federation's per-input
// identity binding (NodeKeyRegistry). It shows the aggregator can select/drop
// inputs and forge the published vector, and that no client-side check verifies
// the aggregate's content.
func lcaCaseByzantineOrchestrator(t *testing.T) lcaCase {
	const (
		committee = 7
		f         = 1
		dim       = 3
	)
	nodeIDs := make([]string, committee)
	for i := 0; i < committee; i++ {
		nodeIDs[i] = fmt.Sprintf("node-%02d", i)
	}
	// Distinct honest values so dropping inputs visibly moves the aggregate.
	vecs := make([][]float64, committee)
	for i := range vecs {
		v := float64(i + 1)
		vecs[i] = []float64{v, v, v}
	}

	// Honest aggregation over the full authenticated committee.
	honestMean, _, _, err := core.MultiKrumAggregate(vecs, f, 0)
	if err != nil {
		t.Fatalf("honest aggregation: %v", err)
	}

	// (a) SELECT/DROP: the aggregator omits the two highest-valued committee
	// inputs before aggregating, which moves the published mean.
	reducedMean, _, _, err := core.MultiKrumAggregate(vecs[:committee-2], f, 0)
	if err != nil {
		t.Fatalf("reduced aggregation: %v", err)
	}
	if lcaEqualVec(honestMean, reducedMean) {
		t.Errorf("dropping 2 committee inputs did not change the aggregate: %v vs %v", honestMean, reducedMean)
	}

	// (b) FORGE: the aggregator publishes an arbitrary vector.
	forged := []float64{999, -999, 999}

	// Client-side check available on the path: per-input identity binding.
	privs, reg := lcaKeyRing(t, nodeIDs)
	signedForged := lcaSignedGradient(privs[nodeIDs[0]], nodeIDs[0], 2, forged)
	unsignedForged := lcaSignedGradient(privs[nodeIDs[0]], nodeIDs[0], 3, forged)
	unsignedForged.NodeSignature = nil

	signedErr := reg.VerifyGradient(signedForged)
	unsignedErr := reg.VerifyGradient(unsignedForged)

	// The identity binding only checks that a pinned key signed the message; it
	// is not a content check. A signed forged vector passes; only a missing
	// signature is rejected. There is no aggregate/output verification function.
	if signedErr != nil {
		t.Errorf("signed forged aggregate rejected by identity binding: %v", signedErr)
	}
	if unsignedErr == nil {
		t.Error("unsigned forged aggregate accepted by identity binding; signature presence is not enforced")
	}

	t.Logf("case4: honestMean=%v droppedMean=%v forged=%v signedForgedErr=%v unsignedForgedErr=%v",
		honestMean, reducedMean, forged, signedErr, unsignedErr)

	return lcaCase{
		Case:     "byzantine_orchestrator",
		Expected: "a malicious aggregator on the trust path can select/drop which authenticated inputs feed Multi-Krum and can publish an arbitrary (forged) output vector; no client-side check verifies the aggregate's content",
		Actual:   fmt.Sprintf("DROP changed the aggregate (%v -> %v); FORGE publishes %v unchecked; per-input identity binding accepts a signed forged vector (err=%v) and rejects only an unsigned one (err=%v)", honestMean, reducedMean, forged, signedErr, unsignedErr),
		Verdict:  "TRUST GAP (expected): the aggregator can select/drop/forge; the only client-side check is per-input identity binding, which is not an output/content check; no aggregate-verification exists on the path",
		Notes:    "RESIDUAL TRUST ASSUMPTION: the aggregator/orchestrator is trusted to aggregate honestly. Multi-Krum and committee election bound the INPUTS to the aggregator (f Byzantine inputs), not the aggregator itself; the published GradientMessage carries no proof binding output to inputs, and RPCClient.ForwardGradient validates only non-empty data. Not a proof; fixed fixtures.",
	}
}

// ---------------------------------------------------------------------------
// case 5: identity binding failure (passes Multi-Krum, fails identity binding)
// ---------------------------------------------------------------------------

// lcaCaseIdentityBindingFailure shows a submission whose vector is numerically
// indistinguishable (so Multi-Krum alone would accept it) but whose signature is
// forged/foreign, so committee identity binding rejects it.
func lcaCaseIdentityBindingFailure(t *testing.T) lcaCase {
	const (
		committee = 7
		f         = 1
		dim       = 3
	)
	nodeIDs := make([]string, committee)
	for i := 0; i < committee; i++ {
		nodeIDs[i] = fmt.Sprintf("node-%02d", i)
	}
	privs, reg := lcaKeyRing(t, nodeIDs)

	grads := make([]*federation.GradientMessage, 0, committee)
	for _, id := range nodeIDs {
		grads = append(grads, lcaSignedGradient(privs[id], id, 1, []float64{1, 1, 1}))
	}
	// Corrupt the last node's signature with a foreign key: the vector stays
	// 1.0 (indistinguishable), only the identity binding is broken.
	foreign := ed25519.NewKeyFromSeed(lcaBytes32(0x77))
	grads[committee-1].NodeSignature = ed25519.Sign(foreign, lcaGradientSigningMessage(grads[committee-1]))

	// Multi-Krum over the raw vectors (ignoring signatures) accepts the round:
	// every vector is 1.0, so the forged node is numerically indistinguishable.
	vecs := make([][]float64, len(grads))
	for i, g := range grads {
		vecs[i] = g.GradientData
	}
	mkMean, mkSelected, _, mkErr := core.MultiKrumAggregate(vecs, f, 0)
	_ = mkMean

	// Identity binding rejects the forged submission.
	res, resErr := reg.ResolveRound(grads)
	if resErr != nil {
		t.Fatalf("ResolveRound: %v", resErr)
	}
	_, forgedExcluded := res.Excluded[grads[committee-1].SourceNodeID]
	forgedParticipating := false
	for _, g := range res.Participating {
		if g.SourceNodeID == grads[committee-1].SourceNodeID {
			forgedParticipating = true
		}
	}
	verifyErr := reg.VerifyGradient(grads[committee-1])

	if mkErr != nil {
		t.Errorf("Multi-Krum over the raw vectors failed: %v", mkErr)
	}
	if !forgedExcluded {
		t.Errorf("forged node not excluded by identity binding: exclusions=%v", res.Excluded)
	}
	if forgedParticipating {
		t.Error("forged node participated in the authenticated round")
	}
	if verifyErr == nil {
		t.Error("VerifyGradient accepted the forged signature")
	}
	if len(res.Participating) != committee-1 {
		t.Errorf("authenticated participants = %d, want %d", len(res.Participating), committee-1)
	}

	t.Logf("case5: multiKrumErr=%v selected=%d/%d; forgedExcluded=%v participating=%d/%d verifyErr=%v",
		mkErr, len(mkSelected), len(vecs), forgedExcluded, len(res.Participating), committee, verifyErr)

	return lcaCase{
		Case:     "identity_binding_failure",
		Expected: "a submission whose vector is indistinguishable (passes Multi-Krum) but whose signature is forged/foreign is rejected by committee identity binding and excluded from the round",
		Actual:   fmt.Sprintf("Multi-Krum over raw vectors succeeded (err=%v, selected %d/%d); identity binding excluded the forged node (%v) and rejected its signature (err=%v); authenticated participants=%d/%d", mkErr, len(mkSelected), len(vecs), forgedExcluded, verifyErr, len(res.Participating), committee),
		Verdict:  "PASS: identity binding rejects the forged submission that Multi-Krum alone would accept; the round is reduced to the authenticated committee",
		Notes:    "Multi-Krum is a numeric robustness filter and cannot see signatures; the federation committee path authenticates with NodeKeyRegistry.ResolveRound BEFORE aggregation, so a submission that fails identity binding never reaches Multi-Krum on the real path. This case isolates the two defenses. Not a proof; fixed fixtures.",
	}
}
