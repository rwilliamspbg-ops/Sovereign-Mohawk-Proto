// Command adversarial_2026-12-23 reproduces the concrete runtime attacks described
// in docs/RESIDUAL_ADVERSARIAL_2026-12-23.md. It uses the unmodified repository
// code: internal/hbft.ElectCommittee / StaticBeaconProvider and
// internal.MultiKrumAggregate / MultiKrumSelect.
//
// Everything here is EMPIRICAL. It is not a Lean proof and not a proof that any
// attack succeeds in deployment. Each experiment prints the exact inputs so the
// result can be re-derived by hand.
//
// Run from the repository root:
//
//	go run ./scratch/adversarial_2026-12-23
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"math/rand"
	"strings"

	"github.com/tmc/vrf"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/hbft"
)

const (
	domainTag   = "scratch/adversarial/v1"
	signerID    = "scratch-beacon-signing-key"
	targetSize  = 5
	beaconPrefix = "sovereign-mohawk/epoch-beacon/v1"
)

// ---- wire helpers (copies of the unexported formats in committee_election.go) ----

func edKey(seed byte) ed25519.PrivateKey {
	return ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, 32))
}

func vrfKey(seed byte) vrf.PrivateKey {
	return vrf.NewKeyFromSeed(bytes.Repeat([]byte{seed}, 32))
}

func beaconMsg(epoch uint64, r [32]byte, signerID string) []byte {
	msg := []byte(beaconPrefix)
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], epoch)
	msg = append(msg, b[:]...)
	msg = append(msg, r[:]...)
	msg = append(msg, 0)
	msg = append(msg, []byte(signerID)...)
	return msg
}

func makeBeacon(epoch uint64, r [32]byte, signer ed25519.PrivateKey) hbft.EpochBeacon {
	b := hbft.EpochBeacon{EpochID: epoch, Randomness: r, SignerID: signerID}
	b.Signature = ed25519.Sign(signer, beaconMsg(epoch, r, signerID))
	return b
}

func beaconHash(b hbft.EpochBeacon) [32]byte {
	h := sha256.New()
	var e [8]byte
	binary.BigEndian.PutUint64(e[:], b.EpochID)
	h.Write(e[:])
	h.Write(b.Randomness[:])
	h.Write([]byte{0})
	h.Write([]byte(b.SignerID))
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

func alphaFor(epoch uint64, b hbft.EpochBeacon) []byte {
	h := beaconHash(b)
	a := make([]byte, 0, 8+32+len(domainTag))
	var e [8]byte
	binary.BigEndian.PutUint64(e[:], epoch)
	a = append(a, e[:]...)
	a = append(a, h[:]...)
	a = append(a, domainTag...)
	return a
}

type cand struct {
	id  string
	key vrf.PrivateKey
	pub [32]byte
}

func newCand(id string, seed byte) cand {
	k := vrfKey(seed)
	return cand{id: id, key: k, pub: k.PublicKey()}
}

func makeCandidates(epoch uint64, b hbft.EpochBeacon, cs []cand) []hbft.CandidateProof {
	alpha := alphaFor(epoch, b)
	out := make([]hbft.CandidateProof, 0, len(cs))
	for _, c := range cs {
		proof, err := c.key.Prove(alpha)
		if err != nil {
			panic(err)
		}
		out = append(out, hbft.CandidateProof{
			NodeID:    c.id,
			EpochID:   epoch,
			VRFPubKey: c.pub[:],
			Proof:     proof[:],
		})
	}
	return out
}

func provider(signer ed25519.PrivateKey) hbft.BeaconProvider {
	return hbft.NewStaticBeaconProvider(
		map[string]ed25519.PublicKey{signerID: signer.Public().(ed25519.PublicKey)},
		map[uint64]hbft.EpochBeacon{},
	)
}

func elect(epoch uint64, b hbft.EpochBeacon, cs []cand, target int, signer ed25519.PrivateKey) (hbft.ElectionResult, error) {
	cfg := hbft.ElectionConfig{DomainTag: []byte(domainTag), BeaconProvider: provider(signer)}
	return hbft.ElectCommittee(epoch, b, makeCandidates(epoch, b, cs), target, cfg)
}

func randomness(tag string) [32]byte {
	var r [32]byte
	sum := sha256.Sum256([]byte(tag))
	copy(r[:], sum[:])
	return r
}

func sybilCount(selected []string) int {
	n := 0
	for _, id := range selected {
		if strings.HasPrefix(id, "sybil-") {
			n++
		}
	}
	return n
}

// ---- Experiment 1: candidate-pool Sybil with an adversary-controlled candidate source ----

func expSybilOnly() {
	fmt.Println("=== Experiment 1: candidate-pool Sybil (adversary supplies the candidate list) ===")
	signer := edKey(0x5a)
	b := makeBeacon(1, randomness("exp1-beacon"), signer)

	sybils := make([]cand, 0, 5)
	for i := 0; i < 5; i++ {
		sybils = append(sybils, newCand(fmt.Sprintf("sybil-%02d", i), byte(0x100+i)))
	}
	honest := make([]cand, 0, 5)
	for i := 0; i < 5; i++ {
		honest = append(honest, newCand(fmt.Sprintf("honest-%02d", i), byte(0x200+i)))
	}

	res, err := elect(1, b, sybils, targetSize, signer)
	fmt.Printf("A. candidate list = 5 sybils only, target 5:\n  err=%v\n  selected=%v\n  sybils_in_committee=%d/5\n  root=%s\n",
		err, res.SelectedNodeIDs, sybilCount(res.SelectedNodeIDs), res.CommitteeRootHash)

	res2, err2 := elect(1, b, append(append([]cand{}, honest...), sybils...), targetSize, signer)
	fmt.Printf("B. candidate list = 5 honest + 5 sybil, target 5 (fixed beacon):\n  err=%v\n  selected=%v\n  sybils_in_committee=%d/5\n",
		err2, res2.SelectedNodeIDs, sybilCount(res2.SelectedNodeIDs))
	fmt.Println("  Note: (B) is one fixed-beacon sample; (A) needs no honest participants and no grinding.")

	// C: end-to-end chain. The 5-sybil committee is valid; give each selected
	// node a Byzantine gradient and run the real runtime aggregation with the
	// default 0.33 tolerance (f=1 at n=5). The guard passes and the published
	// aggregate is entirely attacker-chosen.
	updates := [][]float64{
		vec2(10.0, 10.0), // sybil-00
		vec2(10.1, 9.9),  // sybil-01
		vec2(9.9, 10.1),  // sybil-02
		vec2(10.05, 10.05), // sybil-03
		vec2(9.95, 10.0), // sybil-04
	}
	mean, selected, scores, err := internal.MultiKrumAggregate(updates, 1, 0)
	fmt.Printf("C. end-to-end: 5-sybil committee, 5 Byzantine gradients, runtime f=1 (n=5):\n")
	fmt.Printf("   err=%v selected=%v aggregate=%s scores=%v\n", err, selected, fmtVec(mean), scores)
	fmt.Println("   The runtime cannot distinguish these from honest gradients: there are no")
	fmt.Println("   honest nodes in the committee and no actual-Byzantine-count check.")
	fmt.Println()
	fmt.Println()
}

// ---- Experiment 2: padding + beacon grinding under a retry budget ----

func expGrind() {
	fmt.Println("=== Experiment 2: sybil padding + beacon grinding (retry budget) ===")
	fmt.Println("Pool: H honest + B sybil candidates, target 5. Each trial draws a fresh beacon")
	fmt.Println("and fresh VRF proofs for ALL candidates (this models the adversary obtaining a")
	fmt.Println("fresh proof per candidate per trial: beacon authority plus epoch retry/re-submission).")
	fmt.Println("If honest participants refuse to resubmit, only the fixed-beacon column applies.")
	fmt.Println()
	fmt.Printf("%4s %4s %6s %10s %12s %14s %20s %20s\n", "H", "B", "N", "P(>=3 sybils)", "mean sybils", "trials to >=3", "P(success|R=20)", "P(success|R=200)")
	fmt.Println(strings.Repeat("-", 96))

	signer := edKey(0x5a)
	R := 200
	for _, H := range []int{10, 20} {
		for _, B := range []int{2, 5, 10, 15, 20, 30} {
			N := H + B
			cs := make([]cand, 0, N)
			for i := 0; i < H; i++ {
				cs = append(cs, newCand(fmt.Sprintf("honest-%03d", i), byte(0x200+i)))
			}
			for i := 0; i < B; i++ {
				cs = append(cs, newCand(fmt.Sprintf("sybil-%03d", i), byte(0x100+i)))
			}
			ge3 := 0
			sum := 0
			max := 0
			for trial := 0; trial < R; trial++ {
				b := makeBeacon(1, randomness(fmt.Sprintf("grind-%d-%d-%d", H, B, trial)), signer)
				res, err := elect(1, b, cs, targetSize, signer)
				if err != nil {
					panic(err)
				}
				s := sybilCount(res.SelectedNodeIDs)
				sum += s
				if s > max {
					max = s
				}
				if s >= 3 {
					ge3++
				}
			}
			p := float64(ge3) / float64(R)
			trials := math.Inf(1)
			if p > 0 {
				trials = 1 / p
			}
			success20 := 1 - math.Pow(1-p, 20)
			success200 := 1 - math.Pow(1-p, float64(R))
			fmt.Printf("%4d %4d %6d %10.4f %12.2f %14.1f %18.4f %18.4f  (max=%d)\n",
				H, B, N, p, float64(sum)/float64(R), trials, success20, success200, max)
		}
	}
	fmt.Println()
}

// ---- gradient helpers ----

func vec2(x, y float64) []float64 { return []float64{x, y} }

func meanOf(gs [][]float64) []float64 {
	out := make([]float64, len(gs[0]))
	for _, g := range gs {
		for i, v := range g {
			out[i] += v
		}
	}
	for i := range out {
		out[i] /= float64(len(gs))
	}
	return out
}

func sub(a, b []float64) []float64 {
	out := make([]float64, len(a))
	for i := range a {
		out[i] = a[i] - b[i]
	}
	return out
}

func norm2(a []float64) float64 {
	s := 0.0
	for _, v := range a {
		s += v * v
	}
	return math.Sqrt(s)
}

func fmtVec(v []float64) string {
	parts := make([]string, len(v))
	for i, x := range v {
		parts[i] = fmt.Sprintf("%+.4f", x)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

// runAggregate runs the real runtime aggregation with a configured f and prints
// the selection and the deviation from the honest-only mean.
func runAggregate(label string, updates [][]float64, byz map[int]bool, f int) {
	mean, selected, scores, err := internal.MultiKrumAggregate(updates, f, 0)
	if err != nil {
		fmt.Printf("%s\n  f=%d n=%d: REJECTED: %v\n", label, f, len(updates), err)
		return
	}
	selByz := 0
	for _, idx := range selected {
		if byz[idx] {
			selByz++
		}
	}
	honestIdx := make([]int, 0, len(updates))
	for i := range updates {
		if !byz[i] {
			honestIdx = append(honestIdx, i)
		}
	}
	honestMean := meanOf(updatesFor(updates, honestIdx))
	dev := norm2(sub(mean, honestMean))
	fmt.Printf("%s\n  n=%d f=%d m=%d selected=%v (byzantine selected=%d)\n", label, len(updates), f, len(selected), selected, selByz)
	fmt.Printf("  aggregate=%s\n  honest-only mean=%s\n  |aggregate - honest mean| = %.6f\n", fmtVec(mean), fmtVec(honestMean), dev)
	fmt.Printf("  Krum scores: %v\n", scores)
	fmt.Println()
}

func updatesFor(updates [][]float64, idx []int) [][]float64 {
	out := make([][]float64, len(idx))
	for i, j := range idx {
		out[i] = updates[j]
	}
	return out
}

// ---- Experiment 3: Byzantine-majority committee + configured f too small ----

func expMajority() {
	fmt.Println("=== Experiment 3: Byzantine-majority committee, runtime f too small ===")
	fmt.Println("The runtime guard is n > 2f+2 on the number of gradients and the CONFIGURED f.")
	fmt.Println("It does not know the Byzantine count. Cases use a 5-node committee with 3 Byzantine.")
	fmt.Println()

	// A: 3 Byzantine colluding far from the honest cluster, f=1.
	// n=5 > 2*1+2=4, so the guard passes; Multi-Krum with f=1 may or may not select them.
	updatesA := [][]float64{
		vec2(5.0, 5.0),  // byz 0
		vec2(5.1, 4.9),  // byz 1
		vec2(4.9, 5.1),  // byz 2
		vec2(0.1, 0.2),  // honest 3
		vec2(-0.1, 0.15), // honest 4
	}
	byzA := map[int]bool{0: true, 1: true, 2: true}
	runAggregate("A1. 3 Byzantine FAR from honest cluster, f=1 (n=5)", updatesA, byzA, 1)
	runAggregate("A2. same, f=3 (n=5; 5 > 2*3+2 is false)", updatesA, byzA, 3)

	// B: 3 Byzantine INSIDE the honest cluster (small offset), f=2.
	// n=7 > 2*2+2=6, so the guard passes; the theorem needs exactly f Byzantine.
	updatesB := [][]float64{
		vec2(0.02, 0.00),  // byz 0, inside cluster
		vec2(-0.01, 0.03), // byz 1, inside cluster
		vec2(0.01, -0.02), // byz 2, inside cluster
		vec2(0.10, 0.20),  // honest 3
		vec2(-0.10, 0.15), // honest 4
		vec2(0.05, -0.10), // honest 5
		vec2(-0.05, -0.05), // honest 6
	}
	byzB := map[int]bool{0: true, 1: true, 2: true}
	runAggregate("B1. 3 Byzantine INSIDE honest cluster, f=2 (n=7)", updatesB, byzB, 2)
	runAggregate("B2. same, f=3 (n=7; 7 > 2*3+2 is false)", updatesB, byzB, 3)

	// C: 2 Byzantine far, 3 honest, f=1: the guard passes and Multi-Krum should be safe
	// under the separation model, as a control.
	updatesC := [][]float64{
		vec2(8.0, 8.0),  // byz 0
		vec2(8.2, 7.8),  // byz 1
		vec2(0.1, 0.2),  // honest 2
		vec2(-0.1, 0.15), // honest 3
		vec2(0.05, -0.05), // honest 4
	}
	byzC := map[int]bool{0: true, 1: true}
	runAggregate("C. 2 Byzantine FAR, 3 honest, f=1 (n=5) [control]", updatesC, byzC, 1)

	// D: exactly 2 Byzantine, n=7, f=2, but INSIDE the honest cluster.
	// This isolates the separation hypothesis: the count is exactly f, but the
	// theorem's hsep (every Byzantine at distance >= D from every honest) fails.
	updatesD := [][]float64{
		vec2(0.02, 0.00),  // byz 0, inside cluster
		vec2(-0.01, 0.03), // byz 1, inside cluster
		vec2(0.10, 0.20),  // honest 2
		vec2(-0.10, 0.15), // honest 3
		vec2(0.05, -0.10), // honest 4
		vec2(-0.05, -0.05), // honest 5
		vec2(0.00, 0.12),  // honest 6
	}
	byzD := map[int]bool{0: true, 1: true}
	runAggregate("D. 2 Byzantine INSIDE honest cluster, exactly f=2, n=7", updatesD, byzD, 2)

	// E: exactly 2 Byzantine, far from the honest cluster, n=7, f=2: control
	// where the separation hypothesis holds, so the Lean theorem applies.
	updatesE := [][]float64{
		vec2(6.0, 6.0),  // byz 0, far
		vec2(6.1, 5.9),  // byz 1, far
		vec2(0.10, 0.20), // honest 2
		vec2(-0.10, 0.15), // honest 3
		vec2(0.05, -0.10), // honest 4
		vec2(-0.05, -0.05), // honest 5
		vec2(0.00, 0.12),  // honest 6
	}
	byzE := map[int]bool{0: true, 1: true}
	runAggregate("E. 2 Byzantine FAR, exactly f=2, n=7 [control: separation holds]", updatesE, byzE, 2)
	fmt.Println()
}

// ---- Experiment 4: exact Krum score ties and index tie-break ----

func expTies() {
	fmt.Println("=== Experiment 4: exact Krum score ties / index tie-break ===")
	fmt.Println("The Go selector breaks exact score ties by ascending candidate index.")
	fmt.Println("The Lean theorem krum_selection_safe assumes a STRICT separation inequality,")
	fmt.Println("so ties are outside its hypothesis. Search grid configurations for a case where")
	fmt.Println("a Byzantine candidate is selected and an honest candidate with the SAME score is not.")
	fmt.Println()

	rng := rand.New(rand.NewSource(20261223))
	grid := []float64{-3, -2, -1, 0, 1, 2, 3}
	coords := func() []float64 {
		return []float64{float64(grid[rng.Intn(len(grid))]), float64(grid[rng.Intn(len(grid))])}
	}
	found := 0
	trials := 0
	for trials < 300000 && found < 5 {
		trials++
		n := 6
		f := 1
		updates := make([][]float64, n)
		for i := range updates {
			updates[i] = coords()
		}
		// Byzantine is index 0; honest 1..5.
		selected, scores, err := internal.MultiKrumSelect(updates, f, 0)
		if err != nil {
			continue
		}
		selSet := make(map[int]bool, len(selected))
		for _, idx := range selected {
			selSet[idx] = true
		}
		// Need the Byzantine selected, an honest not selected, equal scores, Byzantine index lower.
		for _, h := range []int{1, 2, 3, 4, 5} {
			if selSet[h] {
				continue
			}
			if selSet[0] && scores[0] == scores[h] {
				found++
				fmt.Printf("HIT %d: n=%d f=%d m=%d\n  updates:\n", found, n, f, len(selected))
				for i, u := range updates {
					tag := "honest"
					if i == 0 {
						tag = "BYZ"
					}
					fmt.Printf("   [%d] %-6s %v score=%v\n", i, tag, u, scores[i])
				}
				fmt.Printf("  selected=%v (tie-break by index; Byzantine 0 beats honest %d at equal score %v)\n\n",
					selected, h, scores[0])
				break
			}
		}
	}
	if found == 0 {
		fmt.Printf("No hit in %d grid configurations. Exact ties remain constructible by symmetry in\n", trials)
		fmt.Println("principle, but this particular grid search did not produce one; the index tie-break")
		fmt.Println("is nonetheless the documented Go behaviour and is outside the Lean strict-inequality hypothesis.")
	} else {
		fmt.Printf("Search: %d configurations evaluated, %d hits.\n", trials, found)
	}
	fmt.Println()
}

// ---- Experiment 5: beacon replay / retime / equivocation ----

func expBeacon() {
	fmt.Println("=== Experiment 5: beacon replay / retime / signer equivocation ===")
	signer := edKey(0x5a)
	b1 := makeBeacon(1, randomness("exp5-e1"), signer)
	alt := makeBeacon(1, randomness("exp5-e1-alt"), signer) // second valid beacon, same epoch

	// Cross-epoch replay: epoch-1 beacon presented for epoch 2.
	_, err := elect(2, b1, []cand{newCand("honest-00", 0x30)}, 1, signer)
	fmt.Printf("A. epoch-1 beacon presented for epoch 2: err=%v\n", err)

	// Retime: keep the signature but change IssuedAtUnix (unsigned modification).
	retimed := b1
	retimed.IssuedAtUnix = 1234567890
	_, err = elect(1, retimed, []cand{newCand("honest-00", 0x30)}, 1, signer)
	fmt.Printf("B. epoch-1 beacon with IssuedAtUnix changed (signature not re-made): err=%v\n", err)

	// Same-epoch equivocation: two distinct beacons validly signed by the trusted key.
	cfg := hbft.ElectionConfig{DomainTag: []byte(domainTag), BeaconProvider: provider(signer)}
	c1 := makeCandidates(1, b1, []cand{newCand("honest-00", 0x30)})
	c2 := makeCandidates(1, alt, []cand{newCand("honest-00", 0x30)})
	r1, e1 := hbft.ElectCommittee(1, b1, c1, 1, cfg)
	r2, e2 := hbft.ElectCommittee(1, alt, c2, 1, cfg)
	fmt.Printf("C. two distinct same-epoch beacons, both validly signed:\n")
	fmt.Printf("   beacon A -> err=%v root=%s\n   beacon B -> err=%v root=%s\n", e1, r1.CommitteeRootHash, e2, r2.CommitteeRootHash)
	fmt.Println("   Both are accepted; the runtime has no beacon-agreement/equivocation check.")
	fmt.Println("   This is the trusted-signing authority equivocating, not a third-party forgery.")
	fmt.Println()
}

// ---- Experiment 2b: grind to a Byzantine-majority committee, then aggregate ----

func expGrindToAggregation() {
	fmt.Println("=== Experiment 2b: grind to a Byzantine-majority committee, then aggregate ===")
	signer := edKey(0x5a)
	H, B := 10, 10
	cs := make([]cand, 0, H+B)
	for i := 0; i < H; i++ {
		cs = append(cs, newCand(fmt.Sprintf("honest-%03d", i), byte(0x200+i)))
	}
	for i := 0; i < B; i++ {
		cs = append(cs, newCand(fmt.Sprintf("sybil-%03d", i), byte(0x100+i)))
	}
	for trial := 0; trial < 200; trial++ {
		b := makeBeacon(1, randomness(fmt.Sprintf("chain-%d", trial)), signer)
		res, err := elect(1, b, cs, targetSize, signer)
		if err != nil {
			panic(err)
		}
		s := sybilCount(res.SelectedNodeIDs)
		if s < 3 {
			continue
		}
		updates := make([][]float64, len(res.SelectedNodeIDs))
		for i, id := range res.SelectedNodeIDs {
			if strings.HasPrefix(id, "sybil-") {
				updates[i] = vec2(5.0+float64(i)*0.1, 5.0)
			} else {
				updates[i] = vec2(float64(i)*0.01, float64(i)*0.02)
			}
		}
		mean, selected, scores, err := internal.MultiKrumAggregate(updates, 1, 0)
		if err != nil {
			panic(err)
		}
		fmt.Printf("first trial with >=3 sybils: trial=%d committee=%v sybils=%d\n", trial, res.SelectedNodeIDs, s)
		fmt.Printf("  f=1 n=5 selected=%v aggregate=%s scores=%v\n", selected, fmtVec(mean), scores)
		fmt.Println("  The aggregate is dominated by the 3 colluding sybil gradients; the round")
		fmt.Println("  passes the configured-f guard and quorum.")
		return
	}
	fmt.Println("No trial with >=3 sybils in 200; see the table above.")
	fmt.Println()
}

func main() {
	fmt.Println("Sovereign-Mohawk-Proto adversarial residual simulation (2026-12-23)")
	fmt.Println("EMPIRICAL ONLY: uses the real repository election/aggregation code; not a proof.")
	fmt.Println()
	expSybilOnly()
	expGrind()
	expGrindToAggregation()
	expMajority()
	expTies()
	expBeacon()
	fmt.Println("Done.")
}