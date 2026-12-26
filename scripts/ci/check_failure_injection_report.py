#!/usr/bin/env python3
"""Check the failure-injection latency validation report against chaos summaries.

The report must name exactly one threshold per scenario and one artifact per
scenario, and every artifact must exist. This is a consistency check, not a
re-run: the historical capture remains dated and labeled.
"""
from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

EXPECTED_SCENARIOS = {
    "grafana": ("chaos-reports/grafana-summary.json", 120),
    "orchestrator": ("chaos-reports/orchestrator-summary.json", 120),
    "prometheus": ("chaos-reports/prometheus-summary.json", 120),
    "tpm-metrics": ("chaos-reports/tpm-metrics-summary.json", 90),
}


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--repo-root", default=".")
    args = parser.parse_args()
    root = Path(args.repo_root).resolve()
    report_path = root / "results/go-live/evidence/failure_injection_latency_validation_2026-03-28.json"
    failures: list[str] = []
    if not report_path.exists():
        failures.append(f"missing report: {report_path}")
        print("\n".join(failures))
        return 1
    try:
        report = json.loads(report_path.read_text(encoding="utf-8"))
    except json.JSONDecodeError as exc:
        print(f"invalid JSON: {exc}")
        return 1

    scenarios = report.get("scenarios")
    if not isinstance(scenarios, list):
        print("report has no scenarios list")
        return 1
    by_name = {}
    for item in scenarios:
        name = item.get("scenario")
        if name in by_name:
            failures.append(f"duplicate scenario: {name}")
        by_name[name] = item
    if set(by_name) != set(EXPECTED_SCENARIOS):
        failures.append(
            "scenario set mismatch: "
            f"{sorted(by_name)} != {sorted(EXPECTED_SCENARIOS)}"
        )
    for name, (artifact, threshold) in EXPECTED_SCENARIOS.items():
        item = by_name.get(name)
        if item is None:
            continue
        if item.get("threshold_seconds") != threshold:
            failures.append(
                f"{name}: threshold_seconds={item.get('threshold_seconds')!r} "
                f"!= expected {threshold}"
            )
        if item.get("artifact") != artifact:
            failures.append(
                f"{name}: artifact={item.get('artifact')!r} != expected {artifact!r}"
            )
        if not (root / artifact).exists():
            failures.append(f"{name}: missing artifact {artifact}")
        if item.get("latency_seconds") is None:
            failures.append(f"{name}: missing latency_seconds")
    if failures:
        print("FAIL")
        for failure in failures:
            print(f"- {failure}")
        return 1
    print(f"PASS: {len(scenarios)} scenarios, one threshold/artifact each; report remains a dated historical capture.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())