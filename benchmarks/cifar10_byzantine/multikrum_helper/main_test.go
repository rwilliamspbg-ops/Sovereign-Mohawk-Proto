package main

import (
	"math"
	"reflect"
	"testing"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

// TestAggregateDispatch checks the CLI mode -> internal mapping without going
// through the executable, so the protocol wiring is covered by `go test`.
func TestAggregateDispatch(t *testing.T) {
	trimmedInput := [][]float64{
		{1, 10},
		{2, 20},
		{3, 30},
		{100, 1000},
	}
	// Per coordinate the sorted values are [1,2,3,100] and [10,20,30,1000];
	// f=1 drops the lowest and highest, leaving [2,3] and [20,30].
	trimmedWant := []float64{2.5, 25}

	medianInput := append(trimmedInput, []float64{0, 0})
	// n=5: sorted columns [0,1,2,3,100] and [0,10,20,30,1000] -> medians 2, 20.
	medianWant := []float64{2, 20}

	meanInput := [][]float64{{1, 2}, {3, 4}}
	meanWant := []float64{2, 3}

	cases := []struct {
		name    string
		mode    string
		updates [][]float64
		f       int
		want    []float64
	}{
		{"mean explicit", "mean", meanInput, 0, meanWant},
		{"trimmed", "trimmed", trimmedInput, 1, trimmedWant},
		{"trimmed alias trim", "trim", trimmedInput, 1, trimmedWant},
		{"trimmed alias trimmed_mean", "trimmed_mean", trimmedInput, 1, trimmedWant},
		{"median", "median", medianInput, 0, medianWant},
		{"trimmed n<=2f falls back to mean", "trimmed", [][]float64{{1, 2}, {3, 4}, {5, 6}}, 2, []float64{3, 4}},
	}
	for _, tc := range cases {
		got, selected, scores, err := aggregate(request{Updates: tc.updates, F: tc.f, M: 1, Mode: tc.mode})
		if err != nil {
			t.Errorf("%s: unexpected error: %v", tc.name, err)
			continue
		}
		if selected != nil || scores != nil {
			t.Errorf("%s: non-krum mode returned selection/scores: %v %v", tc.name, selected, scores)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}

	// Empty mode is the default and must behave exactly like "krum".
	krumUpdates := [][]float64{{1, 0}, {0, 1}, {2, 2}, {3, 3}, {10, 10}, {-10, -10}}
	defaultGot, _, _, err := aggregate(request{Updates: krumUpdates, F: 1, M: 3})
	if err != nil {
		t.Fatalf("default mode: %v", err)
	}
	explicitGot, _, _, err := aggregate(request{Updates: krumUpdates, F: 1, M: 3, Mode: "krum"})
	if err != nil {
		t.Fatalf("explicit krum: %v", err)
	}
	if !reflect.DeepEqual(defaultGot, explicitGot) {
		t.Errorf("default mode differs from explicit krum: %v vs %v", defaultGot, explicitGot)
	}
	wantKrum, _, _, err := internal.MultiKrumAggregate(krumUpdates, 1, 3)
	if err != nil {
		t.Fatalf("internal.MultiKrumAggregate: %v", err)
	}
	if !reflect.DeepEqual(defaultGot, wantKrum) {
		t.Errorf("krum mode differs from internal.MultiKrumAggregate: %v vs %v", defaultGot, wantKrum)
	}

	// Unknown modes are rejected, not silently treated as krum.
	if _, _, _, err := aggregate(request{Updates: meanInput, F: 0, M: 1, Mode: "bogus"}); err == nil {
		t.Error("unknown mode: expected an error, got nil")
	}

	// Non-finite input is rejected, not aggregated.
	nanInput := [][]float64{{1, 2}, {3, math.NaN()}, {5, 6}}
	if _, _, _, err := aggregate(request{Updates: nanInput, F: 0, M: 1, Mode: "median"}); err == nil {
		t.Error("NaN input: expected an error, got nil")
	}
}
