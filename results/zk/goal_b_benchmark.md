# Goal B Bench Result

Measured 2026-12-01 on `research/optional-zk-modes`.
Host: AMD Ryzen AI 7 350 / Radeon 860M, Windows, Go 1.27.4.

## Command

```
go test ./internal/optional/sampledcheck/ -bench=BenchmarkRoundTripPerSample -benchmem -run=^$
```

## Result

| Metric | Value |
|---|---|
| Iterations (`b.N`) | 505,400 |
| `ns/op` | 4,110 |
| `B/op` | 1,808 |
| `allocs/op` | 72 |

## Figure

- Goal-B sampled (Freivalds-style) consistency check (Make + Verify round-trip, `s=4` default samples): **4,110 ns/op (~4.1 µs per round-trip; ~1.03 µs/sample)**.
- Allocations and GC work: 1,808 B/op, 72 allocs/op.

## Tagging (design doc `go/zk-research-tracks.md` §2)

- Goal B added R1CS cost: **0** (off-circuit Go crypto; `go build`/`vet` pass, `go test` pass).
- Goal B CPU/GD cost: **MEASURED** — see figures above.
- Default circuit `WeightUpdateCircuit` unchanged: 11,165 constraints (MEASURED, `results/zk/weight-proof-latest.json`, legacy compatibility circuit).
