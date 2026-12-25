# Adaptive / colluding Byzantine — 2026-12-25 results

## Unit evidence

`internal/hbft/multikrum_adaptive_test.go` uses the production
`internal.MultiKrumAggregate` with `n=8`, `f=2`, `m=6` and 6 honest
gradients in a small cluster around 0.5. The two Byzantine gradients are
crafted by the existing `hbft` adversaries with a coherent bias from the honest
centroid. 32 seeds per configuration.

| Adversary / bias | Byzantine selections | Result |
|---|---:|---|
| Collusion, bias 0.00 | 64/64 (both Byzantine, every seed) | NOT filtered — indistinguishable |
| Collusion, bias 0.01 | 64/64 (both Byzantine, every seed) | NOT filtered — boundary |
| Collusion, bias 0.05 … 2.00 | 0/192 | filtered |
| Krum-targeting, bias 2.00 | 0/192 | filtered |
| Equivocation, bias 1.00 | 0/192 | filtered |
| Zero-slack, bias 2.00 | 0/192 | filtered |

The measured transition for coherent collusion is between 0.01 and 0.05 on
this fixed honest cluster. At bias 0/0.01 Multi-Krum selects both Byzantine
gradients in every seed; at 0.05 it selects none in any seed. That is the
boundary where Multi-Krum's distance-based assumption fails: a coherent fake
cluster inside the honest spread is not separable by neighbor distance.

Additional unit cases:

- Identical honest and Byzantine gradients (`[1 2 3]`): the aggregate is
  exactly `[1 2 3]` with 6 selections; the selection may include Byzantine
  indices because the gradients are indistinguishable. The aggregate remains
  correct; labeling is not possible.
- Honest ties with far Byzantine (`{0},{0},{1},{1},{2},{2}` vs `{100},{100}`):
  Byzantine filtered, aggregate `1.0`.
- Invalid `f >= n/2` configs (`n=6 f=3`, `n=8 f=4`, `n=10 f=5`, `n=5 f=2`,
  `n=4 f=1`) reject with `n > 2f+2`.
- Zero-dimension gradients (`{{}, {}, ...}` or one empty inner slice) are
  rejected by `MultiKrumSelect`/`MultiKrumAggregate`; previously accepted.

`go test ./internal/...` passes all packages, including the new adaptive/edge
tests.

## Live LAN evidence

Agent image: `mohawk/node-agent:adaptive` (built from Host A with the new
`adaptive`/`colluding`/`krum-targeting`/`equivocation` modes; loaded on
Desk-Mini). Orchestrator: `mohawk/orchestrator:main-certs`. Hosts A
`10.0.0.87`, B `10.0.0.29`; 8 agents; `f=2`, `batch=8`, `m=6`; test certs,
not production.

| Run | Byzantine mode/bias | Complete batches | Selected | Byzantine filtered | Modes | Result |
|---|---|---:|---:|---|---|---|
| `adaptive-large-m6` | adaptive, offset 2.0 (cluster center 3.0) | 10/10 | 6 (0–5 every round) | 6,7 every round | 6 seeded + 2 adaptive | PASS (`ok=true`) |
| `colluding-large-m6` | colluding, offset 2.0 (center 3.0) | 10/10 | 6 (0–5 every round) | 6,7 every round | 6 seeded + 2 colluding | PASS (`ok=true`) |
| `adaptive-lowbias-m6` | adaptive, offset 0.01 (center 1.01) | 10/10 | 6 (both Byzantine selected every round) | expected NOT filtered; live failed | 6 seeded + 2 adaptive | FAIL (boundary; live) |

`adaptive-large-m6/run-summary.json` reports `ok=true`, 10 complete batches,
10/10 decisions with selected nodes 0–5 and filtered 6–7, `filtered_total=20`,
8/8 agents initialized, and all 10 agent rounds present. `colluding-large-m6`
is also `ok=true`: 10/10, same selected/filtered sets, modes `colluding` on
nodes 6–7, 8/8 agents. Both are LAN clear-separated adaptive/colluding-cluster
passes, not WAN or adaptive-resilience proofs: the bias is large enough to
separate the fake cluster.

The live low-bias case completed 10/10 with `ok=false`: both Byzantine nodes
6–7 were selected in every round (`selected_counts=[6]`,
`byzantine_check.all_byzantine_filtered_every_round=false`), confirming the
unit-test boundary live. A coherent bias of 0.01 is inside the honest spread,
so Multi-Krum selects the fake cluster; the 0.05+ live passing side is not
run, while the unit test filters 0/192 at 0.05+. This is a boundary failure,
not a pass; the large-bias LAN passes (T2b/T2c) remain valid.

## What this raises / what it does not

Raises: the suite now has a controlled adaptive/colluding unit boundary and a
large-bias live LAN pass where Multi-Krum filters a coherent fake cluster.
The previous clear-outlier-only claim is extended to a coherent fake cluster
at a separable bias.

Does not raise: general Byzantine safety, WAN/partition/liveness, full
BFT/consensus, 1M scale, hardware TPM, or external pentest. A small coherent bias (0.01) defeats the filter live (10/10 `ok=false`) and in the unit test (64/64); the 0.05+ live passing side is not run. The live runs use test certs and a LAN, not production.