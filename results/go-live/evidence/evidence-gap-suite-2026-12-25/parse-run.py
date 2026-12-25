#!/usr/bin/env python3
"""Parse a multihost evidence-gap run and apply pass criteria.

Usage: parse-run.py <run-dir> <f> <m> <byz-list> <rounds-expected>
"""
import json
import re
import sys
from pathlib import Path

run_dir = Path(sys.argv[1])
f_expected = int(sys.argv[2])
m_expected = int(sys.argv[3])
byz_expected = [int(x) for x in sys.argv[4].split(",") if x.strip() != ""]
rounds_expected = int(sys.argv[5])
log_only = len(sys.argv) > 6 and sys.argv[6] == "--log-only"

log = (run_dir / "orchestrator.log").read_text(errors="replace") if (run_dir / "orchestrator.log").exists() else ""
metrics = (run_dir / "orchestrator-metrics.txt").read_text(errors="replace") if (run_dir / "orchestrator-metrics.txt").exists() else ""

pat = re.compile(
    r"multikrum decision: batch=(\d+) f=(\d+) m=(\d+) selected=(\d+) filtered=(\d+) "
    r"selected_nodes=(.*?) filtered_nodes=(.*?) result=(\w+)"
)
decisions = []
for line in log.splitlines():
    m = pat.search(line)
    if not m:
        continue
    batch, f, m, selected, filtered, sel_nodes, filt_nodes, result = m.groups()
    sel = [int(x.replace("node-agent-", "")) for x in sel_nodes.split(",") if x.strip()]
    filt = [int(x.replace("node-agent-", "")) for x in filt_nodes.split(",") if x.strip()]
    decisions.append({
        "batch": int(batch),
        "f": int(f),
        "m": int(m),
        "selected": int(selected),
        "filtered": int(filtered),
        "selected_nodes": sel,
        "filtered_nodes": filt,
        "result": result,
        "line": line.strip(),
    })

def metric(name, labels=None):
    if labels is None:
        pat_m = re.compile(r"^" + re.escape(name) + r" (\S+)$", re.M)
    else:
        lab = ",".join(f'{k}="{v}"' for k, v in labels.items())
        pat_m = re.compile(r"^" + re.escape(name) + r"\{" + re.escape(lab) + r"\} (\S+)$", re.M)
    ms = pat_m.findall(metrics)
    return float(ms[-1]) if ms else None

last_round = metric("mohawk_orchestrator_last_round")
batches_success = metric("mohawk_orchestrator_multikrum_batches_total", {"result": "success"})
filtered_total = metric("mohawk_orchestrator_multikrum_filtered_total")
batches_error = metric("mohawk_orchestrator_multikrum_batches_total", {"result": "error"})

# Gradient modes and agent initialization from the captured container env/logs.
modes = {}
initialized = {}
for i in range(8):
    env_file = run_dir / f"agent-{i}.env.json"
    mode = "unset"
    if env_file.exists():
        try:
            env = json.loads(env_file.read_text())
            for item in env:
                if item.startswith("MOHAWK_GRADIENT_MODE="):
                    mode = item.split("=", 1)[1]
        except Exception:
            mode = "unparsed"
    modes[f"node-agent-{i}"] = mode
    agent_log = run_dir / f"agent-{i}.log"
    rounds_sent = set()
    if agent_log.exists():
        for line in agent_log.read_text(errors="replace").splitlines():
            m = re.search(r"Gradient: sent round=(\d+)", line)
            if m:
                rounds_sent.add(int(m.group(1)))
    initialized[f"node-agent-{i}"] = len(rounds_sent) > 0

byz = set(byz_expected)
byz_selected_rounds = []
byz_unfiltered_rounds = []
bad_m_rounds = []
bad_result_rounds = []
selected_sets = set()
for idx, d in enumerate(decisions, 1):
    sel, filt = set(d["selected_nodes"]), set(d["filtered_nodes"])
    selected_sets.add(tuple(sorted(sel)))
    if d["f"] != f_expected or d["m"] != m_expected:
        bad_m_rounds.append(idx)
    if d["result"] != "success":
        bad_result_rounds.append(idx)
    if byz & sel:
        byz_selected_rounds.append(idx)
    if byz and not byz.issubset(filt):
        byz_unfiltered_rounds.append(idx)

# The prior 2026-12-25 run used the default zero-gradient mode and m=2; with
# meaningful gradients the clean m=6/m=4 selections should vary across rounds.
# For the exact-f m=6 Byzantine run, the selected set is all six honest nodes
# by construction, so a single distinct set is correct there.
expect_variation = (len(byz) == 0 and m_expected != 6) or (len(byz) > 0 and m_expected != 6)
distinct_selected_sets = len(selected_sets)

fail_reasons = []
if not decisions:
    fail_reasons.append("no multikrum decision lines found")
if not log_only and (last_round is None or int(last_round) < rounds_expected):
    fail_reasons.append(f"last_round {last_round} < expected {rounds_expected}")
# The runner waits for N complete decision lines. Require exactly N: a
# trailing incomplete round is a capture defect, not a valid partial result.
complete_batches = len(decisions)
tail_incomplete = complete_batches != rounds_expected
if complete_batches != rounds_expected:
    fail_reasons.append(f"only {complete_batches} complete batches for {rounds_expected} expected rounds")
if bad_m_rounds:
    fail_reasons.append(f"config f/m mismatch in decisions {bad_m_rounds}")
if bad_result_rounds:
    fail_reasons.append(f"non-success decisions {bad_result_rounds}")
if "CRITICAL" in log:
    fail_reasons.append("orchestrator logged CRITICAL")
if byz_selected_rounds:
    fail_reasons.append(f"Byzantine nodes selected in rounds {byz_selected_rounds}")
if byz_unfiltered_rounds:
    fail_reasons.append(f"Byzantine nodes not filtered in rounds {byz_unfiltered_rounds}")
if len(byz) == 0 and m_expected == 2:
    # m=2 is a valid but under-selecting config; record it, do not fail.
    pass
if len(byz) == 0 and distinct_selected_sets <= 1:
    fail_reasons.append("clean run had a single distinct selected set (zero/tied gradients?)")
if len(byz) > 0 and m_expected != 6 and distinct_selected_sets <= 1:
    fail_reasons.append("Byzantine run had a single distinct selected set (suspicious)")
if any(mode not in ("seeded", "byzantine", "adaptive", "colluding", "krum-targeting", "equivocation") for mode in modes.values()):
    fail_reasons.append(f"gradient mode not explicitly seeded/byzantine: {modes}")
if not all(initialized.values()):
    fail_reasons.append(f"agents without any gradient send: { [k for k,v in initialized.items() if not v] }")

summary = {
    "run": run_dir.name,
    "f": f_expected,
    "m": m_expected,
    "byzantine_nodes": byz_expected,
    "rounds_expected": rounds_expected,
    "ok": not fail_reasons,
    "fail_reasons": fail_reasons,
    "metrics": {
        "last_round": int(last_round) if last_round is not None else None,
        "batches_success": int(batches_success) if batches_success is not None else None,
        "batches_error": int(batches_error) if batches_error is not None else None,
        "filtered_total": int(filtered_total) if filtered_total is not None else None,
    },
    "decisions": len(decisions),
    "complete_batches": complete_batches,
    "tail_incomplete": tail_incomplete,
    "selected_counts": sorted({d["selected"] for d in decisions}),
    "distinct_selected_sets": distinct_selected_sets,
    "byzantine_check": {
        "selected_rounds": byz_selected_rounds,
        "unfiltered_rounds": byz_unfiltered_rounds,
        "all_byzantine_filtered_every_round": bool(byz) and not byz_unfiltered_rounds,
    },
    "gradient_modes": modes,
    "agents_initialized": f"{sum(initialized.values())}/8",
    "agent_round_counts": {k: len({int(x) for x in re.findall(r"Gradient: sent round=(\d+)", (run_dir / f'agent-{i}.log').read_text(errors="replace"))}) if (run_dir / f"agent-{i}.log").exists() else 0 for i, k in enumerate([f"node-agent-{i}" for i in range(8)])},
    "decisions_detail": decisions,
}

print(json.dumps(summary, indent=2))
sys.exit(0 if not fail_reasons else 1)
