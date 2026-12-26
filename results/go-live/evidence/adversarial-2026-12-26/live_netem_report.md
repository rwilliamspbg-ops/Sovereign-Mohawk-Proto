# Live tc-netem partition / loss — ZK prove/verify path, 2026-12-26

Command:

```bash
python3 benchmarks/zk_netem_orchestrator.py run --allow-tc --keep-going \
  --conditions lan_baseline,loss_5pct,partition_100pct_egress --n 5 --phase-timeout 180 \
  --out-dir benchmarks/artifacts/zk-netem-adversarial-2026-12-26 \
  --verifier-bin ./zknetemprobe_win.exe --prover-bin /tmp/zknetemprobe_linux \
  --keys-local scratch/zkkeys --keys-remote /tmp/zkkeys
```

Shape: `tc netem` on Desk-mini `<iface>`, one-way egress toward the verifier `198.51.100.87:54321` only (SSH on :22 is pinned to a separate class); the verdict direction is ingress and unshaped. A watchdog clears the root qdisc on egress failure or deadline.

| Phase | Loss | Accepted | Timeouts | Verdict |
|---|---|---|---|---|
| lan_baseline | 0 % | 5/5 | 0 | pass |
| loss_5pct | 5 % | 5/5 | 0 | pass |
| partition_100pct_egress | 100 % | 0/5 | 5 | outage_expected |

Malformed-input rejection in the reachable phases: `false_statement`, `tampered`, `truncated`, `garbage` each rejected (`all_rejected: true`, `no_false_accepts: true`). In the 100 % partition phase the same cases time out rather than reject, because the proofs never reach the verifier — `all_rejected: false`, `no_false_accepts: true`, which is the expected outage.

Baseline latency: first sample 2159 ms (setup), steady-state ~22–28 ms. 5 % loss steady-state ~22–45 ms.

Raw artifacts: `live-netem-2026-12-26/summary.json`, `run-meta.json`, `per-phase/{lan_baseline,loss_5pct,partition_100pct_egress}.json`.

Scope: this is a one-way egress netem/partition of the ZK prove/verify request path on the LAN, not a symmetric two-way WAN and not a live Byzantine aggregation run. Full two-way partition would make cryptographic rejection unobservable by design (timeouts, not rejects).
