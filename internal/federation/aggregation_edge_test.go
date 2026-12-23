package federation

import (
	"context"
	"math"
	"reflect"
	"testing"

	rootinternal "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

// TestCommitteeAggregationRejectsAtNLe2F2WithoutLoweringFOrFallingBack pins
// the aggregation guard contract in aggregateCommittee: when the configured
// Byzantine tolerance cannot satisfy n > 2f+2 the round is rejected with
// reason aggregation_rejected. The helper computes a weaker f in a loop but
// must NOT use it: no silently capped tolerance and no mean fallback.
//
// Boundary with frac 0.4:
//   - n=10 -> configured f=4 and n == 2f+2, so the guard is unavailable and
//     the round must be rejected (a capping implementation would aggregate
//     with f=3 here).
//   - n=11 -> n > 2*4+2, so the configured f=4 is used and the round
//     aggregates; the result must equal MultiKrumAggregate(updates, 4, 0).
func TestCommitteeAggregationRejectsAtNLe2F2WithoutLoweringFOrFallingBack(t *testing.T) {
	t.Run("n equals 2f+2 rejects instead of capping f", func(t *testing.T) {
		const (
			frac        = 0.4
			n           = 10
			configuredF = 4 // int(0.4*10)
		)
		if 2*configuredF+2 != n {
			t.Fatalf("test setup: n=%d is not 2f+2 for f=%d", n, configuredF)
		}
		cfg := federationTestRPCHandlerConfig()
		cfg.ByzantineToleranceFrac = frac
		nodeIDs := make([]string, n)
		for i := range nodeIDs {
			nodeIDs[i] = string(rune('a' + i))
		}
		f := newCommitteeFixture(t, nodeIDs, n, cfg, 301)

		gradients := make([]*GradientMessage, 0, n)
		updates := make([][]float64, 0, n)
		for i, id := range nodeIDs {
			value := 1.0
			if i == n-1 {
				value = 1e6 // Byzantine outlier that must not leak if aggregated
			}
			g := signTestGradient(t, f.ids, id, 1, []float64{value})
			gradients = append(gradients, g)
			updates = append(updates, []float64{value})
		}

		got := f.aggregate(gradients...)
		if got != nil {
			t.Fatalf("aggregated with n=%d == 2f+2 (configured f=%d): %+v; the round must be rejected, not aggregated with a capped f", n, configuredF, got)
		}
		ev := f.handler.LastCommitteeEvidence()
		if !ev.Skipped {
			t.Fatalf("skip evidence not recorded: %+v", ev)
		}
		if ev.SkipReason != "aggregation_rejected" {
			t.Fatalf("skip reason = %q, want aggregation_rejected (not election_failed/under_quorum)", ev.SkipReason)
		}
		// The reduced f=3 is computed only for diagnosis; it must never be
		// used. The evidence records it so the rejection is auditable, and
		// it must differ from the configured tolerance.
		if ev.LocalF != configuredF-1 {
			t.Errorf("evidence local_f = %d, want the reduced diagnostic value %d (configured %d was rejected, not used)", ev.LocalF, configuredF-1, configuredF)
		}
		if ev.LocalF == configuredF {
			t.Errorf("evidence local_f = configured f=%d; the weaker f must not be reported as used", configuredF)
		}
		// The committee itself was valid: the root is populated and every
		// gradient was authenticated, so the rejection is purely the local
		// Multi-Krum guard, not an election or quorum failure.
		if ev.CommitteeRoot == "" || len(ev.Selected) != n || len(ev.Participating) != n {
			t.Fatalf("evidence shows an election/quorum problem, not a local guard rejection: %+v", ev)
		}
		if f.handler.Stats()["gradients_aggregated"] != int64(0) {
			t.Errorf("gradients_aggregated = %v, want 0: a rejected round must not publish an aggregate",
				f.handler.Stats()["gradients_aggregated"])
		}
	})

	t.Run("control same batch with f=0 aggregates", func(t *testing.T) {
		cfg := federationTestRPCHandlerConfig()
		cfg.ByzantineToleranceFrac = 0
		nodeIDs := make([]string, 10)
		for i := range nodeIDs {
			nodeIDs[i] = string(rune('a' + i))
		}
		f := newCommitteeFixture(t, nodeIDs, 10, cfg, 302)
		gradients := make([]*GradientMessage, 0, 10)
		for i, id := range nodeIDs {
			value := 1.0
			if i == 9 {
				value = 1e6
			}
			gradients = append(gradients, signTestGradient(t, f.ids, id, 1, []float64{value}))
		}
		got := f.aggregate(gradients...)
		if got == nil {
			t.Fatal("control round with f=0 was rejected; the rejection above must be attributable to the guard, not the data")
		}
		ev := f.handler.LastCommitteeEvidence()
		if ev.SkipReason != "" || ev.Method != "multi-krum" || ev.LocalF != 0 {
			t.Fatalf("control evidence = %+v, want method multi-krum local_f 0 and no skip", ev)
		}
	})

	t.Run("n=2f+3 accepts and uses the configured f", func(t *testing.T) {
		const (
			frac        = 0.4
			n           = 11
			configuredF = 4 // int(0.4*11)
		)
		if n <= 2*configuredF+2 {
			t.Fatalf("test setup: n=%d is not > 2f+2 for f=%d", n, configuredF)
		}
		cfg := federationTestRPCHandlerConfig()
		cfg.ByzantineToleranceFrac = frac
		nodeIDs := make([]string, n)
		for i := range nodeIDs {
			nodeIDs[i] = string(rune('a' + i))
		}
		f := newCommitteeFixture(t, nodeIDs, n, cfg, 303)

		gradients := make([]*GradientMessage, 0, n)
		updates := make([][]float64, 0, n)
		for i, id := range nodeIDs {
			value := 1.0
			if i == n-1 {
				value = 1e6
			}
			gradients = append(gradients, signTestGradient(t, f.ids, id, 1, []float64{value}))
			updates = append(updates, []float64{value})
		}
		got := f.aggregate(gradients...)
		if got == nil {
			t.Fatal("round with n=2f+3 was rejected; the guard must accept it")
		}
		ev := f.handler.LastCommitteeEvidence()
		if ev.SkipReason != "" || ev.Method != "multi-krum" || ev.LocalF != configuredF {
			t.Fatalf("evidence = %+v, want method multi-krum local_f=%d and no skip (the configured f must be used, not a weaker one)", ev, configuredF)
		}
		// The published aggregate must be exactly Multi-Krum with the
		// configured f, not a plain mean and not a weaker-f selection.
		wantMean, wantSelected, _, err := rootinternal.MultiKrumAggregate(updates, configuredF, 0)
		if err != nil {
			t.Fatalf("reference MultiKrumAggregate(f=%d): %v", configuredF, err)
		}
		if !reflect.DeepEqual(got.GradientData, wantMean) {
			t.Errorf("aggregate data = %v, want Multi-Krum(f=%d) mean %v", got.GradientData, configuredF, wantMean)
		}
		// The outlier must be excluded: the mean is the tight-cluster mean,
		// not the mean of all 11 gradients.
		if got.GradientData[0] > 2 {
			t.Errorf("aggregate = %v, want the tight-cluster mean (~1); the 1e6 outlier leaked", got.GradientData)
		}
		allMean := 0.0
		for _, u := range updates {
			allMean += u[0]
		}
		allMean /= float64(len(updates))
		if math.Abs(got.GradientData[0]-allMean) < 1e-9 {
			t.Errorf("aggregate %v equals the unfiltered mean %v; the Byzantine outlier was not filtered", got.GradientData, allMean)
		}
		_ = wantSelected
	})
}

// TestCommitteeQuorumIsMaxOfCommitteeTargetAndTier verifies committeeQuorum()
// returns max(committeeTargetSize, MinQuorumSize) in both orderings and that
// the handler skips with under_quorum (before Multi-Krum runs) when the
// authenticated kept set is below that quorum, even though the Multi-Krum
// precondition would be satisfied.
func TestCommitteeQuorumIsMaxOfCommitteeTargetAndTier(t *testing.T) {
	build := func(t *testing.T, minQuorum, target int, epoch uint64, nodeIDs []string) *committeeFixture {
		t.Helper()
		cfg := federationTestRPCHandlerConfig()
		cfg.MinQuorumSize = minQuorum
		return newCommitteeFixture(t, nodeIDs, target, cfg, epoch)
	}
	electedGradients := func(t *testing.T, f *committeeFixture, ids []string) []*GradientMessage {
		t.Helper()
		out := make([]*GradientMessage, 0, len(ids))
		for _, id := range ids {
			out = append(out, signTestGradient(t, f.ids, id, 1, []float64{1}))
		}
		return out
	}

	t.Run("committeeQuorum is max(target, minQuorum)", func(t *testing.T) {
		nodeIDs := []string{"node-a", "node-b", "node-c", "node-d", "node-e", "node-f", "node-g"}
		targetFirst := build(t, 5, 7, 311, nodeIDs)
		if got, want := targetFirst.handler.committeeQuorum(), 7; got != want {
			t.Errorf("committeeQuorum with target=7 minQuorum=5 = %d, want max = %d", got, want)
		}
		minFirst := build(t, 9, 5, 312, nodeIDs)
		if got, want := minFirst.handler.committeeQuorum(), 9; got != want {
			t.Errorf("committeeQuorum with target=5 minQuorum=9 = %d, want max = %d", got, want)
		}
		equal := build(t, 6, 6, 313, nodeIDs)
		if got, want := equal.handler.committeeQuorum(), 6; got != want {
			t.Errorf("committeeQuorum with target=min=6 = %d, want 6", got)
		}
	})

	t.Run("tier quorum above target skips before Multi-Krum", func(t *testing.T) {
		// 9 candidates, target 5, tier quorum 7. Five elected gradients are
		// authenticated and would pass Multi-Krum (n=5, f=0 -> 5 > 2), but
		// the round must still skip: the quorum check precedes aggregation.
		nodeIDs := []string{"node-a", "node-b", "node-c", "node-d", "node-e", "node-f", "node-g", "node-h", "node-i"}
		f := build(t, 7, 5, 314, nodeIDs)
		result, err := f.election.Elect(context.Background(), f.epoch, f.candidates, 5)
		if err != nil {
			t.Fatalf("elect: %v", err)
		}
		if len(result.SelectedNodeIDs) != 5 {
			t.Fatalf("elected %d, want 5", len(result.SelectedNodeIDs))
		}
		kept := electedGradients(t, f, result.SelectedNodeIDs)
		// Two additional authenticated gradients from unelected nodes: they
		// must not be aggregated or counted toward the quorum.
		kept = append(kept,
			signTestGradient(t, f.ids, "node-h", 1, []float64{1}),
			signTestGradient(t, f.ids, "node-i", 1, []float64{1}),
		)

		got := f.aggregate(kept...)
		if got != nil {
			t.Fatalf("aggregated with %d authenticated gradients but tier quorum %d: %+v", len(kept), 7, got)
		}
		ev := f.handler.LastCommitteeEvidence()
		if !ev.Skipped || ev.SkipReason != "under_quorum" {
			t.Fatalf("skip evidence = skipped=%v reason=%q, want under_quorum", ev.Skipped, ev.SkipReason)
		}
		if ev.Quorum != 7 {
			t.Errorf("evidence quorum = %d, want max(target=5, tier=7) = 7", ev.Quorum)
		}
		if len(ev.Participating) != 5 {
			t.Errorf("evidence participating = %v, want the 5 elected gradients (unextended to 7)", ev.Participating)
		}
		if ev.CommitteeRoot == "" {
			t.Error("skip evidence lost the committee root; the skip should be a quorum shortfall, not an election failure")
		}
		if f.handler.Stats()["gradients_aggregated"] != int64(0) {
			t.Errorf("gradients_aggregated = %v, want 0", f.handler.Stats()["gradients_aggregated"])
		}
	})

	t.Run("target quorum above tier skips before Multi-Krum", func(t *testing.T) {
		// Opposite ordering: target 7 > tier quorum 5. Seven elected
		// gradients must be required; with 5 elected + 2 unelected the round
		// skips even though the tier quorum alone would accept 5.
		nodeIDs := []string{"node-a", "node-b", "node-c", "node-d", "node-e", "node-f", "node-g", "node-h", "node-i"}
		f := build(t, 5, 7, 315, nodeIDs)
		result, err := f.election.Elect(context.Background(), f.epoch, f.candidates, 7)
		if err != nil {
			t.Fatalf("elect: %v", err)
		}
		if len(result.SelectedNodeIDs) != 7 {
			t.Fatalf("elected %d, want 7", len(result.SelectedNodeIDs))
		}
		kept := electedGradients(t, f, result.SelectedNodeIDs[:5])
		kept = append(kept,
			signTestGradient(t, f.ids, "node-h", 1, []float64{1}),
			signTestGradient(t, f.ids, "node-i", 1, []float64{1}),
		)
		got := f.aggregate(kept...)
		if got != nil {
			t.Fatalf("aggregated with 5 elected gradients and target quorum 7: %+v", got)
		}
		ev := f.handler.LastCommitteeEvidence()
		if !ev.Skipped || ev.SkipReason != "under_quorum" || ev.Quorum != 7 {
			t.Fatalf("skip evidence = skipped=%v reason=%q quorum=%d, want under_quorum quorum 7", ev.Skipped, ev.SkipReason, ev.Quorum)
		}
	})

	t.Run("control: quorum met aggregates", func(t *testing.T) {
		nodeIDs := []string{"node-a", "node-b", "node-c", "node-d", "node-e", "node-f", "node-g"}
		f := build(t, 5, 5, 316, nodeIDs)
		result, err := f.election.Elect(context.Background(), f.epoch, f.candidates, 5)
		if err != nil {
			t.Fatalf("elect: %v", err)
		}
		got := f.aggregate(electedGradients(t, f, result.SelectedNodeIDs)...)
		if got == nil {
			t.Fatal("control round with quorum met was rejected")
		}
		if ev := f.handler.LastCommitteeEvidence(); ev.SkipReason != "" || ev.Method != "multi-krum" {
			t.Fatalf("control evidence = %+v, want no skip and method multi-krum", ev)
		}
	})
}

// TestCommitteeAsyncPathHasSameSkipSemantics checks the async flush path skips
// with the same structured reasons and never publishes a fallback: n<=2f+2
// yields aggregation_rejected, and a tier quorum above the elected set yields
// under_quorum with the max quorum recorded.
func TestCommitteeAsyncPathHasSameSkipSemantics(t *testing.T) {
	t.Run("n equals 2f+2 rejects asynchronously", func(t *testing.T) {
		cfg := federationTestRPCHandlerConfig()
		cfg.AsyncMode = true
		cfg.StalenessWindow = 3
		cfg.ByzantineToleranceFrac = 0.4 // f=4 at n=10 == 2f+2
		nodeIDs := make([]string, 10)
		for i := range nodeIDs {
			nodeIDs[i] = string(rune('a' + i))
		}
		f := newCommitteeFixture(t, nodeIDs, 10, cfg, 321)
		for i, id := range nodeIDs {
			value := 1.0
			if i == 9 {
				value = 1e6
			}
			f.handler.bufferGradient(signTestGradient(t, f.ids, id, 1, []float64{value}))
		}
		f.handler.flushAsync(context.Background())

		if f.lastAggregate != nil {
			t.Fatalf("async path published an aggregate with n=10 == 2f+2: %+v", f.lastAggregate)
		}
		ev := f.handler.LastCommitteeEvidence()
		if !ev.Skipped || ev.SkipReason != "aggregation_rejected" {
			t.Fatalf("async skip evidence = skipped=%v reason=%q, want aggregation_rejected", ev.Skipped, ev.SkipReason)
		}
		if ev.LocalF != 3 {
			t.Errorf("async evidence local_f = %d, want the diagnostic reduced value 3 (configured 4 rejected)", ev.LocalF)
		}
	})

	t.Run("quorum shortfall skips asynchronously with max quorum", func(t *testing.T) {
		cfg := federationTestRPCHandlerConfig()
		cfg.AsyncMode = true
		cfg.StalenessWindow = 3
		cfg.MinQuorumSize = 7
		nodeIDs := []string{"node-a", "node-b", "node-c", "node-d", "node-e", "node-f", "node-g", "node-h", "node-i"}
		f := newCommitteeFixture(t, nodeIDs, 5, cfg, 322)
		result, err := f.election.Elect(context.Background(), f.epoch, f.candidates, 5)
		if err != nil {
			t.Fatalf("elect: %v", err)
		}
		for _, id := range result.SelectedNodeIDs {
			f.handler.bufferGradient(signTestGradient(t, f.ids, id, 1, []float64{1}))
		}
		// Two unelected authenticated gradients must not be aggregated.
		f.handler.bufferGradient(signTestGradient(t, f.ids, "node-h", 1, []float64{1}))
		f.handler.bufferGradient(signTestGradient(t, f.ids, "node-i", 1, []float64{1}))

		f.handler.flushAsync(context.Background())
		if f.lastAggregate != nil {
			t.Fatalf("async path published an under-quorum aggregate: %+v", f.lastAggregate)
		}
		ev := f.handler.LastCommitteeEvidence()
		if !ev.Skipped || ev.SkipReason != "under_quorum" || ev.Quorum != 7 {
			t.Fatalf("async skip evidence = skipped=%v reason=%q quorum=%d, want under_quorum quorum 7", ev.Skipped, ev.SkipReason, ev.Quorum)
		}
		if len(ev.Participating) != 5 {
			t.Errorf("async participating = %v, want the 5 elected gradients", ev.Participating)
		}
	})
}

// TestCommitteeAggregationRejectionPublishesNoMeanFallback drives the exact
// reported failure mode: a round that the local guard rejects must not fall
// back to a plain mean of the same gradients. The control shows the gradients
// are otherwise aggregatable, so the absence of an aggregate is the guard's
// decision, not bad data.
func TestCommitteeAggregationRejectionPublishesNoMeanFallback(t *testing.T) {
	cfg := federationTestRPCHandlerConfig()
	cfg.ByzantineToleranceFrac = 0.4 // f=4 at n=10 == 2f+2
	nodeIDs := make([]string, 10)
	for i := range nodeIDs {
		nodeIDs[i] = string(rune('a' + i))
	}
	f := newCommitteeFixture(t, nodeIDs, 10, cfg, 331)

	gradients := make([]*GradientMessage, 0, 10)
	for i, id := range nodeIDs {
		value := 1.0
		if i == 9 {
			value = 1e6
		}
		gradients = append(gradients, signTestGradient(t, f.ids, id, 1, []float64{value}))
	}
	if got := f.aggregate(gradients...); got != nil {
		t.Fatalf("rejected round published %+v; want nil (no mean fallback)", got)
	}
	if f.lastAggregate != nil {
		t.Fatalf("aggregation callback fired for a rejected round: %+v", f.lastAggregate)
	}
	ev := f.handler.LastCommitteeEvidence()
	if !ev.Skipped || ev.SkipReason != "aggregation_rejected" {
		t.Fatalf("evidence = %+v, want aggregation_rejected", ev)
	}
	// The same gradients with the guard satisfied (f=0) do publish, proving
	// the data is valid and the rejection is the guard.
	cfg0 := federationTestRPCHandlerConfig()
	cfg0.ByzantineToleranceFrac = 0
	f0 := newCommitteeFixture(t, nodeIDs, 10, cfg0, 332)
	if got := f0.aggregate(gradients...); got == nil {
		t.Fatal("control with f=0 rejected the same gradients; the rejection must be the guard, not the data")
	}
}
