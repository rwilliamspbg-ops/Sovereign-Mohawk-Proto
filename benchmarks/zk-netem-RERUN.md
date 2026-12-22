# Rerun procedure: real tc-netem zk prove/verify on desk-mini

**Status (2026-12-22):** the live 5-phase rerun was completed successfully with
the hardened orchestrator. This document is the exact procedure to reproduce or
rerun it, including recovery if desk-mini is locked out by a stale qdisc.

The live result is in
`benchmarks/artifacts/zk-netem-loss-partition/summary.json` (provenance
`"live"`), with per-phase logs/arrays under `per-phase/`. The tool is
`benchmarks/zk_netem_orchestrator.py` (v1.0.0).

---

## 0. Preconditions

- desk-mini reachable over SSH (alias `deskmini` -> `ryan@10.0.0.29`, key in
  `~/.ssh/config`), and `wlp0s20f3` present with a clean or stale qdisc.
- Passwordless sudo for tc only:
  `sudo -n /usr/sbin/tc qdisc show dev wlp0s20f3` must succeed.
- The verifier host (operator, e.g. 10.0.0.87) can accept inbound TCP on
  54321 from desk-mini (Windows Firewall may need to allow the probe/verifier;
  the prior run worked with the existing rules).
- The harness and shared keys are present (see step 2). The orchestrator's
  `check` verifies all of this without changing tc.

Quick preflight (no network changes):

```bash
cd /c/Users/rwill/Sovereign-Mohawk-Proto
python3 benchmarks/zk_netem_orchestrator.py self-test
python3 benchmarks/zk_netem_orchestrator.py check --verifier-bin ./zknetemprobe_win.exe
```

`self-test` validates the tc rule construction/order, the `tc filter show`
parser, and the grading logic (including the partition outage and the
0%-before-loss ordering) without touching the network. `check` verifies SSH,
sudo-for-tc, the interface, the local verifier, the remote prover, and both
key directories; it exits 2 with a `BLOCKER` message if anything is missing.

---

## 1. If desk-mini is locked out by a 100% egress qdisc (or after a crash)

A stale root qdisc with `netem loss 100%` and no catch-all can drop desk-mini's
SSH replies. TCP/SSH to 10.0.0.29:22 times out while ICMP may still reply.

**Do not run the orchestrator until SSH is back.** Use the console/OOB or a
reboot. From any working channel on desk-mini (console, or a second path that
is not shaped):

```bash
sudo -n /usr/sbin/tc qdisc del dev wlp0s20f3 root
sudo -n /usr/sbin/tc qdisc del dev wlp0s20f3 ingress 2>/dev/null || true
tc qdisc show dev wlp0s20f3        # expect: qdisc noqueue 0: root refcnt 2
```

Then verify SSH from the operator host:

```bash
ssh deskmini 'echo SSH_OK; tc qdisc show dev wlp0s20f3'
```

If a reboot is the only option, reboot, then confirm the qdisc is clean and
SSH works before continuing. The hardened orchestrator also arms a detached
watchdog that clears the root qdisc if desk-mini -> operator egress fails 3x or
a deadline passes, and it always clears the qdisc in a `finally` block — but
the operator must still be able to reach desk-mini to start/stop the run.

Orchestrator-only teardown (if the orchestrator is alive but the host is dirty):

```bash
python3 benchmarks/zk_netem_orchestrator.py teardown --ssh-target deskmini --iface wlp0s20f3
```

This kills the watchdog, deletes the root qdisc, and reports SSH reachability.

---

## 2. Restore / rebuild the harness and shared keys

The split probe and the setup export were cleaned from the working tree and are
recovered from source in this repo:

- `cmd/zknetemprobe/main.go` — split prover/verifier (`setup-dump`, `verifier`,
  `prover`, `stmt`), length-prefixed proof/verdict protocol, per-sample JSON.
- `internal/zkweight_seeded_setup_export.go` — export/load the seeded Groth16
  `(pk, vk)`; `internal/zkweight_seeded_circuit.go` was patched so a loaded
  setup takes precedence over lazy in-process generation (and restores the
  compiled constraint system).

Rebuild both targets (Linux for desk-mini, Windows for the operator host):

```bash
cd /c/Users/rwill/Sovereign-Mohawk-Proto
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -o zknetemprobe_linux ./cmd/zknetemprobe
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o zknetemprobe_win.exe ./cmd/zknetemprobe
scp -q zknetemprobe_linux deskmini:/tmp/zknetemprobe_linux
ssh deskmini 'chmod +x /tmp/zknetemprobe_linux'
```

Generate the shared seeded setup once (keys are ~3.4 MB PK + 620 B VK) and put
identical copies on both endpoints. The prover and verifier must load the same
`proving_key.bin`/`verifying_key.bin`; the repo's seeded setup is per-process
random otherwise.

```bash
# generate on desk-mini (or any host with the Linux probe)
ssh deskmini 'mkdir -p /tmp/zkkeys && chmod 700 /tmp/zkkeys'
scp zknetemprobe_linux deskmini:/tmp/zknetemprobe_linux   # if not already
ssh deskmini '/tmp/zknetemprobe_linux -mode=setup-dump -keys /tmp/zkkeys'

# copy the same keys to the operator host (used by the local verifier)
scp -q deskmini:/tmp/zkkeys/proving_key.bin deskmini:/tmp/zkkeys/verifying_key.bin scratch/zkkeys/
ls -l scratch/zkkeys   # proving_key.bin ~3411953, verifying_key.bin ~620
```

Sanity checks (no tc changes):

```bash
# endpoints must derive the same true statement
ssh deskmini '/tmp/zknetemprobe_linux -mode=stmt'
./zknetemprobe_win.exe -mode=stmt
# the two JSON true_statement blocks must match exactly
```

If the keys are already present and identical, skip regeneration. If a key
file is missing/corrupt, the orchestrator's `check` exits 2; regenerate rather
than letting the prover fall back to an in-process setup (that would not match
the verifier and would fail closed).

---

## 3. Run the full suite

From the repo root, with the real verifier binary on the host and the probe on
desk-mini. This is the exact command used for the live run:

```bash
python3 benchmarks/zk_netem_orchestrator.py run \
  --allow-tc \
  --verifier-bin ./zknetemprobe_win.exe \
  --out-dir benchmarks/artifacts/zk-netem-loss-partition \
  --timeout-ms 15000 \
  --phase-timeout 400
```

What it does, in order per phase:

1. Picks the verifier port (default 54321) and installs the shaper with
   **0% loss**, then adds the SSH-safe filters and a match-all catch-all and
   verifies them (`tc -s filter show`).
2. Only then applies the phase loss (0/1/5/50/100%) by replacing `1:2 netem`.
3. Starts the local verifier on `0.0.0.0:54321` with the shared verifying key,
   waits for the port, runs the remote prover (`/tmp/zknetemprobe_linux
   -mode=prover -addr 10.0.0.87:54321 -keys /tmp/zkkeys -n 7
   -timeout-ms 15000`), captures stdout/stderr and fetches `prover.json`.
4. Grades completeness (true proofs accepted), fail-closed (4 reject cases),
   and latency (mean + 95% CI from the per-sample array). The 100% one-way
   partition is graded `outage_expected` when 0/7 accept with no false accepts
   and the reject cases time out (no cryptographic verdict is observable).
5. Restores 0% loss, clears the root qdisc in a `finally`, stops the watchdog,
   and re-checks SSH.

Useful options:

- `--conditions lan_baseline,loss_1pct,loss_5pct,loss_50pct,partition_100pct_egress`
  (default; subset allowed).
- `--n 7` (accept round-trips; the harness default is 7).
- `--timeout-ms` per round-trip (15000 recommended; 8000 can flake at 50% loss).
- `--phase-timeout` per phase (400s; the partition takes ~2.5 min at 15 s x 11).
- `--no-watchdog` (arm no watchdog; the SSH-safe filters + finally cleanup
  still apply, but you lose the automatic egress-failure kill).
- `--keep-going` (continue after a failed phase instead of stopping early).
- `--adopt-existing` (replace a foreign root qdisc; only if it is stale bench
  state and you own the host).
- `--operator-host <ip>` if `$SSH_CLIENT` is unavailable.

Exit codes: `0` all expected conditions passed (or the expected partition
outage), `1` a condition failed, `2` preflight/blocker or SSH unreachable after
cleanup, `3` self-test failure.

Output layout:

```
benchmarks/artifacts/zk-netem-loss-partition/
  summary.json                     aggregated live results (provenance.status=live)
  run-meta.json                    command, tool version, environment, post-run state
  per-phase/<phase>.json           metrics, samples_ms, reject_cases, tc-state, harness JSON, tails
  per-phase/<phase>/prover.log     remote stdout/stderr (incl. RESULT_JSON)
  per-phase/<phase>/verifier.log   verifier verdicts
  per-phase/<phase>/tc-state.txt   qdisc + filter state while active
```

The orchestrator never fabricates samples: if the harness JSON/`RESULT_JSON` is
missing, the phase is `INCOMPLETE_EVIDENCE` and the raw output is preserved.

---

## 4. Expected result (this run)

| Phase | Completeness | Mean RTT (CI95) | Reject cases | Verdict |
|---|---|---|---|---|
| lan_baseline | 7/7 | 31.809 ms (±5.119) | 4/4 reject | pass |
| loss_1pct | 7/7 | 32.099 ms (±4.121) | 4/4 reject | pass |
| loss_5pct | 7/7 | 56.351 ms (±22.838) | 4/4 reject | pass |
| loss_50pct | 7/7 | 2029.409 ms (±1376.502) | 4/4 reject | pass |
| partition_100pct_egress | 0/7 (7 timeouts) | n/a | 0/4 verdicts (all timeout), 0 accepts | outage_expected |

Overall: pass. Post-run: root qdisc `noqueue`, SSH reachable, watchdog did not
fire. The 50% mean is retransmit-dominated and variable (~583 ms in an earlier
clean run, ~2.03 s here); the per-sample arrays are authoritative.

---

## 5. Teardown / recovery after a run

The orchestrator clears the root qdisc and stops the watchdog when it exits, but
you can force it:

```bash
python3 benchmarks/zk_netem_orchestrator.py teardown --ssh-target deskmini --iface wlp0s20f3
# or manually:
ssh deskmini 'sudo -n /usr/sbin/tc qdisc del dev wlp0s20f3 root 2>/dev/null || true; tc qdisc show dev wlp0s20f3'
```

Verify `qdisc noqueue 0: root` and SSH reachability. Remove the temporary
`/tmp/zk-netem-*` and `/tmp/zk_netem_watchdog_*` files if desired (the
orchestrator uses per-PID paths and cleans the watchdog; the prover temp dirs
are harmless).

---

## 6. Troubleshooting

- **`refusing to replace a foreign root qdisc`** — a stale/non-prio root qdisc
  exists. Clear it if it is bench state
  (`sudo -n /usr/sbin/tc qdisc del dev wlp0s20f3 root`), or use
  `--adopt-existing` only if you own it. Do not force-replace a qdisc you do
  not own.
- **SSH hangs during the run / lockout** — the prio 1/2 SSH filters and prio
  10 catch-all should prevent it. If SSH still fails, the host may have a
  foreign qdisc or the filters were not verified; the orchestrator aborts and
  clears. Use console/OOB/reboot, clear the qdisc, and re-run `check`. Inspect
  `per-phase/<phase>/tc-state.txt` for the active filters.
- **`watchdog not armed (desk-mini cannot reach the egress probe; firewall?)`**
  — the host firewall blocks the probe port. The run continues with the
  SSH-safe filters + finally cleanup (no automatic kill); optionally open the
  probe port or re-run with the firewall allowed.
- **50% completeness 6/7** — retransmit/timeout variance, not a cryptographic
  failure. Re-run that phase with `--timeout-ms 15000` (or higher) and, if it
  persists, treat it as a real availability signal. Do not silently lower the
  timeout to make it pass.
- **Partition shows 0/7 and 4 timeouts** — expected (`outage_expected`), not a
  failure. The reject cases never reached the verifier, so cryptographic
  rejection is unobservable by design; zero false accepts is the fail-closed
  property being asserted.
- **`BLOCKER: remote prover or shared keys missing`** — deploy
  `/tmp/zknetemprobe_linux` and `/tmp/zkkeys/{proving_key.bin,verifying_key.bin}`
  (step 2), or fix the paths (`--prover-bin`, `--keys-remote`,
  `--keys-local`, `--verifier-bin`).
- **`BLOCKER: passwordless sudo for /usr/sbin/tc unavailable`** — grant the
  bench user NOPASSWD for `/usr/sbin/tc` (the prior host had this), or run the
  orchestrator from a session with the needed sudo rights.

---

## 7. Scope / limits (unchanged by rerunning)

- One-way egress only: this iproute2 has no ifb/ingress-netem action and the
  operator host has no tc, so only desk-mini's proof direction is shaped. The
  verdict direction is ingress and unshaped. A full two-way partition was not
  available.
- The seeded Groth16 setup is a `single_party_dev` simulation; only the setup
  keys are shared. This is not a production ceremony or a machine-checked
  security proof.
- n=7 replays one deterministic true proof; completeness measures network
  round-trips, not independent proving seeds. Proof generation is local and
  excluded from the reported RTT.
- The 100% condition is a one-way partition of the proof/request path; a full
  two-way partition would make cryptographic rejection unobservable (timeouts,
  not rejects).