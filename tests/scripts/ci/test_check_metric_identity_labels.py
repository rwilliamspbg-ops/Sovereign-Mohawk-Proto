#!/usr/bin/env python3
"""Regression tests for the metric identity-label gate (AG-06).

Plain stdlib script (this repo has no pytest). Each case builds a temporary
fixture and runs the real gate as a subprocess, so the tests exercise the actual
CLI and exit codes rather than a reimplementation.

Cases:
  a. real repository -> passes
  b. real metrics.go, parsed as JSON -> exactly the eight intentional identity
     labels are present and none is unlisted
  c. an identity-shaped label absent from the allowlist -> exit 1
  d. an identity-shaped label present in the allowlist -> passes
  e. non-identity labels -> pass even with a minimal allowlist
  f. an allowlisted label removed from the document -> exit 1
  g. a missing allowlist document -> exit 1
  h. --json names the unlisted label and sets ok=false
"""

from __future__ import annotations

import json
import subprocess
import sys
import tempfile
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
SCRIPT = REPO_ROOT / "scripts" / "ci" / "check_metric_identity_labels.py"

# The eight identity labels the allowlist is expected to cover.
EXPECTED_IDENTITY_LABELS = {
    "node",
    "task",
    "endpoint",
    "policy",
    "scope",
    "scenario",
    "tier",
    "verifier",
}


def run_gate(*args: str) -> tuple[int, str]:
    proc = subprocess.run(
        [sys.executable, str(SCRIPT), *args],
        capture_output=True,
        text=True,
        cwd=REPO_ROOT,
    )
    return proc.returncode, proc.stdout + proc.stderr


def metrics_fixture(tmp: Path, label_sets: list[list[str]]) -> Path:
    tmp.mkdir(parents=True, exist_ok=True)
    path = tmp / "metrics.go"
    lines = ["package metrics", "", "var ("]
    for index, labels in enumerate(label_sets):
        rendered = ", ".join(f'"{name}"' for name in labels)
        lines.append(
            f"\tvec{index} = prometheus.NewCounterVec("
            f"prometheus.CounterOpts{{}}, []string{{{rendered}}})"
        )
    lines.append(")")
    path.write_text("\n".join(lines) + "\n", encoding="utf-8")
    return path


def allowlist_fixture(tmp: Path, labels: list[str]) -> Path:
    tmp.mkdir(parents=True, exist_ok=True)
    path = tmp / "allowlist.md"
    lines = ["# Allowlist", "", "| Label | Scope note |", "|---|---|"]
    for name in labels:
        lines.append(f"| `{name}` | fixture scope note for {name} |")
    path.write_text("\n".join(lines) + "\n", encoding="utf-8")
    return path


def check(condition: bool, message: str) -> None:
    if not condition:
        raise SystemExit(f"FAIL: {message}")
    print(f"  ok: {message}")


def test_real_repository_passes() -> None:
    rc, out = run_gate()
    if rc != 0:
        print(out)
    check(rc == 0, f"real repository passes (rc={rc})")
    check("check passed" in out, "success summary emitted")


def test_real_metrics_identity_set_is_allowlisted() -> None:
    rc, out = run_gate("--json")
    check(rc == 0, f"real repository passes under --json (rc={rc})")
    data, _ = json.JSONDecoder().raw_decode(out)
    check(data["ok"] is True, "json ok is true")
    check(
        set(data["identity_labels"]) == EXPECTED_IDENTITY_LABELS,
        f"identity labels are exactly {sorted(EXPECTED_IDENTITY_LABELS)}",
    )
    check(data["unlisted_identity_labels"] == [], "no unlisted identity labels")


def test_unlisted_identity_label_fails(tmp: Path) -> None:
    metrics = metrics_fixture(tmp / "c", [["result", "client_id"]])
    allowlist = allowlist_fixture(tmp / "c", ["node", "task"])
    rc, out = run_gate("--metrics", str(metrics), "--allowlist", str(allowlist))
    check(rc == 1, "an unlisted identity label is rejected (rc=1)")
    check("client_id" in out, "the offending label is named")
    check("not allowlisted" in out, "the failure explains the missing allowlist entry")


def test_allowlisted_identity_label_passes(tmp: Path) -> None:
    metrics = metrics_fixture(tmp / "d", [["result", "node", "tier"]])
    allowlist = allowlist_fixture(tmp / "d", ["node", "tier"])
    rc, out = run_gate("--metrics", str(metrics), "--allowlist", str(allowlist))
    check(rc == 0, f"allowlisted identity labels pass (rc={rc})")
    check("check passed" in out, "success summary emitted")


def test_non_identity_labels_pass(tmp: Path) -> None:
    metrics = metrics_fixture(tmp / "e", [["result", "phase", "backend", "scheme", "node"]])
    allowlist = allowlist_fixture(tmp / "e", ["node"])
    rc, out = run_gate("--metrics", str(metrics), "--allowlist", str(allowlist))
    check(rc == 0, f"coarse-class labels do not trip the gate (rc={rc})")


def test_identity_label_missing_from_allowlist_fails(tmp: Path) -> None:
    metrics = metrics_fixture(tmp / "f", [["node"]])
    allowlist = allowlist_fixture(tmp / "f", ["task"])
    rc, out = run_gate("--metrics", str(metrics), "--allowlist", str(allowlist))
    check(rc == 1, "an identity label dropped from the allowlist is rejected (rc=1)")
    check("'node'" in out, "the dropped label is named")


def test_missing_allowlist_document_fails(tmp: Path) -> None:
    metrics = metrics_fixture(tmp / "g", [["node"]])
    missing = tmp / "g" / "does-not-exist.md"
    rc, out = run_gate("--metrics", str(metrics), "--allowlist", str(missing))
    check(rc == 1, "a missing allowlist document is rejected (rc=1)")
    check("missing allowlist document" in out, "the failure names the missing document")


def test_json_report_names_unlisted_label(tmp: Path) -> None:
    metrics = metrics_fixture(tmp / "h", [["result", "user_id"]])
    allowlist = allowlist_fixture(tmp / "h", ["node"])
    rc, out = run_gate("--metrics", str(metrics), "--allowlist", str(allowlist), "--json")
    check(rc == 1, "an unlisted identity label under --json is rejected (rc=1)")
    data, _ = json.JSONDecoder().raw_decode(out)
    check(data["ok"] is False, "json ok is false")
    check(data["unlisted_identity_labels"] == ["user_id"], "json names the unlisted label")


def main() -> int:
    print("metric identity label gate tests")
    with tempfile.TemporaryDirectory() as tmp:
        tmp_path = Path(tmp)
        test_real_repository_passes()
        test_real_metrics_identity_set_is_allowlisted()
        test_unlisted_identity_label_fails(tmp_path / "c")
        test_allowlisted_identity_label_passes(tmp_path / "d")
        test_non_identity_labels_pass(tmp_path / "e")
        test_identity_label_missing_from_allowlist_fails(tmp_path / "f")
        test_missing_allowlist_document_fails(tmp_path / "g")
        test_json_report_names_unlisted_label(tmp_path / "h")
    print("metric identity label gate tests passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
