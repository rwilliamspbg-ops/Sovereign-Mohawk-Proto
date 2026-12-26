#!/usr/bin/env python3
"""Fail when internal/metrics/metrics.go declares an unlisted identity label.

AG-06 exists because a handful of Mohawk metric label names intentionally carry
per-entity identity (``node``, ``task``, ``endpoint``, ``policy``, ``scope``,
``scenario``, ``tier``, ``verifier``). They are not secret material, but each one
makes series cardinality grow with the number of entities. That makes them a
deliberate decision, not an accident, so they are allowlisted -- with a one-line
scope note each -- in ``docs/OBSERVABILITY_IDENTITY_LABELS.md``.

This gate scans the label names declared in ``internal/metrics/metrics.go`` and
fails when an *identity-shaped* label is present but absent from the allowlist.
Identity-shaped means: a node/task/client/user identity, an
endpoint/policy/scope/scenario/tier/verifier selector, or an explicit ``*_id``.
A label that does not need per-entity identity must be replaced with a coarse
class (``result``, ``backend``, ``scheme``, ...) rather than added to the
allowlist, which is why the allowlist lives in a reviewed document rather than in
this script.

The allowlist is read from the document, so the two cannot silently drift: adding
a label means adding a visible, reviewable row to
``docs/OBSERVABILITY_IDENTITY_LABELS.md``.

Usage:
    python3 scripts/ci/check_metric_identity_labels.py
    python3 scripts/ci/check_metric_identity_labels.py --repo-root . --json --quiet

Options:
    --repo-root DIR   repository root (default: the checkout containing this script)
    --metrics PATH    Go metrics file to scan (default: internal/metrics/metrics.go)
    --allowlist PATH  allowlist document (default: docs/OBSERVABILITY_IDENTITY_LABELS.md)
    --json            emit a machine-readable JSON report on stdout
    --quiet           suppress the success summary (failures still print)

Exit status: 0 when every identity-shaped label is allowlisted, 1 on any
unlisted identity label, a missing input file, or an empty allowlist.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import sys
from pathlib import Path

DEFAULT_METRICS = Path("internal/metrics/metrics.go")
DEFAULT_ALLOWLIST = Path("docs/OBSERVABILITY_IDENTITY_LABELS.md")
SCRIPT_ROOT = Path(__file__).resolve().parents[2]

# Prometheus label names in metrics.go are declared as ``[]string{"a", "b"}``
# immediately after the metric options; buckets use ``[]float64``, so this is the
# only string-slice shape in the file.
LABEL_SLICE_RE = re.compile(r"\[\]string\s*\{(?P<body>[^}]*)\}")
QUOTED_NAME_RE = re.compile(r"\"([^\"]+)\"")

# A row in the allowlist table: a backticked label name in the first cell.
ALLOWLIST_ROW_RE = re.compile(r"^\s*\|\s*`([a-z][a-z0-9_]*)`\s*\|")

# Names that denote a specific entity rather than a coarse class. An identity
# label that is present but not in the allowlist is a failure.
IDENTITY_TOKENS = frozenset(
    {
        "node",
        "task",
        "client",
        "client_id",
        "user",
        "user_id",
        "account",
        "tenant",
        "peer",
        "host",
        "subject",
        "principal",
        "actor",
        "endpoint",
        "policy",
        "scope",
        "scenario",
        "tier",
        "verifier",
        "shard",
    }
)


def is_identity_shaped(name: str) -> bool:
    """Return True when a label name denotes a specific entity."""
    normalized = name.strip().lower()
    if not normalized:
        return False
    if normalized in IDENTITY_TOKENS:
        return True
    return normalized == "id" or normalized.endswith("_id")


def extract_label_names(metrics_text: str) -> list[str]:
    """Return the sorted, de-duplicated label names declared in a metrics file."""
    names: set[str] = set()
    for match in LABEL_SLICE_RE.finditer(metrics_text):
        names.update(QUOTED_NAME_RE.findall(match.group("body")))
    return sorted(names)


def extract_allowlist(allowlist_text: str) -> list[str]:
    """Return the sorted, de-duplicated label names from the allowlist table."""
    names: set[str] = set()
    for line in allowlist_text.splitlines():
        match = ALLOWLIST_ROW_RE.match(line)
        if match is not None:
            names.add(match.group(1))
    return sorted(names)


def _emit_json(payload: dict[str, object]) -> None:
    try:
        print(json.dumps(payload, indent=2))
    except BrokenPipeError:
        devnull = os.open(os.devnull, os.O_WRONLY)
        os.dup2(devnull, sys.stdout.fileno())
        raise SystemExit(0)


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        description="Fail when metrics.go declares an unlisted identity label.",
    )
    parser.add_argument(
        "--repo-root",
        type=Path,
        default=None,
        help="repository root (default: checkout containing this script)",
    )
    parser.add_argument(
        "--metrics", type=Path, default=DEFAULT_METRICS, help="Go metrics file to scan"
    )
    parser.add_argument(
        "--allowlist", type=Path, default=DEFAULT_ALLOWLIST, help="allowlist document"
    )
    parser.add_argument(
        "--json", action="store_true", help="emit a machine-readable JSON report on stdout"
    )
    parser.add_argument("--quiet", action="store_true", help="suppress the success summary")
    return parser


def main(argv: list[str] | None = None) -> int:
    args = build_parser().parse_args(argv)

    repo_root = (args.repo_root or SCRIPT_ROOT).resolve()
    metrics_path = (
        args.metrics if args.metrics.is_absolute() else repo_root / args.metrics
    ).resolve()
    allowlist_path = (
        args.allowlist if args.allowlist.is_absolute() else repo_root / args.allowlist
    ).resolve()

    failures: list[str] = []

    metrics_text = metrics_path.read_text(encoding="utf-8") if metrics_path.is_file() else None
    allowlist_text = (
        allowlist_path.read_text(encoding="utf-8") if allowlist_path.is_file() else None
    )

    if metrics_text is None:
        failures.append(f"missing metrics file: {metrics_path}")
    if allowlist_text is None:
        failures.append(f"missing allowlist document: {allowlist_path}")

    label_names = extract_label_names(metrics_text) if metrics_text is not None else []
    allowlisted = extract_allowlist(allowlist_text) if allowlist_text is not None else []
    if allowlist_text is not None and not allowlisted:
        failures.append(
            f"allowlist document {allowlist_path} lists no labels; "
            "the table rows must be `| `label` | scope note |`"
        )

    identity_labels = [name for name in label_names if is_identity_shaped(name)]
    unlisted = [name for name in identity_labels if name not in allowlisted]
    for name in unlisted:
        failures.append(
            f"identity-shaped label {name!r} is declared in {metrics_path.name} but is not "
            f"allowlisted in {allowlist_path.name}; replace it with a coarse class or add a "
            "reviewed row with a scope note"
        )

    payload = {
        "ok": not failures,
        "metrics_file": str(metrics_path),
        "allowlist_file": str(allowlist_path),
        "label_names": label_names,
        "allowlisted_labels": allowlisted,
        "identity_labels": identity_labels,
        "unlisted_identity_labels": unlisted,
        "failures": failures,
    }

    if args.json:
        _emit_json(payload)
    elif failures:
        print("metric identity label check FAILED", file=sys.stderr)
        for failure in failures:
            print(f"  - {failure}", file=sys.stderr)
    elif not args.quiet:
        print(
            f"metric identity label check passed: {len(identity_labels)} identity-shaped "
            f"label(s) {', '.join(identity_labels) or '(none)'} all allowlisted in "
            f"{allowlist_path.name}"
        )

    return 1 if failures else 0


if __name__ == "__main__":
    raise SystemExit(main())
