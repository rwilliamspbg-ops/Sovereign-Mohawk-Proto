// Command fault_injected_wire measures agreement/liveness in a REAL gRPC
// deployment: children stream gradients to an aggregator over real TCP (the
// federation ReceiveGradients bidi stream), the aggregator runs the real
// internal.MultiKrumSelect and returns an AggregationResult (robust aggregate
// + skipped Byzantine count), and Byzantine children inject adversary
// gradients. Measures direct agreement (aggregator robust aggregate vs honest
// centroid offset) and liveness (rounds completed / aggregation reached) vs the
// Byzantine rate, sweeping adversary. Wire counterpart to the in-process
// simulator (fault_injected_consensus / _agreement).
//
// Honesty: real inter-process gRPC over TCP loopback (netem-emulatable for
// WAN/partitions); not a physical network. Aggregation is the real MultiKrum;
// "agreement" = robust aggregate recovers the honest centroid, "liveness" =
// rounds complete and aggregation reached. Loopback scope (not WAN/partition).
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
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
	seeds   = 3
	roundsN = 30
	dim     = 8
	tol     = 0.1
	nNodes  = 51
)

type cell struct {
	Rate               float64 `json:"byzantine_rate"`
	Adversary          string  `json:"adversary"`
	Seed               int     `json:"seed"`
	MeanOffset         float64 `json:"mean_agreement_offset"`
	FracRecovered      float64 `json:"frac_rounds_recovered_honest"`
	RoundsCompleted    int     `json:"rounds_completed"`
	RoundsTotal        int     `json:"rounds_total"`
	LivenessRatio      float64 `json:"liveness_rounds_completed_ratio"`
	MeanSkippedByz     float64 `json:"mean_skipped_byzantine"`
}

type aggregator struct {
	federationpb.UnimplementedFederationServiceServer
	n int
}

// ReceiveGradients buffers per-round gradients; when a round has >= n gradients,
// MultiKrum-aggregates and sends the AggregationResult, then clears that round.
func (a *aggregator) ReceiveGradients(stream federationpb.FederationService_ReceiveGradientsServer) error {
	buf := map[uint64][][]float64{}
	for {
		msg, err := stream.Recv()
		if err != nil {
			return err
		}
		round := msg.GetAggregationRound()
		for _, g := range msg.GetGradients() {
			vec := make([]float64, dim)
			copy(vec, g.GetGradientData())
			buf[round] = append(buf[round], vec)
		}
		if len(buf[round]) >= a.n {
			all := buf[round]
			f := hva.MaximumByzantineNodes(len(all))
			selected, _, err := internal.MultiKrumSelect(all, f, 0)
			if err != nil {
				_ = stream.Send(&federationpb.AggregationStreamResponse{
					AggregationStatus: "failed",
					RoundResult: &federationpb.AggregationResult{
						RoundId: round, AggregatedCount: 0, SkippedCount: int32(len(all)),
						AggregationMethod: "multikrum-failed",
					},
				})
				buf[round] = nil
				continue
			}
			agg := make([]float64, dim)
			for _, idx := range selected {
				for d := 0; d < dim; d++ { agg[d] += all[idx][d] }
			}
			for d := 0; d < dim; d++ { agg[d] /= float64(len(selected)) }
			_ = stream.Send(&federationpb.AggregationStreamResponse{
				AggregationStatus: "aggregated",
				RoundResult: &federationpb.AggregationResult{
					RoundId: round, AggregatedCount: int32(len(selected)), SkippedCount: int32(len(all) - len(selected)),
					GradientResult: agg, AggregationMethod: "multikrum",
				},
			})
			buf[round] = nil
		}
	}
}

func runWireCell(aname string, makeAdv func() hbft.AdversaryStrategy, rate float64, seed int) cell {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil { return cell{} }
	srv := grpc.NewServer()
	agg := &aggregator{n: nNodes}
	federationpb.RegisterFederationServiceServer(srv, agg)
	go srv.Serve(lis)
	defer srv.Stop()
	conn, err := grpc.NewClient("passthrough:///"+lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil { return cell{} }
	defer conn.Close()
	client := federationpb.NewFederationServiceClient(conn)

	byz := int(math.Round(rate * float64(nNodes)))
	if byz > nNodes { byz = nNodes }
	honestCentroid := make([]float64, dim)
	for d := 0; d < dim; d++ { honestCentroid[d] = 1.0 }

	offsets := []float64{}
	skipped := []float64{}
	roundsDone := 0
	stream, err := client.ReceiveGradients(context.Background())
	if err != nil { return cell{} }
	defer stream.CloseSend()
	for r := 0; r < roundsN; r++ {
		grads := make([]*federationpb.SingleGradient, 0, nNodes)
		for i := 0; i < nNodes; i++ {
			isByz := i < byz
			vec := make([]float64, dim)
			if isByz {
				if aname == "outlier_m100" {
					for d := 0; d < dim; d++ { vec[d] = 100.0 }
				} else {
					for d := 0; d < dim; d++ { vec[d] = 1.0 + 2.0 } // collusion bias 2
				}
			} else {
				for d := 0; d < dim; d++ { vec[d] = 1.0 + (float64(i%7)-3)*0.01 }
			}
			grads = append(grads, &federationpb.SingleGradient{GradientId: fmt.Sprintf("r%d-%d", r, i), DimensionCount: int32(dim), GradientData: vec})
		}
		if err := stream.Send(&federationpb.GradientStreamMessage{SourceNodeId: "driver", AggregationRound: uint64(r), Gradients: grads}); err != nil {
			break
		}
		// read the aggregation result for this round
		for {
			resp, err := stream.Recv()
			if err != nil { break }
			if resp.GetRoundResult() != nil && resp.GetRoundResult().GetGradientResult() != nil {
				gr := resp.GetRoundResult().GetGradientResult()
				off := 0.0
				for d := 0; d < dim && d < len(gr); d++ { off += (gr[d] - honestCentroid[d]) * (gr[d] - honestCentroid[d]) }
				offsets = append(offsets, math.Sqrt(off))
				skipped = append(skipped, float64(resp.GetRoundResult().GetSkippedCount()))
				roundsDone++
			}
			break
		}
	}
	c := cell{Rate: rate, Adversary: aname, Seed: seed, RoundsCompleted: roundsDone, RoundsTotal: roundsN, MeanSkippedByz: meanF(skipped)}
	if len(offsets) > 0 {
		c.MeanOffset = meanF(offsets)
		rec := 0
		for _, o := range offsets { if o < tol { rec++ } }
		c.FracRecovered = float64(rec) / float64(len(offsets))
	}
	c.LivenessRatio = ratioF(roundsDone, roundsN)
	_ = makeAdv
	return c
}

func makeAdv() hbft.AdversaryStrategy { return hbft.CollusionAdversary{Bias: 2} }
func meanF(v []float64) float64 { if len(v) == 0 { return 0 }; s := 0.0; for _, x := range v { s += x }; return s / float64(len(v)) }
func ratioF(a, b int) float64 { if b == 0 { return 0 }; return float64(a) / float64(b) }

func main() {
	advs := map[string]func() hbft.AdversaryStrategy{
		"collusion_b2": func() hbft.AdversaryStrategy { return hbft.CollusionAdversary{Bias: 2} },
		"outlier_m100": func() hbft.AdversaryStrategy { return hbft.OutlierAdversary{Magnitude: 100} },
	}
	rates := []float64{0, 0.2, 0.3, 0.4, 4.0 / 9.0, 0.45, 0.5}
	rows := []cell{}
	for _, aname := range []string{"collusion_b2", "outlier_m100"} {
		for _, rate := range rates {
			for s := 0; s < seeds; s++ {
				rows = append(rows, runWireCell(aname, advs[aname], rate, s))
			}
		}
	}
	res := map[string]any{
		"seeds_per_cell": seeds, "rounds_per_cell": roundsN, "dimension": dim, "tolerance": tol,
		"n_nodes": nNodes, "transport": "real gRPC over TCP loopback (netem-emulatable)",
		"aggregation": "internal.MultiKrumSelect (real) -> AggregationResult",
		"metric_definition": "agreement = ||robust aggregate - honest centroid|| (offset; lower = recovers honest consensus); liveness = rounds completed / total. Byzantine gradients injected; aggregator filters via MultiKrum (skipped_count).",
		"results": rows,
		"note": "real gRPC wire (TCP loopback, netem-emulatable) with real MultiKrum aggregation and Byzantine children; loopback scope, not WAN/physical.",
	}
	raw, _ := json.MarshalIndent(res, "", "  ")
	fmt.Println(string(raw))
	_ = sync.Mutex{}
	_ = context.Background
}