#!/usr/bin/env python3
"""CI gate: committed benchmark evidence must be generated, strict-JSON, host-clean.

Issue #701 (single-source/strict-JSON/host-hygiene) extended by #717 to every
tracked per-rep evidence family under ``benchmarks/artifacts/``:

  1. Single source of truth — every committed full_suite ``summary.csv`` must
     equal ``render_summary_rows(report.json)`` from ``benchmarks/full_suite.py``.
     A hand-edited / hand-copied summary fails here.
  2. Strict JSON — every committed ``*.json`` parses with ``allow_nan=False``
     (no ``NaN``/``Infinity``), i.e. is valid strict JSON a third party can load.
  3. Host hygiene — no hostname / LAN identifiers (private IPv4, MAC, ``*.local``,
     ``DESKTOP-*`` hostnames, ``ssid``) in committed evidence. A coarse
     ``host_label`` machine class is allowed; a specific host identity is not.
  4. Per-rep cross-checks (#717) — WAN report aggregates are recomputed from
     rep-*.json and summary.csv rows are compared field-by-field (combined_tps
     enforced when populated); zk-netem summary.json must match per-phase/*.json
     and its latency/summary aggregates must recompute; adaptive report summaries
     must match their per-seed runs and paired CSVs, and variant JSON/CSV rows
     must match their per-seed arrays.

Run from the repo root:  python3 scripts/ci/check_benchmark_evidence.py
Pass ``--fix`` to regenerate a divergent full_suite summary.csv in place.
"""

from __future__ import annotations

import argparse
import csv
import importlib.util
import io
import json
import math
import re
import statistics
import sys
from pathlib import Path
from typing import Any

REPO = Path(__file__).resolve().parents[2]
ART = REPO / "benchmarks" / "artifacts"
FULL_SUITE = REPO / "benchmarks" / "full_suite.py"
_ROOT = REPO  # set to the scanned root by check_evidence() for relative messages

# Host / LAN identity patterns. Deliberately specific: these are identifiers, not
# evidence. `host_label` (e.g. "windows+deskmini") is a machine *class* and is fine.
HOST_PATTERNS = [
    (
        "private IPv4",
        re.compile(
            r"\b(?:10\.\d{1,3}\.\d{1,3}\.\d{1,3}"
            r"|192\.168\.\d{1,3}\.\d{1,3}"
            r"|172\.(?:1[6-9]|2\d|3[01])\.\d{1,3}\.\d{1,3})\b"
        ),
    ),
    ("MAC address", re.compile(r"\b(?:[0-9a-fA-F]{2}:){5}[0-9a-fA-F]{2}\b")),
    ("mDNS/.local host", re.compile(r"\b[\w-]+\.local\b")),
    ("DESKTOP-* hostname", re.compile(r"\bDESKTOP-[A-Z0-9]{4,}\b", re.IGNORECASE)),
    ("wifi ssid field", re.compile(r"\bssid\b", re.IGNORECASE)),
    ("host NIC name", re.compile(r"\b(?:wlp|wlan|enp|eno)\d\w*\b")),
]


def _load_full_suite():
    spec = importlib.util.spec_from_file_location("full_suite", FULL_SUITE)
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


def _json_files(art: Path | None = None) -> list[Path]:
    root = art or ART
    return sorted(p for p in root.rglob("*.json") if p.is_file())


def _all_files(art: Path | None = None) -> list[Path]:
    root = art or ART
    return sorted(p for p in root.rglob("*") if p.is_file())


def check_strict_json(files: list[Path]) -> list[str]:
    bad = []
    for p in files:
        raw = p.read_text(encoding="utf-8", errors="replace")
        try:
            json.loads(
                raw,
                parse_constant=lambda c: (_ for _ in ()).throw(
                    ValueError(f"non-strict constant {c}")
                ),
            )
        except Exception as e:  # noqa: BLE001
            bad.append(f"{p.relative_to(_ROOT)}: not valid strict JSON: {e}")
    return bad


def check_host_hygiene(files: list[Path]) -> list[str]:
    bad = []
    for p in files:
        text = p.read_text(encoding="utf-8", errors="replace")
        for name, rx in HOST_PATTERNS:
            m = rx.search(text)
            if m:
                bad.append(
                    f"{p.relative_to(_ROOT)}: {name} identifier {m.group(0)!r} "
                    "leaked into committed evidence"
                )
    return bad


def _summary_pairs(art: Path | None = None) -> list[tuple[Path, Path]]:
    """(report.json, summary.csv) pairs ``full_suite.py`` generates.

    Scoped to ``artifacts/full_suite/``: other artifact dirs (wan_distributed_*,
    adaptive_*, zk-netem-*) are produced by their own drivers with their own
    summary schema and must not be checked against this renderer.
    """
    root = art or ART
    pairs = []
    for rep in sorted((root / "full_suite").rglob("report.json")):
        summ = rep.with_name("summary.csv")
        if summ.is_file():
            pairs.append((rep, summ))
    return pairs


def check_single_source(fix: bool, art: Path | None = None) -> list[str]:
    fs = _load_full_suite()
    bad = []
    for rep, summ in _summary_pairs(art):
        report = json.loads(rep.read_text(encoding="utf-8"))
        expected_rows = fs.render_summary_rows(report)
        buf = io.StringIO()
        csv.writer(buf).writerows(expected_rows)
        committed = summ.read_text(encoding="utf-8")
        if _rows(committed) == _rows(buf.getvalue()):
            continue
        if fix:
            summ.write_text(buf.getvalue(), encoding="utf-8", newline="")
            continue
        bad.append(
            f"{summ.relative_to(_ROOT)}: diverges from "
            f"{rep.relative_to(_ROOT)} (regenerate with --fix); the committed "
            "summary is hand-edited, not generated"
        )
    return bad


def _rows(csv_text: str) -> list[list[str]]:
    return list(csv.reader(io.StringIO(csv_text, newline="")))


def _finite(x: Any) -> bool:
    return isinstance(x, (int, float)) and not isinstance(x, bool) and math.isfinite(x)


def _close(a: Any, b: Any, rel: float = 1e-9, abs_tol: float = 1e-12) -> bool:
    """Numeric equality that treats None/null as equal only when both null."""
    if a is None or b is None:
        return a is None and b is None
    if isinstance(a, bool) or isinstance(b, bool):
        return a == b
    try:
        fa, fb = float(a), float(b)
    except (TypeError, ValueError):
        return a == b
    return (
        math.isfinite(fa)
        and math.isfinite(fb)
        and abs(fa - fb) <= max(abs_tol, rel * max(abs(fa), abs(fb)))
    )


def _stats(values: list[float]) -> dict:
    """min/median/p90/max/stdev/n; p90 uses the WAN driver's index convention."""
    if not values:
        return {"min": None, "median": None, "p90": None, "max": None, "stdev": None, "n": 0}
    s = sorted(values)
    n = len(s)
    return {
        "min": s[0],
        "median": statistics.median(s),
        "p90": s[max(0, int(round(0.9 * (n - 1))))],
        "max": s[-1],
        "stdev": statistics.stdev(s) if n > 1 else None,
        "n": n,
    }


def _rep_combined_tps(rec: dict, virtual_nodes: int, rounds: int) -> float | None:
    """Per-rep combined throughput, or None for non-ok/invalid reps."""
    if rec.get("status") != "ok":
        return None
    wall = rec.get("wall_seconds")
    if not _finite(wall) or wall <= 0:
        return None
    return (virtual_nodes * rounds) / wall


def _row_float(row: dict, key: str) -> float | None:
    raw = (row.get(key) or "").strip()
    if raw == "":
        return None
    try:
        return float(raw)
    except ValueError:
        return None


def _read_csv(path: Path) -> list[dict]:
    with path.open(encoding="utf-8", newline="") as fh:
        return list(csv.DictReader(fh))


def check_wan_evidence(art: Path) -> list[str]:
    """Cross-check wan_distributed_* report.json <-> rep-*.json <-> summary.csv.

    Report aggregates are recomputed from the per-rep records with the driver's
    formula (virtual_nodes*rounds/wall_seconds). summary.csv rows are compared
    field-by-field with the per-rep JSONs. The combined_tps column is enforced
    whenever it is populated (the #725 writer fix); it is skipped only while
    the whole column is still empty, so the pre-#725 snapshot does not fail.
    """
    problems: list[str] = []
    for rep_path in sorted(art.glob("wan_distributed_*/report.json")):
        d = rep_path.parent
        try:
            report = json.loads(rep_path.read_text(encoding="utf-8"))
        except Exception as e:  # noqa: BLE001
            problems.append(f"{rep_path.relative_to(_ROOT)}: invalid report.json: {e}")
            continue
        reps: list[dict] = []
        for p in sorted(d.glob("rep-*.json")):
            try:
                reps.append(json.loads(p.read_text(encoding="utf-8")))
            except Exception as e:  # noqa: BLE001
                problems.append(f"{p.relative_to(_ROOT)}: invalid per-rep JSON: {e}")
        if not reps:
            problems.append(
                f"{rep_path.relative_to(_ROOT)}: no per-rep rep-*.json next to report.json"
            )
            continue
        wl = report.get("workload") or {}
        vn, rounds = wl.get("virtual_nodes"), wl.get("rounds")
        if not _finite(vn) or not _finite(rounds):
            problems.append(f"{rep_path.relative_to(_ROOT)}: workload.virtual_nodes/rounds missing")
            continue
        vn_i, rounds_i = int(vn), int(rounds)
        vals = [t for r in reps if (t := _rep_combined_tps(r, vn_i, rounds_i)) is not None]
        expected = _stats(vals)
        stats = report.get("combined_throughput_nodes_per_second") or {}
        for k in ("min", "median", "p90", "max", "stdev", "n"):
            if not _close(stats.get(k), expected.get(k)):
                problems.append(
                    f"{rep_path.relative_to(_ROOT)}: combined_throughput.{k} "
                    f"{stats.get(k)!r} != recomputed from rep-*.json {expected.get(k)!r}"
                )
        if report.get("n_reps") != len(reps):
            problems.append(
                f"{rep_path.relative_to(_ROOT)}: n_reps={report.get('n_reps')} != {len(reps)} rep-*.json"
            )
        ok_n = sum(1 for r in reps if r.get("status") == "ok")
        if report.get("n_ok") != ok_n:
            problems.append(
                f"{rep_path.relative_to(_ROOT)}: n_ok={report.get('n_ok')} != {ok_n} ok reps"
            )

        summ = d / "summary.csv"
        if not summ.is_file():
            problems.append(f"{summ.relative_to(_ROOT)}: missing summary.csv")
            continue
        try:
            rows = _read_csv(summ)
        except Exception as e:  # noqa: BLE001
            problems.append(f"{summ.relative_to(_ROOT)}: unreadable summary.csv: {e}")
            continue
        if len(rows) != len(reps):
            problems.append(
                f"{summ.relative_to(_ROOT)}: {len(rows)} rows != {len(reps)} rep-*.json"
            )
        by_rep = {r.get("rep"): r for r in reps}
        populated = False
        for row in rows:
            try:
                idx = int(row.get("rep", ""))
            except ValueError:
                problems.append(f"{summ.relative_to(_ROOT)}: bad rep column {row.get('rep')!r}")
                continue
            rec = by_rep.get(idx)
            if rec is None:
                problems.append(
                    f"{summ.relative_to(_ROOT)}: row rep={idx} has no rep-{idx:02d}.json"
                )
                continue
            if (row.get("status") or "") != str(rec.get("status", "")):
                problems.append(
                    f"{summ.relative_to(_ROOT)}: row {idx} status {row.get('status')!r} != {rec.get('status')!r}"
                )
            for col in ("virtual_nodes", "rounds"):
                if _row_float(row, col) != float(rec.get(col)):
                    problems.append(f"{summ.relative_to(_ROOT)}: row {idx} {col} mismatch")
            if not _close(_row_float(row, "wall_seconds"), rec.get("wall_seconds")):
                problems.append(f"{summ.relative_to(_ROOT)}: row {idx} wall_seconds mismatch")
            expected_local = (rec.get("local") or {}).get("local_tps")
            expected_remote = (rec.get("remote") or {}).get("remote_tps")
            if not _close(_row_float(row, "local_tps"), expected_local):
                problems.append(f"{summ.relative_to(_ROOT)}: row {idx} local_tps mismatch")
            if not _close(_row_float(row, "remote_tps"), expected_remote):
                problems.append(f"{summ.relative_to(_ROOT)}: row {idx} remote_tps mismatch")
            combined = (row.get("combined_tps") or "").strip()
            calc = _rep_combined_tps(rec, vn_i, rounds_i)
            if combined != "":
                populated = True
                if not _close(float(combined), calc):
                    problems.append(
                        f"{summ.relative_to(_ROOT)}: row {idx} combined_tps {combined} != {calc}"
                    )
        if populated:
            for row in rows:
                try:
                    idx = int(row.get("rep", ""))
                except ValueError:
                    continue
                rec = by_rep.get(idx)
                if (
                    rec
                    and rec.get("status") == "ok"
                    and (row.get("combined_tps") or "").strip() == ""
                ):
                    problems.append(
                        f"{summ.relative_to(_ROOT)}: ok rep {idx} has empty combined_tps while other rows populate it"
                    )
    return problems


def _latency_stats(samples: list[float]) -> dict:
    """Recompute the orchestrator's latency block from samples_ms (3-dp rounded)."""
    xs = [float(x) for x in samples if _finite(x)]
    if not xs:
        return {
            "n": 0,
            "mean_ms": None,
            "ci95_ms": None,
            "min_ms": None,
            "max_ms": None,
            "samples_ms": [],
        }
    mean = sum(xs) / len(xs)
    ci = None
    if len(xs) > 1:
        ci = 1.96 * statistics.stdev(xs) / math.sqrt(len(xs))
    return {
        "n": len(xs),
        "mean_ms": round(mean, 3),
        "ci95_ms": round(ci, 3) if ci is not None else None,
        "min_ms": round(min(xs), 3),
        "max_ms": round(max(xs), 3),
        "samples_ms": [round(x, 3) for x in xs],
    }


def check_zk_netem_evidence(art: Path) -> list[str]:
    """Cross-check zk-netem summary.json against per-phase/*.json and run-meta.json."""
    d = art / "zk-netem-loss-partition"
    problems: list[str] = []
    summ_p = d / "summary.json"
    if not summ_p.is_file():
        return [f"{summ_p.relative_to(_ROOT)}: missing summary.json"]
    try:
        summary = json.loads(summ_p.read_text(encoding="utf-8"))
    except Exception as e:  # noqa: BLE001
        return [f"{summ_p.relative_to(_ROOT)}: invalid JSON: {e}"]
    conditions = {c.get("phase"): c for c in summary.get("conditions", []) if isinstance(c, dict)}
    per_phase: dict[str, dict] = {}
    for p in sorted((d / "per-phase").glob("*.json")):
        try:
            obj = json.loads(p.read_text(encoding="utf-8"))
        except Exception as e:  # noqa: BLE001
            problems.append(f"{p.relative_to(_ROOT)}: invalid JSON: {e}")
            continue
        if isinstance(obj, dict) and obj.get("phase"):
            per_phase[obj["phase"]] = obj
    if set(conditions) != set(per_phase):
        problems.append(
            f"{summ_p.relative_to(_ROOT)}: condition phases {sorted(conditions)} != per-phase {sorted(per_phase)}"
        )
    for phase, cond in conditions.items():
        obj = per_phase.get(phase)
        if obj is None:
            continue
        if obj != cond:
            problems.append(
                f"{d / 'per-phase' / (phase + '.json')} does not match summary.conditions[{phase}]"
            )
        lat = cond.get("latency") or {}
        recomputed = _latency_stats(lat.get("samples_ms") or [])
        for k in ("n", "mean_ms", "ci95_ms", "min_ms", "max_ms"):
            if not _close(lat.get(k), recomputed.get(k), abs_tol=0.002):
                problems.append(
                    f"{summ_p.relative_to(_ROOT)}: {phase}.latency.{k} {lat.get(k)!r} != recomputed {recomputed.get(k)!r}"
                )
    s = summary.get("summary") or {}
    base = conditions.get("lan_baseline") or {}
    if not _close(s.get("baseline_mean_ms"), (base.get("latency") or {}).get("mean_ms")):
        problems.append(
            f"{summ_p.relative_to(_ROOT)}: summary.summary.baseline_mean_ms != lan_baseline mean"
        )
    expected_loss = []
    for name in ("loss_1pct", "loss_5pct", "loss_50pct"):
        c = conditions.get(name)
        if not c:
            continue
        expected_loss.append(
            {
                "phase": c["phase"],
                "loss_pct": c.get("loss_pct"),
                "accepted": (c.get("completeness") or {}).get("accepted"),
                "total": (c.get("completeness") or {}).get("total"),
                "mean_ms": (c.get("latency") or {}).get("mean_ms"),
                "ci95_ms": (c.get("latency") or {}).get("ci95_ms"),
                "all_rejected": (c.get("fail_closed") or {}).get("all_rejected"),
                "no_false_accepts": (c.get("fail_closed") or {}).get("no_false_accepts"),
                "verdict": c.get("verdict"),
            }
        )
    if s.get("loss_conditions") != expected_loss:
        problems.append(
            f"{summ_p.relative_to(_ROOT)}: summary.summary.loss_conditions != recomposed from conditions"
        )
    part = conditions.get("partition_100pct_egress")
    if part is not None:
        exp_part = {
            "phase": part["phase"],
            "accepted": (part.get("completeness") or {}).get("accepted"),
            "total": (part.get("completeness") or {}).get("total"),
            "timeouts": (part.get("completeness") or {}).get("timeouts"),
            "no_false_accepts": (part.get("fail_closed") or {}).get("no_false_accepts"),
            "fail_closed_pass": (part.get("fail_closed") or {}).get("pass"),
            "verdict": part.get("verdict"),
        }
        got = {k: (s.get("partition") or {}).get(k) for k in exp_part}
        if got != exp_part:
            problems.append(
                f"{summ_p.relative_to(_ROOT)}: summary.summary.partition != recomposed from partition phase"
            )
    overall = (
        "fail"
        if any(not c.get("passed") for c in conditions.values())
        else (
            "incomplete"
            if any(c.get("verdict") == "INCOMPLETE_EVIDENCE" for c in conditions.values())
            else "pass"
        )
    )
    if s.get("overall") != overall:
        problems.append(
            f"{summ_p.relative_to(_ROOT)}: summary.summary.overall {s.get('overall')!r} != {overall!r}"
        )
    meta_p = d / "run-meta.json"
    if meta_p.is_file():
        try:
            meta = json.loads(meta_p.read_text(encoding="utf-8"))
        except Exception as e:  # noqa: BLE001
            problems.append(f"{meta_p.relative_to(_ROOT)}: invalid JSON: {e}")
            meta = {}
        if (meta.get("environment") or {}).get("conditions") != (
            summary.get("environment") or {}
        ).get("conditions"):
            problems.append(
                f"{summ_p.relative_to(_ROOT)}: run-meta environment.conditions != summary.environment.conditions"
            )
    return problems


def _group_runs(runs: list[dict]) -> dict[str, list[dict]]:
    groups: dict[str, list[dict]] = {}
    for r in runs:
        if not isinstance(r, dict):
            continue
        groups.setdefault(f"{r.get('defense')}/{r.get('attack')}", []).append(r)
    return groups


def _adaptive_core(rs: list[dict]) -> dict:
    """Recompute per-(defense,attack) aggregates from per-seed runs."""
    finals = [float(r["final_accuracy"]) for r in rs if _finite(r.get("final_accuracy"))]
    bests = [float(r["best_accuracy"]) for r in rs if _finite(r.get("best_accuracy"))]
    return {
        "final_mean": sum(finals) / len(finals) if finals else None,
        # Drivers use numpy.std (population, ddof=0), not sample stdev.
        "final_std": statistics.pstdev(finals) if len(finals) > 1 else 0.0,
        "best_mean": sum(bests) / len(bests) if bests else None,
        "n_seeds": len(rs),
        "final_per_seed": finals,
    }


def _check_adaptive_csv(
    csv_path: Path, json_path: Path, fields: list[str], alpha: bool = False, tol: float = 5e-4
) -> list[str]:
    """Compare a driver CSV summary to its JSON summary/rows (CSV rounds to 4dp)."""
    if not csv_path.is_file() or not json_path.is_file():
        return []
    try:
        rows = _read_csv(csv_path)
        d = json.loads(json_path.read_text(encoding="utf-8"))
    except Exception as e:  # noqa: BLE001
        return [f"{csv_path.relative_to(_ROOT)}/{json_path.name}: {e}"]
    if alpha:
        by_key = {}
        for r in d.get("rows") or []:
            if "alpha" in r:
                by_key[(f"{float(r['alpha']):g}", r.get("defense"), r.get("attack"))] = r
    else:
        by_key = {}
        for key, v in (d.get("summary") or {}).items():
            if isinstance(v, dict) and "/" in key:
                dep, att = key.split("/", 1)
                by_key[(dep, att)] = v
    problems: list[str] = []
    if len(rows) != len(by_key):
        problems.append(
            f"{csv_path.relative_to(_ROOT)}: {len(rows)} rows != {len(by_key)} JSON entries"
        )
    for row in rows:
        if alpha:
            try:
                k = (f"{float(row['alpha']):g}", row.get("defense"), row.get("attack"))
            except (KeyError, ValueError):
                problems.append(f"{csv_path.relative_to(_ROOT)}: bad alpha row {row!r}")
                continue
        else:
            k = (row.get("defense"), row.get("attack"))
        exp = by_key.get(k)
        if exp is None:
            problems.append(f"{csv_path.relative_to(_ROOT)}: row {k!r} not in JSON summary/rows")
            continue
        for f in fields:
            if not _close(_row_float(row, f), exp.get(f), abs_tol=tol):
                problems.append(f"{csv_path.relative_to(_ROOT)}: row {k} {f} mismatch")
    return problems


def check_adaptive_evidence(art: Path) -> list[str]:
    """Cross-check adaptive report/summary/runs and variant JSON/CSV evidence."""
    problems: list[str] = []
    # report.json (with per-seed runs) + summary.csv pairs.
    for rep_path in sorted(art.glob("*/*report.json")):
        # Adaptive drivers write <name>_report.json / <name>_summary.csv;
        # WAN/full_suite write plain summary.csv next to report.json.
        csv_path = rep_path.with_name(rep_path.name.replace("_report.json", "_summary.csv"))
        if not csv_path.is_file():
            csv_path = rep_path.with_name("summary.csv")
        if not csv_path.is_file():
            continue
        try:
            report = json.loads(rep_path.read_text(encoding="utf-8"))
        except Exception:  # noqa: BLE001
            continue
        runs = report.get("runs")
        summary = report.get("summary")
        if not isinstance(runs, list) or not isinstance(summary, dict):
            continue  # not a per-seed adaptive report (e.g. WAN/full_suite)
        groups = _group_runs(runs)
        for key, exp in summary.items():
            rs = groups.get(key)
            if rs is None:
                problems.append(
                    f"{rep_path.relative_to(_ROOT)}: summary key {key!r} not present in runs"
                )
                continue
            calc = _adaptive_core(rs)
            for k in ("final_mean", "best_mean", "n_seeds"):
                if not _close(exp.get(k), calc.get(k), rel=1e-12, abs_tol=1e-12):
                    problems.append(
                        f"{rep_path.relative_to(_ROOT)}: summary[{key}].{k} {exp.get(k)!r} != runs {calc.get(k)!r}"
                    )
            if "final_std" in exp and "final_std" in calc:
                if not _close(exp["final_std"], calc["final_std"], abs_tol=1e-12):
                    problems.append(
                        f"{rep_path.relative_to(_ROOT)}: summary[{key}].final_std {exp['final_std']!r} != runs {calc['final_std']!r}"
                    )
            if "final_per_seed" in exp and exp["final_per_seed"] != calc["final_per_seed"]:
                problems.append(
                    f"{rep_path.relative_to(_ROOT)}: summary[{key}].final_per_seed != runs"
                )
        try:
            rows = _read_csv(csv_path)
        except Exception as e:  # noqa: BLE001
            problems.append(f"{csv_path.relative_to(_ROOT)}: unreadable: {e}")
            continue
        if len(rows) != len(summary):
            problems.append(
                f"{csv_path.relative_to(_ROOT)}: {len(rows)} rows != {len(summary)} summary keys"
            )
        for row in rows:
            key = f"{row.get('defense')}/{row.get('attack')}"
            exp = summary.get(key)
            if exp is None:
                problems.append(f"{csv_path.relative_to(_ROOT)}: row {key!r} not in report summary")
                continue
            for k in ("final_mean", "best_mean"):
                if not _close(_row_float(row, k), exp.get(k), abs_tol=5e-4):
                    problems.append(f"{csv_path.relative_to(_ROOT)}: row {key} {k} mismatch")
            if _row_float(row, "n_seeds") != float(exp.get("n_seeds")):
                problems.append(f"{csv_path.relative_to(_ROOT)}: row {key} n_seeds mismatch")

    # JSON-only variant reports (no summary.csv): validate summary vs runs.
    for name in ("adaptive_variants.json", "hierarchical_vs_flat.json"):
        p = art / "adaptive_noniid" / name
        if not p.is_file():
            continue
        try:
            d = json.loads(p.read_text(encoding="utf-8"))
        except Exception as e:  # noqa: BLE001
            problems.append(f"{p.relative_to(_ROOT)}: invalid JSON: {e}")
            continue
        runs, summary = d.get("runs"), d.get("summary")
        if not isinstance(runs, list) or not isinstance(summary, dict):
            continue
        groups = _group_runs(runs)
        for key, exp in summary.items():
            rs = groups.get(key)
            if rs is None:
                problems.append(f"{p.relative_to(_ROOT)}: summary key {key!r} not present in runs")
                continue
            calc = _adaptive_core(rs)
            for k in ("final_mean", "final_std", "best_mean", "n_seeds"):
                if not _close(exp.get(k), calc.get(k), abs_tol=1e-12):
                    problems.append(
                        f"{p.relative_to(_ROOT)}: summary[{key}].{k} {exp.get(k)!r} != runs {calc.get(k)!r}"
                    )
            if "final_per_seed" in exp and exp["final_per_seed"] != calc["final_per_seed"]:
                problems.append(f"{p.relative_to(_ROOT)}: summary[{key}].final_per_seed != runs")

    # alpha_sweep.json rows are per-(alpha,defense,attack) summaries.
    alpha_p = art / "adaptive_noniid" / "alpha_sweep.json"
    if alpha_p.is_file():
        try:
            alpha = json.loads(alpha_p.read_text(encoding="utf-8"))
        except Exception as e:  # noqa: BLE001
            problems.append(f"{alpha_p.relative_to(_ROOT)}: invalid JSON: {e}")
            alpha = {}
        for i, row in enumerate(alpha.get("rows") or []):
            perms = row.get("final_per_seed")
            if not isinstance(perms, list) or not perms:
                continue
            finals = [float(x) for x in perms if _finite(x)]
            calc = {
                "final_mean": sum(finals) / len(finals) if finals else None,
                "final_std": statistics.pstdev(finals) if len(finals) > 1 else 0.0,
                "n_seeds": len(finals),
            }
            for k in ("final_mean", "final_std", "n_seeds"):
                if not _close(row.get(k), calc.get(k), abs_tol=1e-12):
                    problems.append(
                        f"{alpha_p.relative_to(_ROOT)}: rows[{i}].{k} {row.get(k)!r} != final_per_seed {calc.get(k)!r}"
                    )

    # CSVs paired with the variant JSONs (4dp rounded).
    problems += _check_adaptive_csv(
        art / "adaptive_noniid" / "adaptive_variants.csv",
        art / "adaptive_noniid" / "adaptive_variants.json",
        ["final_mean", "final_std", "best_mean", "n_seeds"],
    )
    problems += _check_adaptive_csv(
        art / "adaptive_noniid" / "hierarchical_vs_flat.csv",
        art / "adaptive_noniid" / "hierarchical_vs_flat.json",
        ["final_mean", "final_std", "best_mean", "n_seeds"],
    )
    problems += _check_adaptive_csv(
        art / "adaptive_noniid" / "alpha_sweep.csv",
        art / "adaptive_noniid" / "alpha_sweep.json",
        ["final_mean", "final_std", "best_mean", "n_seeds"],
        alpha=True,
    )
    return problems


def check_evidence(art: Path | None = None, fix: bool = False) -> list[str]:
    """Run all evidence checks; returns human-readable problems (empty == OK)."""
    global _ROOT
    root = art or ART
    _ROOT = root
    files = _json_files(root)
    return (
        check_strict_json(files)
        + check_host_hygiene(_all_files(root))
        + check_single_source(fix, root)
        + check_wan_evidence(root)
        + check_zk_netem_evidence(root)
        + check_adaptive_evidence(root)
    )


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument(
        "--fix", action="store_true", help="regenerate divergent summary.csv from report.json"
    )
    args = ap.parse_args(argv)

    problems = check_evidence(ART, args.fix)
    if problems:
        print("Benchmark evidence check FAILED (#701/#717):", file=sys.stderr)
        for p in problems:
            print(f"  - {p}", file=sys.stderr)
        return 1
    print(
        f"Benchmark evidence check OK: {len(_json_files(ART))} JSON strict, "
        f"{len(_all_files(ART))} files host-clean; "
        f"{len(_summary_pairs(ART))} full_suite summary.csv generated from report.json; "
        "WAN per-rep/report/summary, zk-netem summary/per-phase, and adaptive "
        "runs/summary cross-checked"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
