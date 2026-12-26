# Live chaos / crash-fault drill — 2026-12-26

Command:

```bash
bash scripts/chaos_readiness_drill.sh orchestrator
bash scripts/chaos_readiness_drill.sh tpm-metrics
```

Raw artifacts: `live-chaos-2026-12-26/*.json` (baseline / failure / recovery / summary per scenario).

| Scenario | Injection | Recovery latency | Threshold | Result |
|---|---|---|---|---|
| orchestrator | container stopped and restarted mid-run | 20 s | 90 s | ok |
| tpm-metrics | container stopped and restarted mid-run | 10 s | 90 s | ok |

Every readiness check reported `true` after recovery (Prometheus targets up; proof / hybrid / tpm / bridge / accelerator series present and non-negative; supply invariant; `tpm_health`; `grafana_health`); `failures` was empty for both scenarios.

Scope: crash/recovery of the orchestrator and metrics containers on the full compose stack. It does **not** cover killing a node-agent mid-aggregation, or a partition/loss event while Byzantine nodes are active — those are the tc-netem run (`benchmarks/artifacts/zk-netem-adversarial-2026-12-26/`) and the blocked two-host adaptive suite.
