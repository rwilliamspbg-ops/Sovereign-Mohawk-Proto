package internal

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

type vectorExpect struct {
	Kind               string `json:"kind"`
	Gradient           int    `json:"gradient"`
	Component          int    `json:"component"`
	PairA              int    `json:"pair_a"`
	PairB              int    `json:"pair_b"`
	Candidate          int    `json:"candidate"`
	Selected           []int  `json:"selected"`
	InfScore           int    `json:"inf_score"`
	OutlierNotSelected int    `json:"outlier_not_selected"`
}

type vectorCase struct {
	Name    string       `json:"name"`
	Updates [][]string   `json:"updates"`
	F       int          `json:"f"`
	M       int          `json:"m"`
	Expect  vectorExpect `json:"expect"`
}

type vectorCorpus struct {
	Description string       `json:"description"`
	Cases       []vectorCase `json:"cases"`
}

func loadMultikrumVectors(t *testing.T) vectorCorpus {
	t.Helper()
	path := filepath.Join("..", "test", "testdata", "multikrum_nonfinite_vectors.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read shared Multi-Krum vector corpus %s: %v", path, err)
	}
	var corpus vectorCorpus
	if err := json.Unmarshal(raw, &corpus); err != nil {
		t.Fatalf("parse shared Multi-Krum vector corpus %s: %v", path, err)
	}
	if len(corpus.Cases) == 0 {
		t.Fatalf("shared Multi-Krum vector corpus %s has no cases", path)
	}
	return corpus
}

func parseVectorUpdates(updates [][]string) ([][]float64, error) {
	parsed := make([][]float64, len(updates))
	for i, row := range updates {
		parsed[i] = make([]float64, len(row))
		for j, text := range row {
			v, err := strconv.ParseFloat(text, 64)
			if err != nil {
				return nil, err
			}
			parsed[i][j] = v
		}
	}
	return parsed, nil
}

func runMultikrumVectorExpect(t *testing.T, updates [][]float64, f, m int, want vectorExpect) {
	t.Helper()
	switch want.Kind {
	case "reject_non_finite":
		selected, scores, err := MultiKrumSelect(updates, f, m)
		if err == nil {
			t.Fatalf("MultiKrumSelect accepted a non-finite batch (selected %v, scores %v); want errNonFiniteGradient", selected, scores)
		}
		if !errors.Is(err, errNonFiniteGradient) {
			t.Fatalf("error = %v, want errors.Is(err, errNonFiniteGradient)", err)
		}
		if selected != nil || scores != nil {
			t.Fatalf("rejection returned partial results: selected=%v scores=%v, want nil/nil", selected, scores)
		}
		if want.Gradient >= 0 {
			got := "gradient " + strconv.Itoa(want.Gradient) + " component " + strconv.Itoa(want.Component)
			if !strings.Contains(err.Error(), got) {
				t.Errorf("error %q does not identify %q", err.Error(), got)
			}
		}
	case "reject_distance_overflow":
		selected, scores, err := MultiKrumSelect(updates, f, m)
		if err == nil {
			t.Fatalf("MultiKrumSelect accepted a pairwise-distance overflow batch (selected %v, scores %v); want errDistanceOverflow", selected, scores)
		}
		if !errors.Is(err, errDistanceOverflow) {
			t.Fatalf("error = %v, want errors.Is(err, errDistanceOverflow)", err)
		}
		if selected != nil || scores != nil {
			t.Fatalf("rejection returned partial results: selected=%v scores=%v, want nil/nil", selected, scores)
		}
		if want.PairA >= 0 {
			got := "between gradients " + strconv.Itoa(want.PairA) + " and " + strconv.Itoa(want.PairB)
			if !strings.Contains(err.Error(), got) {
				t.Errorf("error %q does not identify the overflowing pair %q", err.Error(), got)
			}
		}
	case "reject_score_overflow":
		selected, scores, err := MultiKrumSelect(updates, f, m)
		if err == nil {
			t.Fatalf("MultiKrumSelect accepted an ambiguous score-overflow batch (selected %v, scores %v); want errScoreOverflow", selected, scores)
		}
		if !errors.Is(err, errScoreOverflow) {
			t.Fatalf("error = %v, want errors.Is(err, errScoreOverflow)", err)
		}
		if selected != nil || scores != nil {
			t.Fatalf("rejection returned partial results: selected=%v scores=%v, want nil/nil", selected, scores)
		}
		if want.Candidate >= 0 {
			got := "candidate " + strconv.Itoa(want.Candidate)
			if !strings.Contains(err.Error(), got) {
				t.Errorf("error %q does not name the overflowing candidate %q", err.Error(), got)
			}
		}
	case "select":
		selected, scores, err := MultiKrumSelect(updates, f, m)
		if err != nil {
			t.Fatalf("MultiKrumSelect rejected a finite batch: %v", err)
		}
		if len(selected) != m {
			t.Fatalf("len(selected) = %d, want %d", len(selected), m)
		}
		if want.Selected != nil && !reflect.DeepEqual(selected, want.Selected) {
			t.Fatalf("selected = %v, want %v", selected, want.Selected)
		}
		if want.InfScore >= 0 {
			if !math.IsInf(scores[want.InfScore], 1) {
				t.Errorf("scores[%d] = %v, want +Inf", want.InfScore, scores[want.InfScore])
			}
			for i, s := range scores {
				if i == want.InfScore {
					continue
				}
				if math.IsInf(s, 0) || math.IsNaN(s) {
					t.Errorf("scores[%d] = %v, want finite (only the intended candidate overflows)", i, s)
				}
			}
		}
	case "aggregate":
		mean, selected, _, err := MultiKrumAggregate(updates, f, m)
		if err != nil {
			t.Fatalf("MultiKrumAggregate rejected a finite batch: %v", err)
		}
		if len(selected) != m {
			t.Fatalf("len(selected) = %d, want %d", len(selected), m)
		}
		if want.OutlierNotSelected >= 0 {
			for _, idx := range selected {
				if idx == want.OutlierNotSelected {
					t.Fatalf("outlier %d selected; Multi-Krum must filter it", idx)
				}
			}
		}
		// The aggregate must equal the elementwise mean of the selected updates.
		// Compare with a straightforward summation and a relative tolerance; the
		// production accumulator is unrolled/scaled, so exact last-bit equality is
		// not the contract.
		dim := len(updates[0])
		if len(mean) != dim {
			t.Fatalf("len(mean) = %d, want %d", len(mean), dim)
		}
		for j := 0; j < dim; j++ {
			sum := 0.0
			for _, idx := range selected {
				sum += updates[idx][j]
			}
			wantMean := sum / float64(len(selected))
			if math.Abs(mean[j]-wantMean) > 1e-12*max(1.0, math.Abs(wantMean)) {
				t.Errorf("mean[%d] = %v, want %v (mean of selected %v)", j, mean[j], wantMean, selected)
			}
		}
	default:
		t.Fatalf("unknown vector expectation kind %q", want.Kind)
	}
}

// TestMultiKrumNonFiniteVectors runs the shared corpus. The finite cases are
// the differential surface shared with the Lean boundary vectors; the
// non-finite/rejection cases are Go-only domain exclusions because the Lean
// spec has no fail-closed guards and is scoped to finite inputs.
func TestMultiKrumNonFiniteVectors(t *testing.T) {
	corpus := loadMultikrumVectors(t)
	for _, tc := range corpus.Cases {
		tc := tc
		t.Run(tc.Name, func(t *testing.T) {
			updates, err := parseVectorUpdates(tc.Updates)
			if err != nil {
				t.Fatalf("parse updates: %v", err)
			}
			runMultikrumVectorExpect(t, updates, tc.F, tc.M, tc.Expect)
		})
	}
}

// TestMultiKrumNonFiniteVectors_Coverage guards the corpus itself: every
// rejection/selection category must be represented so a future edit cannot
// quietly drop the ambiguous score-overflow or aggregate cases.
func TestMultiKrumNonFiniteVectors_Coverage(t *testing.T) {
	corpus := loadMultikrumVectors(t)
	kinds := map[string]int{}
	for _, tc := range corpus.Cases {
		kinds[tc.Expect.Kind]++
	}
	for _, want := range []string{
		"reject_non_finite",
		"reject_distance_overflow",
		"reject_score_overflow",
		"select",
		"aggregate",
	} {
		if kinds[want] == 0 {
			t.Errorf("corpus has no %q case; the non-finite/overflow/rejection contract would be under-covered", want)
		}
	}
	if kinds["reject_score_overflow"] == 0 || kinds["select"] == 0 {
		t.Errorf("corpus must cover both ambiguous score-overflow rejection and the >=m finite selection path")
	}
}
