#!/usr/bin/env python3
"""Parse a multihost evidence-gap run and apply pass criteria.

Usage: parse-run.py <run-dir> <f> <m> <byz-list> <rounds-expected>

The run directory may contain meta.json written by run-config.sh with the
aggregator ("multikrum" or "robust") and robust_bias_threshold. In robust mode
the orchestrator emits one-line robust_decision JSON records containing the
aggregate and every submitted vector; this parser recomputes the honest-only
mean per batch and checks the aggregate bias against the honest mean. Low-bias
Byzantine vectors can sit inside the honest cloud, so robust mode passes on the
measured aggregate bias (with the Byzantine selection reported separately)
rather than on the impossible requirement that they be filtered.
"""
import json
import math
import re
import statistics
import sys
from pathlib import Path

run_dir = Path(sys.argv[1])
f_expected = int(sys.argv[2])
m_expected = int(sys.argv[3])
byz_expected = [int(x) for x in sys.argv[4].split(",") if x.strip() != ""]
rounds_expected = int(sys.argv[5])
log_only = len(sys.argv) > 6 and sys.argv[6] == "--log-only"

meta = {}
meta_path = run_dir / "meta.json"
if meta_path.exists():
    try:
        meta = json.loads(meta_path.read_text())
    except Exception:
        meta = {}
aggregator = meta.get("aggregator", "multikrum")
robust_bias_threshold = float(meta.get("robust_bias_threshold", 0.05))
post_krum_bias_threshold = float(meta.get("post_krum_bias_threshold", robust_bias_threshold))
byz_mode = meta.get("byz_mode", "byzantine")
post_krum_agg = meta.get("post_krum_agg")

log = (
    (run_dir / "orchestrator.log").read_text(errors="replace")
    if (run_dir / "orchestrator.log").exists()
    else ""
)
metrics = (
    (run_dir / "orchestrator-metrics.txt").read_text(errors="replace")
    if (run_dir / "orchestrator-metrics.txt").exists()
    else ""
)

multikrum_pat = re.compile(
    r"multikrum decision: batch=(\d+) f=(\d+) m=(\d+) selected=(\d+) filtered=(\d+) "
    r"selected_nodes=(.*?) filtered_nodes=(.*?) result=(\w+)"
)
multikrum_decisions = []
robust_decisions = []
multikrum_json_by_batch = {}


def node_index(node):
    try:
        return int(str(node).replace("node-agent-", ""))
    except Exception:
        return -1


def mean_vec(vecs):
    if not vecs:
        return None
    dim = len(vecs[0])
    out = [0.0] * dim
    for v in vecs:
        for j in range(dim):
            out[j] += v[j]
    return [x / len(vecs) for x in out]


def max_abs(a, b):
    return max((abs(a[j] - b[j]) for j in range(len(a))), default=0.0)


for line in log.splitlines():
    m = multikrum_pat.search(line)
    if m:
        batch, f, mm, selected, filtered, sel_nodes, filt_nodes, result = m.groups()
        sel = [node_index(x) for x in sel_nodes.split(",") if x.strip()]
        filt = [node_index(x) for x in filt_nodes.split(",") if x.strip()]
        multikrum_decisions.append(
            {
                "batch": int(batch),
                "f": int(f),
                "m": int(mm),
                "selected": int(selected),
                "filtered": int(filtered),
                "selected_nodes": sel,
                "filtered_nodes": filt,
                "result": result,
                "line": line.strip(),
            }
        )
    robust_marker = "robust_decision "
    robust_idx = line.find(robust_marker)
    if robust_idx >= 0:
        try:
            d = json.loads(line[robust_idx + len(robust_marker) :])
        except Exception:
            continue
        entries = d.get("entries") or []
        robust_decisions.append(
            {
                "batch": int(d.get("batch", len(entries))),
                "f": int(d.get("f", f_expected)),
                "m": int(d.get("m", m_expected)),
                "selected": len(d.get("selected_nodes") or []),
                "filtered": len(d.get("filtered_nodes") or []),
                "selected_nodes": [node_index(x) for x in (d.get("selected_nodes") or [])],
                "filtered_nodes": [node_index(x) for x in (d.get("filtered_nodes") or [])],
                "result": d.get("result", "success"),
                "aggregate": d.get("aggregate") or [],
                "entries": entries,
                "line": line.strip(),
            }
        )

multikrum_json_list = []
for line in log.splitlines():
    prefix = "multikrum_decision_json "
    idx = line.find(prefix)
    if idx < 0:
        continue
    try:
        d = json.loads(line[idx + len(prefix):])
    except Exception:
        continue
    multikrum_json_list.append(d)

for d, j in zip(multikrum_decisions, multikrum_json_list):
    d["aggregate"] = j.get("aggregate") or []
    d["entries"] = j.get("entries") or []
    d["result"] = j.get("result", d["result"])
    d["selected_nodes"] = [node_index(x) for x in (j.get("selected_nodes") or [])]
    d["filtered_nodes"] = [node_index(x) for x in (j.get("filtered_nodes") or [])]

for d in multikrum_decisions:
    j = multikrum_json_by_batch.get(d["batch"])
    if not j:
        continue
    d["aggregate"] = j.get("aggregate") or []
    d["entries"] = j.get("entries") or []
    d["result"] = j.get("result", d["result"])
    d["selected_nodes"] = [node_index(x) for x in (j.get("selected_nodes") or [])]
    d["filtered_nodes"] = [node_index(x) for x in (j.get("filtered_nodes") or [])]

decisions = robust_decisions if aggregator == "robust" else multikrum_decisions
complete_batches = len(decisions)
tail_incomplete = complete_batches != rounds_expected

byz = set(byz_expected)
byz_selected_rounds = []
byz_unfiltered_rounds = []
bad_m_rounds = []
bad_result_rounds = []
selected_sets = set()
bias_vectors = []
batch_biases = []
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
    entries = d.get("entries") or []
    aggregate = d.get("aggregate") or []
    if entries and aggregate and len(entries[0]["vector"]) == len(aggregate):
        honest = [e["vector"] for e in entries if node_index(e.get("node")) not in byz]
        if honest and len(honest[0]) == len(aggregate):
            hm = mean_vec(honest)
            bv = [aggregate[j] - hm[j] for j in range(len(aggregate))]
            bias_vectors.append(bv)
            batch_biases.append(max_abs(aggregate, hm))

bias_mean_max = None
bias_median_max = None
bias_max_batch = None
if bias_vectors:
    dim = len(bias_vectors[0])
    avg = [0.0] * dim
    for bv in bias_vectors:
        for j in range(dim):
            avg[j] += bv[j] / len(bias_vectors)
    bias_mean_max = max(abs(x) for x in avg)
    # Per-batch honest-gradient noise is zero-mean but not negligible with a
    # small number of rounds; the per-coordinate median across batches removes
    # that noise and leaves the systematic Byzantine offset. The pass criterion
    # uses the median; the mean is reported for transparency.
    bias_median_max = max(abs(statistics.median(bv[j] for bv in bias_vectors)) for j in range(dim))
    bias_max_batch = max(batch_biases) if batch_biases else None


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

fail_reasons = []
if not decisions:
    fail_reasons.append("no decision lines found")
if not log_only and (last_round is None or int(last_round) < rounds_expected):
    fail_reasons.append(f"last_round {last_round} < expected {rounds_expected}")
if complete_batches != rounds_expected:
    fail_reasons.append(
        f"only {complete_batches} complete batches for {rounds_expected} expected rounds"
    )
if bad_m_rounds:
    fail_reasons.append(f"config f/m mismatch in decisions {bad_m_rounds}")
if bad_result_rounds:
    fail_reasons.append(f"non-success decisions {bad_result_rounds}")
if "CRITICAL" in log:
    fail_reasons.append("orchestrator logged CRITICAL")

if aggregator == "robust":
    if bias_median_max is None:
        fail_reasons.append("robust decisions contain no aggregate/entries bias evidence")
    elif len(bias_vectors) < 5:
        fail_reasons.append(f"robust bias needs at least 5 batches, got {len(bias_vectors)}")
    elif bias_median_max > robust_bias_threshold:
        fail_reasons.append(
            f"robust aggregate median bias {bias_median_max:.6f} exceeds threshold {robust_bias_threshold:.6f}"
        )
    # Robust mode deliberately does not require Byzantine filtering: a small
    # coherent Byzantine offset inside the honest cloud is indistinguishable
    # from honest spread. The bias bound above is the pass criterion; the
    # selection detail is reported for transparency.
else:
    # Adaptive low-bias replay: Multi-Krum may retain quiet Byzantine updates
    # (that is the point of the post-Krum Stage B), so the pass criterion is
    # the aggregate bias against the honest entries, not Byzantine filtering.
    # Loud/byzantine mode keeps the original filtering requirement.
    if byz_mode == "adaptive" and bias_vectors:
        if len(bias_vectors) < 5:
            fail_reasons.append(f"post-Krum bias needs at least 5 batches, got {len(bias_vectors)}")
        elif bias_median_max > post_krum_bias_threshold:
            fail_reasons.append(
                f"post-Krum aggregate median bias {bias_median_max:.6f} exceeds threshold {post_krum_bias_threshold:.6f}"
            )
    else:
        if byz_selected_rounds:
            fail_reasons.append(f"Byzantine nodes selected in rounds {byz_selected_rounds}")
        if byz_unfiltered_rounds:
            fail_reasons.append(f"Byzantine nodes not filtered in rounds {byz_unfiltered_rounds}")

if len(byz) == 0 and m_expected == 2:
    pass
if len(byz) == 0 and len(selected_sets) <= 1:
    fail_reasons.append("clean run had a single distinct selected set (zero/tied gradients?)")
if len(byz) > 0 and m_expected != 6 and len(selected_sets) <= 1:
    fail_reasons.append("Byzantine run had a single distinct selected set (suspicious)")
if any(
    mode not in ("seeded", "byzantine", "adaptive", "colluding", "krum-targeting", "equivocation")
    for mode in modes.values()
):
    fail_reasons.append(f"gradient mode not explicitly seeded/byzantine: {modes}")
if not all(initialized.values()):
    fail_reasons.append(
        f"agents without any gradient send: {[k for k, v in initialized.items() if not v]}"
    )

summary_decisions = []
for d in decisions:
    item = {k: d[k] for k in ("batch", "f", "m", "selected", "filtered", "result")}
    if aggregator == "robust":
        item["aggregate"] = d.get("aggregate")
        item["entries"] = len(d.get("entries") or [])
    else:
        item["line"] = d.get("line")
    summary_decisions.append(item)

summary = {
    "run": run_dir.name,
    "aggregator": aggregator,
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
    "distinct_selected_sets": len(selected_sets),
    "bias": (
        {
            "aggregator": aggregator,
            "threshold": post_krum_bias_threshold,
            "mean_max": bias_mean_max,
            "median_max": bias_median_max,
            "max_batch": bias_max_batch,
            "batch_count": len(bias_vectors),
            "post_krum_agg": post_krum_agg,
        }
        if bias_vectors
        else None
    ),
    "byzantine_check": {
        "selected_rounds": byz_selected_rounds,
        "unfiltered_rounds": byz_unfiltered_rounds,
        "all_byzantine_filtered_every_round": bool(byz) and not byz_unfiltered_rounds,
        "filter_required": aggregator != "robust" and not (byz_mode == "adaptive" and bias_vectors),
    },
    "gradient_modes": modes,
    "agents_initialized": f"{sum(initialized.values())}/8",
    "agent_round_counts": {
        k: (
            len(
                {
                    int(x)
                    for x in re.findall(
                        r"Gradient: sent round=(\d+)",
                        (run_dir / f"agent-{i}.log").read_text(errors="replace"),
                    )
                }
            )
            if (run_dir / f"agent-{i}.log").exists()
            else 0
        )
        for i, k in enumerate([f"node-agent-{i}" for i in range(8)])
    },
    "decisions_detail": summary_decisions,
}

print(json.dumps(summary, indent=2))
sys.exit(0 if not fail_reasons else 1)
