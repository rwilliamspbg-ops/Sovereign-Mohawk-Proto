package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

type repDecision struct {
	Node       string  `json:"node"`
	Action     string  `json:"action"`
	Weight     float64 `json:"weight"`
	Reason     string  `json:"reason,omitempty"`
	HistoryLen int     `json:"history_len"`
}

type repResult struct {
	Decisions      []repDecision `json:"decisions"`
	Quarantined    []string      `json:"quarantined"`
	Accepted       []string      `json:"accepted"`
	Downweighted   []string      `json:"downweighted"`
	ReferenceMode  string        `json:"reference_mode"`
	ReferenceRound int           `json:"reference_round"`
}

type repLog struct {
	Type              string     `json:"type"`
	Batch             int        `json:"batch"`
	Round             int        `json:"round"`
	NUsed             int        `json:"n_used"`
	SelectedNodes     []string   `json:"selected_nodes"`
	KrumFilteredNodes []string   `json:"krum_filtered_nodes"`
	Reputation        *repResult `json:"reputation"`
	KrumAggregate     []float64  `json:"krum_aggregate"`
	Aggregate         []float64  `json:"aggregate"`
	Result            string     `json:"result"`
}

type krumEntry struct {
	Node   string    `json:"node"`
	Round  int       `json:"round"`
	Vector []float64 `json:"vector"`
}

type krumLog struct {
	Type          string      `json:"type"`
	Batch         int         `json:"batch"`
	Round         int         `json:"round"`
	SelectedNodes []string    `json:"selected_nodes"`
	FilteredNodes []string    `json:"filtered_nodes"`
	Entries       []krumEntry `json:"entries"`
	Aggregate     []float64   `json:"aggregate"`
	KrumAggregate []float64   `json:"krum_aggregate"`
	Result        string      `json:"result"`
}

type roundStats struct {
	Round             int      `json:"round"`
	Batch             int      `json:"batch"`
	ByzSelected       bool     `json:"byz_selected"`
	ByzKrumFiltered   bool     `json:"byz_krum_filtered"`
	ByzAction         string   `json:"byz_action"`
	ByzWeight         float64  `json:"byz_weight"`
	Quarantined       []string `json:"quarantined"`
	HonestQuarantined int      `json:"honest_quarantined"`
	Downweighted      []string `json:"downweighted"`
	AggregateError    float64  `json:"aggregate_weighted_mean_error"`
	Final             bool     `json:"final"`
}

type summary struct {
	Name                   string       `json:"name"`
	ByzantineIndex         int          `json:"byzantine_index"`
	ByzantineNode          string       `json:"byzantine_node"`
	Rounds                 int          `json:"rounds"`
	ByzSelectedInFirst     bool         `json:"byz_selected_in_first"`
	ByzQuarantinedBy       int          `json:"byz_quarantined_by_round"`
	FirstQuarantineRound   int          `json:"first_quarantine_round"`
	FinalByzAction         string       `json:"final_byz_action"`
	FinalHonestQuarantined int          `json:"final_honest_quarantined"`
	MaxAggregateError      float64      `json:"max_aggregate_weighted_mean_error"`
	Pass                   bool         `json:"pass"`
	FailReasons            []string     `json:"fail_reasons"`
	RoundsStats            []roundStats `json:"round_stats"`
}

func parseLog(path string) ([]repLog, []krumLog, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var reps []repLog
	var krums []krumLog
	for _, line := range strings.Split(string(data), "\n") {
		if i := strings.Index(line, "reputation_decision "); i >= 0 {
			raw := strings.TrimSpace(line[i+len("reputation_decision "):])
			var r repLog
			if err := json.Unmarshal([]byte(raw), &r); err == nil {
				reps = append(reps, r)
			}
		}
		if i := strings.Index(line, "multikrum_decision_json "); i >= 0 {
			raw := strings.TrimSpace(line[i+len("multikrum_decision_json "):])
			var k krumLog
			if err := json.Unmarshal([]byte(raw), &k); err == nil {
				if k.Round == 0 && len(k.Entries) > 0 {
					k.Round = k.Entries[0].Round
				}
				krums = append(krums, k)
			}
		}
	}
	return reps, krums, nil
}

func weightedMean(entries []krumEntry, weights map[string]float64) ([]float64, bool) {
	if len(entries) == 0 {
		return nil, false
	}
	dim := len(entries[0].Vector)
	sum := make([]float64, dim)
	wsum := 0.0
	for _, e := range entries {
		w, ok := weights[e.Node]
		if !ok {
			w = 0
		}
		if w <= 0 {
			continue
		}
		wsum += w
		for j := 0; j < dim && j < len(e.Vector); j++ {
			sum[j] += w * e.Vector[j]
		}
	}
	if wsum <= 0 {
		return nil, false
	}
	out := make([]float64, dim)
	for j := range out {
		out[j] = sum[j] / wsum
	}
	return out, true
}

func maxErr(a, b []float64) float64 {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	e := 0.0
	for j := 0; j < n; j++ {
		d := a[j] - b[j]
		if d < 0 {
			d = -d
		}
		if d > e {
			e = d
		}
	}
	return e
}

func analyze(name string, byz int, rounds int, reps []repLog, krums []krumLog, wantQuarantine bool, requireByRound int) summary {
	s := summary{Name: name, ByzantineIndex: byz, ByzantineNode: fmt.Sprintf("node-agent-%d", byz), Rounds: rounds}
	byzNode := s.ByzantineNode
	repByRound := map[int]repLog{}
	for _, r := range reps {
		repByRound[r.Round] = r
	}
	krumByRound := map[int]krumLog{}
	for _, k := range krums {
		krumByRound[k.Round] = k
	}
	roundNums := make([]int, 0, len(repByRound))
	for rd := range repByRound {
		roundNums = append(roundNums, rd)
	}
	sort.Ints(roundNums)
	if len(roundNums) == 0 {
		s.FailReasons = append(s.FailReasons, "no reputation decisions found")
		return s
	}
	first := roundNums[0]
	lastRound := roundNums[len(roundNums)-1]
	s.ByzSelectedInFirst = contains(krumByRound[first].SelectedNodes, byzNode)
	for _, rd := range roundNums {
		r, ok := repByRound[rd]
		if !ok {
			s.FailReasons = append(s.FailReasons, fmt.Sprintf("round %d: missing reputation decision", rd))
			continue
		}
		k, ok := krumByRound[rd]
		if !ok {
			s.FailReasons = append(s.FailReasons, fmt.Sprintf("round %d: missing multikrum decision", rd))
			continue
		}
		weights := map[string]float64{}
		for _, d := range r.Reputation.Decisions {
			weights[d.Node] = d.Weight
		}
		want, ok := weightedMean(k.Entries, weights)
		if !ok {
			s.FailReasons = append(s.FailReasons, fmt.Sprintf("round %d: no positive weights", rd))
			continue
		}
		st := roundStats{
			Round:             r.Round,
			Batch:             r.Batch,
			ByzSelected:       contains(k.SelectedNodes, byzNode),
			ByzKrumFiltered:   contains(k.FilteredNodes, byzNode),
			Quarantined:       append([]string(nil), r.Reputation.Quarantined...),
			HonestQuarantined: 0,
			Downweighted:      append([]string(nil), r.Reputation.Downweighted...),
			Final:             rd == lastRound,
		}
		for _, d := range r.Reputation.Decisions {
			if d.Node == byzNode {
				st.ByzAction = d.Action
				st.ByzWeight = d.Weight
			}
			if d.Node != byzNode && d.Action == "quarantine" {
				st.HonestQuarantined++
			}
		}
		st.AggregateError = maxErr(r.Aggregate, want)
		if st.AggregateError > 1e-9 {
			s.FailReasons = append(s.FailReasons, fmt.Sprintf("round %d: aggregate != weighted Krum mean (err %g)", r.Round, st.AggregateError))
		}
		if st.ByzKrumFiltered {
			// Krum removed the Byzantine before reputation; the layer cannot be
			// credited for that round, but it is not an aggregate failure.
		}
		s.RoundsStats = append(s.RoundsStats, st)
		if st.ByzAction == "quarantine" && s.FirstQuarantineRound == 0 {
			s.FirstQuarantineRound = r.Round
			s.ByzQuarantinedBy = r.Round
		}
		if st.Final {
			s.FinalByzAction = st.ByzAction
			s.FinalHonestQuarantined = st.HonestQuarantined
			s.MaxAggregateError = st.AggregateError
		}
	}
	if wantQuarantine {
		if s.FirstQuarantineRound == 0 {
			s.FailReasons = append(s.FailReasons, "Byzantine was never quarantined")
		} else if requireByRound > 0 && s.FirstQuarantineRound > requireByRound {
			s.FailReasons = append(s.FailReasons, fmt.Sprintf("Byzantine first quarantined round %d > required %d", s.FirstQuarantineRound, requireByRound))
		}
		if s.FinalByzAction != "quarantine" {
			s.FailReasons = append(s.FailReasons, fmt.Sprintf("final Byzantine action=%s, want quarantine", s.FinalByzAction))
		}
		if !s.ByzSelectedInFirst {
			s.FailReasons = append(s.FailReasons, "Byzantine was Krum-filtered before the reputation layer could act")
		}
	} else if s.FirstQuarantineRound != 0 {
		s.FailReasons = append(s.FailReasons, fmt.Sprintf("unexpected Byzantine quarantine in round %d (clean control)", s.FirstQuarantineRound))
	}
	if s.FinalHonestQuarantined != 0 {
		s.FailReasons = append(s.FailReasons, fmt.Sprintf("%d honest node(s) quarantined in the final round", s.FinalHonestQuarantined))
	}
	if s.MaxAggregateError > 1e-9 {
		s.FailReasons = append(s.FailReasons, fmt.Sprintf("final aggregate != weighted Krum mean (err %g)", s.MaxAggregateError))
	}
	s.Pass = len(s.FailReasons) == 0
	return s
}

func contains(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}

func main() {
	if len(os.Args) < 5 {
		fmt.Fprintf(os.Stderr, "usage: %s <log> <byz-index> <rounds> <out.json> [name] [want-quarantine 0|1] [require-by-round]\n", os.Args[0])
		os.Exit(2)
	}
	logPath := os.Args[1]
	byz, err := parseInt(os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	rounds, err := parseInt(os.Args[3])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	outPath := os.Args[4]
	name := "live"
	if len(os.Args) > 5 {
		name = os.Args[5]
	}
	wantQuarantine := false
	requireByRound := 0
	if len(os.Args) > 6 {
		v, err := strconv.Atoi(os.Args[6])
		if err != nil || (v != 0 && v != 1) {
			fmt.Fprintln(os.Stderr, "want-quarantine must be 0 or 1")
			os.Exit(2)
		}
		wantQuarantine = v == 1
	}
	if len(os.Args) > 7 {
		v, err := parseInt(os.Args[7])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		requireByRound = v
	}
	reps, krums, err := parseLog(logPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	s := analyze(name, byz, rounds, reps, krums, wantQuarantine, requireByRound)
	if err := writeJSON(outPath, s); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("live=%s byz=%s rounds=%d byz_selected_first=%v first_quarantine_round=%d final_byz=%s final_honest_quarantined=%d max_aggregate_err=%g pass=%v\n",
		s.Name, s.ByzantineNode, s.Rounds, s.ByzSelectedInFirst, s.FirstQuarantineRound, s.FinalByzAction, s.FinalHonestQuarantined, s.MaxAggregateError, s.Pass)
	for _, r := range failReasons(s) {
		fmt.Printf("FAIL: %s\n", r)
	}
	if !s.Pass {
		os.Exit(1)
	}
}

func failReasons(s summary) []string {
	return s.FailReasons
}

func parseInt(s string) (int, error) {
	var n int
	_, err := fmt.Sscanf(s, "%d", &n)
	return n, err
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}
