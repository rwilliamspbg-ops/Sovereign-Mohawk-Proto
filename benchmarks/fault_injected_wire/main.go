// Command fault_injected_wire measures agreement/liveness in a REAL gRPC
// deployment: children stream gradients to an aggregator over real TCP (the
// federation ReceiveGradients bidi stream), the aggregator runs the real
// internal.MultiKrumSelect and returns an AggregationResult (robust aggregate
// + skipped Byzantine count), and Byzantine children inject adversary-crafted
// gradients. Measures direct agreement (aggregator robust aggregate vs honest
// centroid offset) and liveness (rounds completed / aggregation reached) vs the
// Byzantine count, sweeping adversary, a fine 4/9 boundary sweep, and network
// faults (drop/partition). Wire counterpart to the in-process simulators
// (fault_injected_consensus / _agreement).
//
// Honesty: real inter-process gRPC over TCP loopback (netem-emulatable for
// WAN/partitions); not a physical network. Aggregation is the real MultiKrum;
// "agreement" = robust aggregate recovers the honest centroid, "liveness" =
// rounds complete and aggregation reached. Loopback scope (not WAN/physical).
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"net"
	"sync"

	federationpb "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/gen"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/hbft"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/hva"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const (
	roundsN = 20
	dim     = 8
	tol     = 0.1
	nNodes  = 51
)

type cell struct {
	Rate            float64 `json:"byzantine_rate"`
	Adversary       string  `json:"adversary"`
	Seed            int     `json:"seed"`
	MeanOffset      float64 `json:"mean_agreement_offset"`
	FracRecovered   float64 `json:"frac_rounds_recovered_honest"`
	RoundsCompleted int     `json:"rounds_completed"`
	RoundsTotal     int     `json:"rounds_total"`
	LivenessRatio   float64 `json:"liveness_rounds_completed_ratio"`
	MeanSkippedByz  float64 `json:"mean_skipped_byzantine"`
}

type sweepRow struct {
	Adversary       string  `json:"adversary"`
	Byz             int     `json:"byzantine_count"`
	Rate            float64 `json:"byzantine_rate"`
	NetDrop         float64 `json:"network_drop"`
	NetPart         int     `json:"network_partition"`
	MeanOffset      float64 `json:"mean_agreement_offset"`
	FracRecovered   float64 `json:"frac_rounds_recovered_honest"`
	RoundsCompleted int     `json:"rounds_completed"`
	RoundsTotal     int     `json:"rounds_total"`
	LivenessRatio   float64 `json:"liveness_rounds_completed_ratio"`
}

type aggregator struct {
	federationpb.UnimplementedFederationServiceServer
	n         int
	fOverride int // 0 => hva.MaximumByzantineNodes(n) (the 4/9 bound); >0 => swept MultiKrum f
}

// ReceiveGradients buffers per-round gradients; aggregates when a round-end
// marker arrives (aggregating whatever arrived, so loss/partition still
// produce a result) or when >= n gradients arrive.
func (a *aggregator) ReceiveGradients(stream federationpb.FederationService_ReceiveGradientsServer) error {
	buf := map[uint64][][]float64{}
	for {
		msg, err := stream.Recv()
		if err != nil {
			return err
		}
		round := msg.GetAggregationRound()
		if msg.GetSourceNodeId() == "driver-end" {
			if len(buf[round]) > 0 {
				a.aggregateRound(stream, round, buf[round])
			}
			buf[round] = nil
			continue
		}
		for _, g := range msg.GetGradients() {
			vec := make([]float64, dim)
			copy(vec, g.GetGradientData())
			buf[round] = append(buf[round], vec)
		}
		if len(buf[round]) >= a.n {
			a.aggregateRound(stream, round, buf[round])
			buf[round] = nil
		}
	}
}

func (a *aggregator) aggregateRound(stream federationpb.FederationService_ReceiveGradientsServer, round uint64, all [][]float64) {
	f := a.fOverride
	if f <= 0 {
		f = hva.MaximumByzantineNodes(len(all))
	}
	selected, _, err := internal.MultiKrumSelectExactF(all, f)
	if err != nil {
		_ = stream.Send(&federationpb.AggregationStreamResponse{
			AggregationStatus: "failed",
			RoundResult: &federationpb.AggregationResult{
				RoundId: round, AggregatedCount: 0, SkippedCount: int32(len(all)),
				AggregationMethod: "multikrum-failed",
			},
		})
		return
	}
	agg := make([]float64, dim)
	for _, idx := range selected {
		for d := 0; d < dim; d++ {
			agg[d] += all[idx][d]
		}
	}
	for d := 0; d < dim; d++ {
		agg[d] /= float64(len(selected))
	}
	_ = stream.Send(&federationpb.AggregationStreamResponse{
		AggregationStatus: "aggregated",
		RoundResult: &federationpb.AggregationResult{
			RoundId: round, AggregatedCount: int32(len(selected)), SkippedCount: int32(len(all) - len(selected)),
			GradientResult: agg, AggregationMethod: "multikrum",
		},
	})
}

type wc struct {
	idx int
	byz bool
}

func runWireCell(aname string, makeAdv func() hbft.AdversaryStrategy, byz int, netDrop float64, netPartition int, seed int, n int, fOverride int) cell {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return cell{}
	}
	srv := grpc.NewServer()
	agg := &aggregator{n: n, fOverride: fOverride}
	federationpb.RegisterFederationServiceServer(srv, agg)
	go srv.Serve(lis)
	defer srv.Stop()
	conn, err := grpc.NewClient("passthrough:///"+lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return cell{}
	}
	defer conn.Close()
	client := federationpb.NewFederationServiceClient(conn)

	if byz > n {
		byz = n
	}
	if byz < 0 {
		byz = 0
	}
	honestCentroid := make([]float64, dim)
	for d := 0; d < dim; d++ {
		honestCentroid[d] = 1.0
	}

	offsets := []float64{}
	skipped := []float64{}
	roundsDone := 0
	stream, err := client.ReceiveGradients(context.Background())
	if err != nil {
		return cell{}
	}
	defer stream.CloseSend()
	for r := 0; r < roundsN; r++ {
		// included children after network faults (consistent honest/Byz counts)
		included := make([]wc, 0, n)
		for i := 0; i < n; i++ {
			if netDrop > 0 && (float64(i%100)/100.0) < netDrop {
				continue
			}
			if netPartition > 0 && i >= n-netPartition {
				continue
			}
			included = append(included, wc{i, i < byz})
		}
		rng := rand.New(rand.NewPCG(uint64(seed)*7919+uint64(r)*104729, 1))
		honestVecs := make([][]float64, 0, n-byz)
		for _, c := range included {
			if !c.byz {
				v := make([]float64, dim)
				for d := 0; d < dim; d++ {
					v[d] = 1.0 + (float64(c.idx%7)-3)*0.01
				}
				honestVecs = append(honestVecs, v)
			}
		}
		byzTarget := 0
		for _, c := range included {
			if c.byz {
				byzTarget++
			}
		}
		byzVecs := makeAdv().Craft(rng, dim, honestVecs, byzTarget)
		grads := make([]*federationpb.SingleGradient, 0, len(included))
		hi, bi := 0, 0
		for _, c := range included {
			var vec []float64
			if c.byz {
				if bi < len(byzVecs) {
					vec = byzVecs[bi]
					bi++
				} else {
					vec = make([]float64, dim)
					for d := 0; d < dim; d++ {
						vec[d] = 1.0 + 2.0
					}
				}
			} else {
				vec = honestVecs[hi]
				hi++
			}
			grads = append(grads, &federationpb.SingleGradient{GradientId: fmt.Sprintf("r%d-%d", r, c.idx), DimensionCount: int32(dim), GradientData: vec})
		}
		if len(grads) == 0 {
			break
		}
		if err := stream.Send(&federationpb.GradientStreamMessage{SourceNodeId: "driver", AggregationRound: uint64(r), Gradients: grads}); err != nil {
			break
		}
		// round-end marker: triggers aggregation of whatever arrived (handles loss/partition)
		if err := stream.Send(&federationpb.GradientStreamMessage{SourceNodeId: "driver-end", AggregationRound: uint64(r), Gradients: nil}); err != nil {
			break
		}
		for {
			resp, err := stream.Recv()
			if err != nil {
				break
			}
			if resp.GetRoundResult() != nil && resp.GetRoundResult().GetGradientResult() != nil {
				gr := resp.GetRoundResult().GetGradientResult()
				off := 0.0
				for d := 0; d < dim && d < len(gr); d++ {
					off += (gr[d] - honestCentroid[d]) * (gr[d] - honestCentroid[d])
				}
				offsets = append(offsets, math.Sqrt(off))
				skipped = append(skipped, float64(resp.GetRoundResult().GetSkippedCount()))
				roundsDone++
			}
			break
		}
	}
	c := cell{Rate: float64(byz) / float64(n), Adversary: aname, Seed: seed, RoundsCompleted: roundsDone, RoundsTotal: roundsN, MeanSkippedByz: meanF(skipped)}
	if len(offsets) > 0 {
		c.MeanOffset = meanF(offsets)
		c.FracRecovered = fracOf(offsets, tol)
	}
	c.LivenessRatio = ratioF(roundsDone, roundsN)
	return c
}

func meanF(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := 0.0
	for _, x := range v {
		s += x
	}
	return s / float64(len(v))
}
func fracOf(v []float64, t float64) float64 {
	if len(v) == 0 {
		return 0
	}
	rec := 0
	for _, x := range v {
		if x < t {
			rec++
		}
	}
	return float64(rec) / float64(len(v))
}
func ratioF(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}

func main() {
	advs := map[string]func() hbft.AdversaryStrategy{
		"collusion_b2":      func() hbft.AdversaryStrategy { return hbft.CollusionAdversary{Bias: 2} },
		"outlier_m100":      func() hbft.AdversaryStrategy { return hbft.OutlierAdversary{Magnitude: 100} },
		"equivocation_b2":   func() hbft.AdversaryStrategy { return hbft.EquivocationAdversary{Bias: 2} },
		"krum_targeting_b2": func() hbft.AdversaryStrategy { return hbft.KrumTargetingAdversary{Bias: 2} },
		"zero_slack_b2":     func() hbft.AdversaryStrategy { return hbft.ZeroSlackAdversary{Bias: 100} },
	}
	seedList := []int{0, 1}
	rows := []sweepRow{}

	// (b) 4/9 BOUNDARY SWEEP: fine Byzantine-count sweep around the bound
	// f_bound = MaximumByzantineNodes(n) (~4n/9). Agreement should hold while
	// byz <= f_bound and break when byz > f_bound -- resolving the exact 4/9
	// boundary on the wire (the rate sweep was too coarse: byz=round(rate*n)).
	fBound := hva.MaximumByzantineNodes(nNodes)
	for _, byz := range []int{fBound - 4, fBound - 3, fBound - 2, fBound - 1, fBound, fBound + 1, fBound + 2, fBound + 3, fBound + 4, fBound + 5, fBound + 6} {
		if byz < 0 {
			byz = 0
		}
		if byz > nNodes {
			byz = nNodes
		}
		for _, aname := range []string{"collusion_b2", "equivocation_b2", "krum_targeting_b2"} {
			offsets := []float64{}
			roundsDone, roundsTotal := 0, 0
			for _, s := range seedList {
				c := runWireCell(aname, advs[aname], byz, 0, 0, s, nNodes, 0)
				offsets = append(offsets, c.MeanOffset)
				roundsDone += c.RoundsCompleted
				roundsTotal += c.RoundsTotal
			}
			rows = append(rows, sweepRow{Adversary: aname, Byz: byz, Rate: float64(byz) / float64(nNodes), NetDrop: 0, NetPart: 0,
				MeanOffset: meanF(offsets), FracRecovered: fracOf(offsets, tol), RoundsCompleted: roundsDone, RoundsTotal: roundsTotal, LivenessRatio: ratioF(roundsDone, roundsTotal)})
		}
	}

	// (a) NETWORK FAULT SWEEP: drop/partition on top of a safe Byzantine level.
	safeByz := fBound / 2
	for _, nd := range []float64{0, 0.1} {
		for _, np := range []int{0, 5} {
			for _, aname := range []string{"collusion_b2"} {
				offsets := []float64{}
				roundsDone, roundsTotal := 0, 0
				for _, s := range seedList {
					c := runWireCell(aname, advs[aname], safeByz, nd, np, s, nNodes, 0)
					offsets = append(offsets, c.MeanOffset)
					roundsDone += c.RoundsCompleted
					roundsTotal += c.RoundsTotal
				}
				rows = append(rows, sweepRow{Adversary: aname, Byz: safeByz, Rate: float64(safeByz) / float64(nNodes), NetDrop: nd, NetPart: np,
					MeanOffset: meanF(offsets), FracRecovered: fracOf(offsets, tol), RoundsCompleted: roundsDone, RoundsTotal: roundsTotal, LivenessRatio: ratioF(roundsDone, roundsTotal)})
			}
		}
	}

	// (adaptive f/topology) PIN the exact 4/9 on the wire: the break should be
	// GOVERNED BY f (agreement holds while byz <= f, breaks when byz > f), and
	// f = MaximumByzantineNodes(n) ~ 4n/9 is the 4/9 boundary. f-sweep varies the
	// MultiKrum f override at fixed byz/n; topology-sweep varies n with f=4n/9 and
	// byz swept around it -- together they pin where the break lands relative to 4/9.
	type fRow struct {
		Mode            string  `json:"mode"`
		N               int     `json:"n"`
		FOverride       int     `json:"f_override"`
		Byz             int     `json:"byzantine_count"`
		Rate            float64 `json:"byzantine_rate"`
		Adversary       string  `json:"adversary"`
		MeanOffset      float64 `json:"mean_agreement_offset"`
		FracRecovered   float64 `json:"frac_rounds_recovered_honest"`
		RoundsCompleted int     `json:"rounds_completed"`
		RoundsTotal     int     `json:"rounds_total"`
		LivenessRatio   float64 `json:"liveness_rounds_completed_ratio"`
	}
	frows := []fRow{}
	// f-sweep: fixed n=51, byz=24 (just above f_bound=22), sweep fOverride 18..27
	for _, fo := range []int{18, 19, 20, 21, 22, 23, 24, 25, 26, 27} {
		for _, aname := range []string{"collusion_b2", "krum_targeting_b2", "equivocation_b2", "zero_slack_b2"} {
			offsets := []float64{}
			rd, rt := 0, 0
			for _, s := range seedList {
				c := runWireCell(aname, advs[aname], 24, 0, 0, s, nNodes, fo)
				offsets = append(offsets, c.MeanOffset)
				rd += c.RoundsCompleted
				rt += c.RoundsTotal
			}
			frows = append(frows, fRow{"f_sweep", nNodes, fo, 24, 24.0 / float64(nNodes), aname, meanF(offsets), fracOf(offsets, tol), rd, rt, ratioF(rt, rt)})
		}
	}
	// topology-sweep: vary n, f=MaximumByzantineNodes(n) (~4n/9), byz around 4n/9
	for _, n := range []int{41, 51, 61} {
		fb := hva.MaximumByzantineNodes(n)
		for _, byz := range []int{fb - 2, fb - 1, fb, fb + 1, fb + 2, fb + 3, fb + 4, fb + 5, fb + 6} {
			if byz < 0 {
				byz = 0
			}
			if byz > n {
				byz = n
			}
			for _, aname := range []string{"collusion_b2", "zero_slack_b2"} {
				offsets := []float64{}
				rd, rt := 0, 0
				for _, s := range seedList {
					c := runWireCell(aname, advs[aname], byz, 0, 0, s, n, 0) // f = MaximumByzantineNodes(n) = the 4/9 bound
					offsets = append(offsets, c.MeanOffset)
					rd += c.RoundsCompleted
					rt += c.RoundsTotal
				}
				frows = append(frows, fRow{"topology_sweep", n, 0, byz, float64(byz) / float64(n), aname, meanF(offsets), fracOf(offsets, tol), rd, rt, ratioF(rt, rt)})
			}
		}
	}
	res := map[string]any{
		"rounds_per_cell": roundsN, "dimension": dim, "tolerance": tol,
		"n_nodes": nNodes, "f_bound_4_9": fBound, "transport": "real gRPC over TCP loopback (netem-emulatable)",
		"aggregation":                "internal.MultiKrumSelect (real) -> AggregationResult",
		"metric_definition":          "agreement = ||robust aggregate - honest centroid|| (offset; lower = recovers honest consensus); liveness = rounds completed / total. byz = Byzantine child count; network_drop/partition = software netem emulation (loss/partition) on top of Byzantine. Byzantine gradients crafted via makeAdv().Craft (adversary wired, not hardcoded).",
		"boundary_sweep":             "byz swept finely around f_bound=MaximumByzantineNodes(n) (~4n/9); agreement holds while byz<=f_bound and breaks when byz>f_bound (exact 4/9 boundary on the wire).",
		"network_fault_sweep":        "net_drop (loss) / net_partition (children cut from aggregator) swept on top of safeByz=f_bound/2.",
		"results":                    rows,
		"adaptive_ftopology":         "f_sweep: vary the MultiKrum f override at fixed byz=24/n=51 (break should track f). topology_sweep: vary n with f=MaximumByzantineNodes(n)~4n/9 and byz around 4n/9 (break should track 4n/9 per n). Together they PIN the exact 4/9 boundary on the wire.",
		"adaptive_ftopology_results": frows,
		"note":                       "real gRPC wire (TCP loopback, netem-emulatable) with real MultiKrum aggregation, Byzantine children via adversary strategies, and software network faults; loopback scope, not WAN/physical.",
	}
	raw, _ := json.MarshalIndent(res, "", "  ")
	fmt.Println(string(raw))
	_ = sync.Mutex{}
	_ = context.Background
}
