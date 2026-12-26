package reputation

import (
	"math"
	"strings"
	"testing"
)

func vec(values ...float64) []float64 {
	out := make([]float64, len(values))
	copy(out, values)
	return out
}

func addScaled(base []float64, scale float64) []float64 {
	out := make([]float64, len(base))
	for i, v := range base {
		out[i] = v * scale
	}
	return out
}

func closeTo(a, b float64, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func TestTrustedReferenceFailsClosedWhenMissing(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Mode = ModeTrusted
	cfg.MinHistory = 2
	tr, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	_, err = tr.Apply([]string{"a", "b"}, [][]float64{vec(1, 2, 3), vec(4, 5, 6)}, 0)
	if err == nil {
		t.Fatal("trusted mode without a reference must fail closed, got nil error")
	}
}

func TestProvisionalFirstRoundDownweightsOutlierNotQuarantine(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Mode = ModeProvisional
	cfg.Window = 8
	cfg.MinHistory = 2
	cfg.UpdateReferenceEvery = 0 // freeze after the first batch
	tr, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	// Six honest vectors around 1.0 with real spread, two clear outliers.
	honest := [][]float64{
		{1.0, 1.1, 0.9, 1.2, 0.8, 1.05, 0.95, 1.15},
		{1.2, 0.9, 1.1, 1.0, 0.95, 1.1, 0.9, 1.05},
		{0.9, 1.0, 1.15, 0.95, 1.1, 1.05, 1.2, 0.9},
		{1.1, 1.05, 0.95, 1.15, 1.0, 0.9, 1.15, 1.0},
		{1.05, 0.95, 1.0, 1.1, 0.9, 1.15, 1.0, 1.2},
		{1.15, 1.1, 1.0, 1.05, 1.2, 0.95, 0.95, 1.1},
	}
	outliers := [][]float64{
		{100, 100, 100, 100, 100, 100, 100, 100},
		{-100, -100, -100, -100, -100, -100, -100, -100},
	}
	nodes := []string{"h0", "h1", "h2", "h3", "h4", "h5", "x0", "x1"}
	res, err := tr.Apply(nodes, append(honest, outliers...), 0)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if res.Reference == nil {
		t.Fatal("provisional Apply returned no reference")
	}
	if !closeTo(res.Reference[0], 1.0, 0.2) {
		t.Fatalf("provisional reference[0]=%v, want near the honest median 1.0", res.Reference[0])
	}
	for i, d := range res.Decisions {
		if i < 6 {
			if d.Action != ActionAccept {
				t.Errorf("honest %s action=%s, want accept; residual=%.3f dispersion=%.6f", d.Node, d.Action, d.Residual, d.Dispersion)
			}
			continue
		}
		// A single-round clear outlier must be downweighted, not hard-banned.
		if d.Action != ActionDownweight {
			t.Errorf("outlier %s action=%s, want downweight on the first round", d.Node, d.Action)
		}
		if d.Weight >= 1 {
			t.Errorf("outlier %s weight=%v, want < 1", d.Node, d.Weight)
		}
	}
	if len(res.Quarantined) != 0 {
		t.Errorf("first round quarantined %v, want none", res.Quarantined)
	}
}

func TestCumulativeLowBiasLowVarianceClusterQuarantined(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Mode = ModeProvisional
	cfg.Window = 8
	cfg.MinHistory = 4
	cfg.UpdateReferenceEvery = 0
	cfg.MinCumulativeBias = 0.02
	cfg.MaxDispersion = 0.001
	tr, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	nodes := []string{"h0", "h1", "h2", "h3", "h4", "h5", "a0", "a1"}
	// Honest clients have real per-round spread; the adaptive pair has a tiny
	// deterministic jitter and a persistent +0.05 offset.
	honest := func(node string, round int) []float64 {
		out := make([]float64, 16)
		for j := range out {
			out[j] = 1.0 + 0.5*math.Sin(float64(round+j*3+len(node))*0.7)
		}
		return out
	}
	adaptive := func(round int) []float64 {
		out := make([]float64, 16)
		for j := range out {
			out[j] = 1.05 + 0.001*math.Sin(float64(round+j*2)*0.3)
		}
		return out
	}
	var lastRes Result
	for round := 0; round < 8; round++ {
		vectors := make([][]float64, 0, 8)
		for i := 0; i < 6; i++ {
			vectors = append(vectors, honest(nodes[i], round))
		}
		vectors = append(vectors, adaptive(round), adaptive(round+1))
		var err error
		lastRes, err = tr.Apply(nodes, vectors, round)
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		if round < 3 {
			for _, n := range []string{"a0", "a1"} {
				for _, d := range lastRes.Decisions {
					if d.Node == n && d.Action == ActionQuarantine {
						t.Errorf("round %d: adaptive %s quarantined before MinHistory", round, n)
					}
				}
			}
		}
	}
	byNode := map[string]Decision{}
	for _, d := range lastRes.Decisions {
		byNode[d.Node] = d
	}
	for _, n := range []string{"a0", "a1"} {
		if byNode[n].Action != ActionQuarantine {
			t.Errorf("adaptive %s final action=%s, want quarantine (dispersion=%.6f bias=%.4f)", n, byNode[n].Action, byNode[n].Dispersion, byNode[n].Bias)
		}
	}
	for _, n := range nodes[:6] {
		if byNode[n].Action == ActionQuarantine {
			t.Errorf("honest %s quarantined (dispersion=%.6f bias=%.4f)", n, byNode[n].Dispersion, byNode[n].Bias)
		}
	}
}

func TestColludingIdenticalClusterQuarantined(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Mode = ModeProvisional
	cfg.Window = 8
	cfg.MinHistory = 4
	cfg.UpdateReferenceEvery = 0
	cfg.MinCumulativeBias = 0.02
	cfg.MaxDispersion = 0.001
	tr, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	nodes := []string{"h0", "h1", "h2", "h3", "h4", "h5", "c0", "c1"}
	for round := 0; round < 8; round++ {
		vectors := make([][]float64, 0, 8)
		for i := 0; i < 6; i++ {
			v := make([]float64, 16)
			for j := range v {
				v[j] = 1.0 + 0.5*math.Sin(float64(round+j*3+i)*0.7)
			}
			vectors = append(vectors, v)
		}
		// Exactly identical shifted vectors, like the live colluding mode.
		vectors = append(vectors, make([]float64, 16), make([]float64, 16))
		for j := range vectors[6] {
			vectors[6][j] = 1.05
			vectors[7][j] = 1.05
		}
		if _, err := tr.Apply(nodes, vectors, round); err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
	}
	byNode := map[string]Decision{}
	// Re-run the final batch to expose the decisions from the last round.
	vectors := make([][]float64, 0, 8)
	for i := 0; i < 6; i++ {
		v := make([]float64, 16)
		for j := range v {
			v[j] = 1.0 + 0.5*math.Sin(float64(7+j*3+i)*0.7)
		}
		vectors = append(vectors, v)
	}
	vectors = append(vectors, make([]float64, 16), make([]float64, 16))
	for j := range vectors[6] {
		vectors[6][j] = 1.05
		vectors[7][j] = 1.05
	}
	res, err := tr.Apply(nodes, vectors, 7)
	if err != nil {
		t.Fatalf("final Apply: %v", err)
	}
	for _, d := range res.Decisions {
		byNode[d.Node] = d
	}
	for _, n := range []string{"c0", "c1"} {
		if byNode[n].Action != ActionQuarantine {
			t.Errorf("colluding %s final action=%s, want quarantine", n, byNode[n].Action)
		}
	}

	for _, n := range nodes[:6] {
		if byNode[n].Action == ActionQuarantine {
			t.Errorf("honest %s quarantined", n)
		}
	}
}

func TestSignFlipNearZeroQuarantined(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Mode = ModeTrusted
	cfg.Window = 8
	cfg.MinHistory = 4
	cfg.MinCumulativeBias = 0.02
	cfg.MaxDispersion = 0.001
	tr, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	trusted := make([]float64, 16)
	for j := range trusted {
		trusted[j] = 1.0
	}
	if err := tr.SetReference(trusted); err != nil {
		t.Fatalf("SetReference: %v", err)
	}
	nodes := []string{"h0", "h1", "h2", "h3", "h4", "h5", "n0", "n1"}
	// origin has a low historical mean but a large
	// offset from the trusted reference. The old mean-normalized dispersion
	// hid it; the reference-normalized dispersion must catch it.
	var lastRes Result
	for round := 0; round < 10; round++ {
		vectors := make([][]float64, 0, 8)
		for i := 0; i < 6; i++ {
			v := make([]float64, 16)
			for j := range v {
				v[j] = 1.0 + 0.5*math.Sin(float64(round+j*3+i)*0.7)
			}
			vectors = append(vectors, v)
		}
		for k := 0; k < 2; k++ {
			v := make([]float64, 16)
			for j := range v {
				v[j] = 0.0 + 0.001*math.Sin(float64(round+j*2+k*5)*0.3)
			}
			vectors = append(vectors, v)
		}
		res, err := tr.Apply(nodes, vectors, round)
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		lastRes = res
		if round < 3 {
			for _, n := range []string{"n0", "n1"} {
				for _, d := range res.Decisions {
					if d.Node == n && d.Action == ActionQuarantine {
						t.Errorf("round %d: sign-flipped %s quarantined before MinHistory", round, n)
					}
				}
			}
		}
	}
	byNode := map[string]Decision{}
	for _, d := range lastRes.Decisions {
		byNode[d.Node] = d
	}
	for _, n := range []string{"n0", "n1"} {
		if byNode[n].Action != ActionQuarantine {
			t.Errorf("sign-flipped %s final action=%s (dispersion=%.6f bias=%.4f), want quarantine", n, byNode[n].Action, byNode[n].Dispersion, byNode[n].Bias)
		}
	}
	for _, n := range nodes[:6] {
		if byNode[n].Action == ActionQuarantine {
			t.Errorf("honest %s quarantined", n)
		}
	}
}

func TestHighVarianceQuietShiftNotQuarantined(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Mode = ModeProvisional
	cfg.Window = 8
	cfg.MinHistory = 4
	cfg.UpdateReferenceEvery = 0
	cfg.MinCumulativeBias = 0.02
	cfg.MaxDispersion = 0.001
	tr, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	nodes := []string{"h0", "h1", "h2", "h3", "h4", "h5", "a0", "a1"}
	// The shifted attackers have the same high per-round spread as honest
	// clients. Their +0.01 mean offset is far below the sampling noise, so no
	// per-node or batch statistic should separate them; this is the
	// indistinguishability limit the full-spectrum report must document.
	for round := 0; round < 20; round++ {
		vectors := make([][]float64, 0, 8)
		for i := 0; i < 6; i++ {
			v := make([]float64, 16)
			for j := range v {
				v[j] = 1.0 + 0.5*math.Sin(float64(round+j*3+i)*0.7)
			}
			vectors = append(vectors, v)
		}
		for k := 0; k < 2; k++ {
			v := make([]float64, 16)
			for j := range v {
				v[j] = 1.01 + 0.5*math.Sin(float64(round+j*3+k*7)*0.7)
			}
			vectors = append(vectors, v)
		}
		res, err := tr.Apply(nodes, vectors, round)
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		for _, d := range res.Decisions {
			if d.Node == "a0" || d.Node == "a1" {
				if d.Action == ActionQuarantine {
					t.Fatalf("round %d: high-variance quiet attacker %s quarantined; this should be indistinguishable", round, d.Node)
				}
			}
		}
	}
}

func TestLowVarianceHonestAtReferenceAccepted(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Mode = ModeProvisional
	cfg.Window = 8
	cfg.MinHistory = 4
	cfg.UpdateReferenceEvery = 0
	cfg.MinCumulativeBias = 0.02
	cfg.MaxDispersion = 0.001
	tr, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	nodes := []string{"h0", "h1", "h2", "h3", "h4", "h5", "h6", "h7"}
	for round := 0; round < 10; round++ {
		vectors := make([][]float64, 0, 8)
		for i := range nodes {
			v := make([]float64, 16)
			for j := range v {
				v[j] = 1.0 + 0.001*math.Sin(float64(round+j*2+i)*0.3)
			}
			vectors = append(vectors, v)
		}
		if _, err := tr.Apply(nodes, vectors, round); err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
	}
	for _, n := range nodes {
		if d, ok := tr.LastDecision(n); ok && d.Action == ActionQuarantine {
			t.Errorf("low-variance honest at the reference mean quarantined: %s", n)
		}
	}
}

func TestLowVarianceShiftedHonestCanBeFlagged(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Mode = ModeTrusted
	cfg.Window = 8
	cfg.MinHistory = 4
	cfg.MinCumulativeBias = 0.02
	cfg.MaxDispersion = 0.001
	tr, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	trusted := make([]float64, 16)
	for j := range trusted {
		trusted[j] = 1.0
	}
	if err := tr.SetReference(trusted); err != nil {
		t.Fatalf("SetReference: %v", err)
	}
	nodes := []string{"h0", "h1", "h2", "h3", "h4", "h5", "h6", "h7"}
	// Characterization test: eight stable honest clients all sitting at
	// 1.05 are statistically identical to a shifted low-variance fake cluster.
	// The detector cannot use a global reference alone to separate them.
	for round := 0; round < 8; round++ {
		vectors := make([][]float64, 0, 8)
		for i := range nodes {
			v := make([]float64, 16)
			for j := range v {
				v[j] = 1.05 + 0.001*math.Sin(float64(round+j*2+i)*0.3)
			}
			vectors = append(vectors, v)
		}
		if _, err := tr.Apply(nodes, vectors, round); err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
	}
	quarantined := 0
	for _, n := range nodes {
		if d, ok := tr.LastDecision(n); ok && d.Action == ActionQuarantine {
			quarantined++
		}
	}
	if quarantined == 0 {
		t.Fatalf("expected the trusted reference to flag the shifted low-variance group; this is the false-positive mode the full-spectrum report must quantify")
	}
	t.Logf("trusted-reference false-positive characterization: %d/%d stable honest clients at 1.05 flagged against a 1.0 reference", quarantined, len(nodes))
}

func TestReferenceDimensionMismatchFailsClosed(t *testing.T) {
	tr, err := New(DefaultConfig())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ref := make([]float64, 4)
	for j := range ref {
		ref[j] = 1.0
	}
	if err := tr.SetReference(ref); err != nil {
		t.Fatalf("SetReference: %v", err)
	}
	nodes := []string{"a", "b"}
	vectors := [][]float64{
		append(append([]float64{}, ref...), 0, 0, 0, 0),
		append(append([]float64{}, ref...), 0, 0, 0, 0),
	}
	if _, err := tr.Apply(nodes, vectors, 0); err == nil {
		t.Fatal("trusted reference dimension mismatch returned nil error")
	} else if !strings.Contains(err.Error(), "dimension") {
		t.Fatalf("error = %v, want a dimension mismatch", err)
	}
}

func TestNonFiniteAndInvalidConfigFailClosed(t *testing.T) {
	if _, err := New(Config{Mode: ModeProvisional, Window: 0}); err == nil {
		t.Error("Window=0 must fail closed")
	}
	if _, err := New(Config{Mode: ModeProvisional, MinHistory: -1}); err == nil {
		t.Error("negative MinHistory must fail closed")
	}
	tr, err := New(DefaultConfig())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := tr.Apply([]string{"a", "b"}, [][]float64{vec(1, 2, math.NaN()), vec(3, 4, 5)}, 0); err == nil {
		t.Error("NaN input must fail closed")
	}
	if _, err := tr.Apply([]string{"a", "b"}, [][]float64{vec(1, 2), vec(3, 4, 5)}, 0); err == nil {
		t.Error("non-rectangular input must fail closed")
	}
}

func TestWeightsAndQuarantine(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Mode = ModeProvisional
	cfg.Window = 4
	cfg.MinHistory = 2
	tr, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	nodes := []string{"a", "b", "c"}
	res, err := tr.Apply(nodes, [][]float64{vec(1, 1), vec(1.1, 0.9), vec(50, 50)}, 0)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(res.Decisions) != len(nodes) {
		t.Fatalf("got %d decisions, want %d", len(res.Decisions), len(nodes))
	}
	weights := make([]float64, len(nodes))
	for i, d := range res.Decisions {
		weights[i] = d.Weight
		if d.Action == ActionQuarantine {
			if d.Weight != 0 {
				t.Errorf("quarantined %s weight=%v, want 0", d.Node, d.Weight)
			}
		}
		if d.Action == ActionDownweight && d.Weight >= 1 {
			t.Errorf("downweighted %s weight=%v, want < 1", d.Node, d.Weight)
		}
	}
	agg, err := WeightedMean([][]float64{vec(1, 1), vec(1.1, 0.9), vec(50, 50)}, weights)
	if err != nil {
		t.Fatalf("WeightedMean: %v", err)
	}
	if len(agg) != 2 {
		t.Fatalf("aggregate dimension=%d, want 2", len(agg))
	}
	if agg[0] > 20 {
		t.Errorf("unweighted quarantine leak: aggregate[0]=%v", agg[0])
	}
}
