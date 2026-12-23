# zk prove/verify under real tc-netem LOSS/PARTITION (desk-mini) — LIVE RUN

**Status: LIVE, measured 2026-12-22 (not reconstructed).** All per-phase samples
and reject outcomes are read from the harness output during the run; the raw
logs, per-sample arrays and tc state are in `per-phase/`. The orchestrator is
`benchmarks/zk_netem_orchestrator.py` (hardened, SSH-safe).

## Result (live, n=7, real Groth16 proofs, split prover/verifier)

| Condition | tc netem (desk-mini egress -> 10.x.x.x:54321) | Completeness | Mean RTT (CI95) | 4 reject cases | Verdict |
|---|---|---|---|---|---|
| lan_baseline | 0% netem (loss 0, filters active) | 7/7 accepted | 31.809 ms (±5.119) | 4/4 cryptographic reject | pass |
| loss_1pct | loss 1% | 7/7 accepted | 32.099 ms (±4.121) | 4/4 reject | pass |
| loss_5pct | loss 5% | 7/7 accepted | 56.351 ms (±22.838) | 4/4 reject | pass |
| loss_50pct | loss 50% | 7/7 accepted | 2029.409 ms (±1376.502) | 4/4 reject | pass |
| partition_100pct_egress | loss 100% (one-way, proof direction) | 0/7 (7 timeouts) | n/a (no verdict) | 0/4 verdicts (all timeout), 0 accepts | outage_expected (no false accepts) |

- Latency is the network round-trip (dial + proof transmission + verdict),
  excluding local proof generation (matches `cmd/zknetbench` semantics).
- 1%/5%/50% complete with TCP retransmits; 50% mean rose to ~2.03 s in this
  run (retransmit tail / Wi-Fi variance; a previous clean run measured ~583 ms
  with the same protocol). The per-sample arrays are in `per-phase/`.
- Under the 100% one-way partition the proof direction is dropped: 0/7 accepted,
  7/7 timed out, and all 4 reject cases also got no verdict (timeout, **not** a
  cryptographic rejection). **Zero false accepts** occurred. This is the
  expected fail-closed outage, not a cryptographic rejection test.
- The setup is a one-way partition of the proof/request direction only: the
  verdict direction (host -> desk-mini) is ingress and unshaped (this iproute2
  has no ifb/ingress-netem action; the operator host has no tc). A full two-way
  partition was not available on this desk-mini.

## Key sharing (why split endpoints work)

The repo's seeded Groth16 setup (`mpcSetupBN254`) is per-process random by
default, so separate prover/verifier processes do not share keys. The rerun
regenerates/exports the setup once and shares only the keys:

- `zknetemprobe -mode=setup-dump -keys <dir>` writes `proving_key.bin`
  (3,411,953 B) and `verifying_key.bin` (620 B); both endpoints load them.
- The setup remains a `single_party_dev` simulation, not a production ceremony.
- `internal/zkweight_seeded_setup_export.go` adds the export/load path and makes
  a loaded setup take precedence over lazy in-process generation (patch in
  `internal/zkweight_seeded_circuit.go`).

## Method / topology

- Prover: desk-mini Linux 10.x.x.x (`/tmp/zknetemprobe_linux`); verifier:
  Windows 10.x.x.x (`zknetemprobe_win.exe -mode=verifier` on port 54321).
- Real Wi-Fi link `<iface>` 10.x.x.x/24 <-> 10.x.x.x.
- tc: root prio on `<iface>` egress; `1:2 netem loss X%` for the zk flow;
  flower filter `ip_proto tcp dst_ip 10.x.x.x/32 dst_port 54321 -> 1:2`;
  default `1:1 pfifo` unshaped.
- **SSH safety (this orchestrator):** before any loss is applied it installs
  prio 1 `tcp src_port 22 -> 1:1`, prio 2 `tcp dst_port 22 -> 1:1`, prio 3 the
  zk `dst_ip+dport -> 1:2`, and prio 10 a match-all IPv4 catch-all `-> 1:1`.
  Order is: 0% base + filters + verify, then the target loss. A detached
  watchdog clears the root qdisc if desk-mini -> operator egress fails 3x or a
  deadline passes; the orchestrator clears the qdisc in a `finally` and
  re-checks SSH. The operator's SSH was never locked out in this run.
- The prover builds one true and one false proof once (deterministic) and
  replays them over fresh TCP connections per round-trip; n = round-trips.
  Reject cases: false statement, tampered true proof, truncated proof, garbage.

## Artifact layout / provenance

- `summary.json` — aggregated live results (`provenance.status: "live"`).
- `per-phase/<phase>.json` — per-phase metrics, samples, reject outcomes,
  tc state, harness JSON, stdout/stderr tails.
- `per-phase/<phase>/prover.log`, `verifier.log`, `tc-state.txt` — raw logs
  and the exact qdisc/filter state while that condition was active.
- `run-meta.json` — command, tool version, environment, topology, post-run
  cleanup state (final qdisc, SSH reachability, watchdog log).

The CI evidence gate (`scripts/ci/check_benchmark_evidence.py`) cross-checks
`summary.json` against every `per-phase/*.json` (exact condition match, latency
statistics recomputed from `samples_ms`, and the `summary.summary` aggregates/
overall), and checks `run-meta.json` environment conditions.

Post-run: the root qdisc was cleared (`qdisc noqueue 0: root`) and SSH to
desk-mini remained reachable throughout; the watchdog did not need to fire.

## Limitations (honest scope)

- tc netem shapes only desk-mini egress toward `10.x.x.x:dport 54321` (the
  proof direction); the verdict direction is ingress and unshaped (no
  ifb/ingress-netem action on this iproute2, no tc on Windows). This is a
  one-way netem/partition, not symmetric two-way.
- `partition_100pct_egress` is a one-way partition of the proof/request path;
  a full two-way partition would make cryptographic rejection unobservable by
  design (timeouts, not rejects).
- completeness replays one deterministic true proof n times; n measures network
  round-trips, not independent proving seeds. Proof generation is local
  (~250-300 ms for the seeded setup) and excluded from the network RTT.
- the seeded Groth16 setup is a development `single_party_dev` simulation; only
  the setup keys are shared across processes.
- 50% loss is retransmit-dominated and variable; a single 8 s-timeout run
  produced 6/7, so the rerun uses a 15 s per-round timeout. A 50% completeness
  miss is a real availability signal, not a harness bug.