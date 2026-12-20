# Nova/IVC folding research package (Goal D)

Research package for the Goal D track: **Nova / IVC (incremental verifiable
computation) folding** as the alternative per-round ZK proof scheme.

## Status

- Research skeleton only.
- **No production consumer.**
- **No measured numbers.** Every benchmark row in `folding_benchmark_test.go`
  is `NOT-YET-MEASURED`. No timing, throughput, or constraint figure from this
  package may be cited anywhere in the repo.

## Files

| File | Role |
|---|---|
| `go.mod` | nested module root; kept out of `go build ./...` (opt-in required) |
| `folding.go` | research API: `Scheme`, `Step`, `Prove`, `Verify` (placeholders) |
| `folding_benchmark_test.go` | benchmark placeholder + measurement surface |
| `go/zk-research-tracks.md` | Goal D design: constraints, placement, honest-labelling rule |

## Open questions

1. Which folding library to delegate to (consensys gnark folding companions or
   an external crate), and whether the existing `WeightUpdateCircuit` (11,165
   constraints) or the Nova/IVC recursive path is cheaper per round at
   transformer scale.
2. If folded, how the proof becomes the single per-epoch verification anchor,
   and where the runtime TPM attestation (Goal C) still sits (it stays off
   circuit; folding does not touch it).

## Opt-in usage

This package lives under a nested `go.mod`, so it is NOT compiled by the main
module's `go build ./...`. It is a separate module and must be opted into
explicitly:

```
cd go/nova_ivc && go test ./...
```
