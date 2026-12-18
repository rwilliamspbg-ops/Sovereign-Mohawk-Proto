# DP Batch Aggregation Facade

`internal/dpbatch` is a thin, typed facade over `internal/dpwire` for callers
that already have a fixed participant roster and an append-only budget ledger.

The facade is deliberately narrow:

- It requires `Config.Participation` to be known before updates arrive.
- It rejects data-dependent selections (`Multi-Krum`, top-utility, or any other
  selection) at construction with `dpwire.ErrDataDependentSelection`.
- It returns `dpwire.ErrBudgetExhausted` without a vector when the ledger
  rejects a step.
- It never falls back to the accounting-only aggregation path.

The existing production HTTP release endpoint in `cmd/fl-aggregator` remains
the operational entry point. This package gives an embeddable batch API the
same fail-closed behavior.

Usage:

```go
ledger, err := dpwire.NewAccountantLedger(dpwire.LedgerConfig{
    MaxEpsilon: budget,
    Delta:      1e-5,
    Alpha:      10,
})
if err != nil { ... }

agg, err := dpbatch.New(cfg, ledger)
if err != nil { ... }

result, err := agg.Aggregate(ctx, updates)
if err != nil { ... }
// result.Vector is only valid after a committed ledger step.
```

The ledger is the sole budget authority. Do not wrap it in a secondary
counter that can be reset or updated independently.

See `docs/DP_PRODUCTION_POLICY.md` for the production boundary: fixed roster,
fixed denominator, additive sampled Gaussian, `δ > 0`, composition accounting,
and no DP claim for the accounting-only or data-dependent paths.