#!/usr/bin/env python3
"""Provenance gate for audited documents and completion reports.

Three stale-evidence failures are prevented here:

1. An audit document that names a commit it never audited, or a commit that is
   not an ancestor of the tree it claims to describe. The document must carry a
   ``Tree audited:`` line with a full 40-hex commit sha. That sha must exist as
   a commit and be an ancestor of HEAD. A short sha is rejected on purpose:
   abbreviated shas are ambiguous across clones and can silently resolve to a
   different object, which is exactly the drift this gate exists to catch.

2. A document that describes itself as uncommitted while it is tracked in git.
   That self-description is a defect: it invites readers to treat an unreviewed
   file as the record. It is tolerated only when the file also carries a
   ``Committed:`` marker with a full 40-hex sha, i.e. it records the commit it
   lives at. If that marker names a sha that is not a commit, it is still a
   violation.

3. A document that names a commit older than HEAD without declaring itself a
   historical checkpoint. A snapshot may be older than HEAD only when the
   document says so explicitly (for example "nothing in it should be read as
   current"); otherwise the gate fails, because a silently stale audit is the
   defect this gate exists to prevent. ``--require-head`` rejects even a
   declared historical checkpoint.

The Lean completion report is a 2026-04-19 snapshot from a different tree. It
must carry a clearly delimited ``SUPERSEDED`` banner so no reader can cite it as
current; a report without the banner fails.

Usage:
    python3 scripts/ci/check_doc_provenance.py
    python3 scripts/ci/check_doc_provenance.py --repo-root . --json --quiet

Options:
    --repo-root DIR   repository root (default: the checkout containing this script)
    --doc PATH        audit document (default: docs/FORMAL_VERIFICATION_GAP_AUDIT_AND_ROADMAP.md)
    --report PATH     completion report (default: proofs/test-results/lean_formalization_completion_report.txt)
    --json            emit a machine-readable JSON report on stdout
    --quiet           suppress the human-readable success summary (failures still print)
    --require-head    strict mode: the audited sha must equal HEAD, not merely be an ancestor

Exit status: 0 when every check passes, 1 on any violation, missing input file,
or unavailable git. A partial pass is never reported as success.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
from pathlib import Path

DEFAULT_DOC = Path("docs/FORMAL_VERIFICATION_GAP_AUDIT_AND_ROADMAP.md")
DEFAULT_REPORT = Path("proofs/test-results/lean_formalization_completion_report.txt")
SCRIPT_ROOT = Path(__file__).resolve().parents[2]

# "**Tree audited:** `main` @ `<sha>` ..." -- the sha is the first full 40-hex
# token on the line; anything shorter is a separate, harder failure.
TREE_AUDITED_RE = re.compile(r"^\s*\**\s*Tree audited:\s*(.+?)\s*$", re.IGNORECASE | re.MULTILINE)
FULL_SHA_RE = re.compile(r"\b[0-9a-f]{40}\b")
SHORT_SHA_RE = re.compile(r"\b[0-9a-f]{7,39}\b")

# "is not committed", "has not been committed", "not yet committed".
NOT_COMMITTED_RE = re.compile(r"\bnot\s+(?:yet\s+)?(?:been\s+)?committed\b", re.IGNORECASE)

# "**Committed:** `<sha>` (recorded ...)" -- the escape hatch for a tracked file
# that still self-describes as uncommitted.
COMMITTED_MARKER_RE = re.compile(
    r"^\s*\**\s*committed:\s*\**\s*`?([0-9a-f]{40})`?",
    re.IGNORECASE | re.MULTILINE,
)

# Phrases that mark a snapshot as historical rather than current. An audited
# commit older than HEAD is tolerated only when the document carries one of
# these; without one, the stale sha is an undeclared stale audit and fails.
HISTORICAL_DECLARATION_RE = re.compile(
    r"(?:"
    r"nothing in it should be read as current"
    r"|should not be read as current"
    r"|not a current audit"
    r"|is not current"
    r"|are not current"
    r"|historical checkpoint"
    r"|historical record"
    r"|historical records"
    r"|superseded"
    r")",
    re.IGNORECASE,
)

# A banner line: "SUPERSEDED — 2026-12-17", possibly delimited by "=", "-", or a
# markdown "#" prefix. Requiring the token at line start avoids matching prose
# such as "this section was superseded by a later audit".
SUPERSEDED_BANNER_RE = re.compile(
    r"^\s*(?:(?:#|=+|-+)\s*)?SUPERSEDED\b",
    re.IGNORECASE | re.MULTILINE,
)


def _git(repo_root: Path, *args: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        ["git", "-C", str(repo_root), *args],
        capture_output=True,
        text=True,
        check=False,
    )


def _git_ok(repo_root: Path, *args: str) -> tuple[bool, str]:
    proc = _git(repo_root, *args)
    detail = (proc.stdout or proc.stderr).strip()
    return proc.returncode == 0, detail


def _record(
    checks: list[dict[str, object]],
    failures: list[str],
    check_id: str,
    ok: bool,
    detail: str,
) -> None:
    checks.append({"id": check_id, "ok": ok, "detail": detail})
    if not ok:
        failures.append(f"{check_id}: {detail}")


def _line_of(text: str, offset: int) -> int:
    return text.count("\n", 0, offset) + 1


def resolve_audited_sha(text: str) -> tuple[str | None, int | None, str | None]:
    """Return (sha, line, problem) for the document's ``Tree audited:`` line."""
    match = TREE_AUDITED_RE.search(text)
    if match is None:
        return None, None, "no line starting with 'Tree audited:'"
    line_no = _line_of(text, match.start())
    payload = match.group(1)
    full = FULL_SHA_RE.search(payload)
    if full is not None:
        return full.group(0), line_no, None
    short = SHORT_SHA_RE.search(payload)
    if short is not None:
        return (
            None,
            line_no,
            (
                f"short sha {short.group(0)} on the 'Tree audited:' line; a full 40-hex "
                "commit sha is required (abbreviated shas can resolve to a different object)"
            ),
        )
    return None, line_no, "no commit sha found on the 'Tree audited:' line"


def check_head(repo_root: Path, checks: list[dict[str, object]], failures: list[str]) -> str | None:
    ok, detail = _git_ok(repo_root, "rev-parse", "--is-inside-work-tree")
    if not ok:
        _record(
            checks, failures, "git-repo", False, f"{repo_root} is not a git working tree ({detail})"
        )
        return None
    ok, head = _git_ok(repo_root, "rev-parse", "HEAD")
    if not ok:
        _record(checks, failures, "git-head", False, f"could not resolve HEAD ({detail})")
        return None
    _record(checks, failures, "git-head", True, f"HEAD is {head}")
    return head


def check_audited_sha(
    repo_root: Path,
    sha: str,
    line_no: int,
    require_head: bool,
    head: str | None,
    checks: list[dict[str, object]],
    failures: list[str],
) -> int | None:
    ok, detail = _git_ok(repo_root, "cat-file", "-e", f"{sha}^{{commit}}")
    if not ok:
        _record(
            checks,
            failures,
            "audited-sha-exists",
            False,
            f"'Tree audited:' line {line_no} names {sha}, which is not a commit in this repository "
            f"({detail or 'unknown object'})",
        )
        return None
    _record(checks, failures, "audited-sha-exists", True, f"{sha} exists as a commit")

    ok, detail = _git_ok(repo_root, "merge-base", "--is-ancestor", sha, "HEAD")
    if not ok:
        _record(
            checks,
            failures,
            "audited-sha-ancestor",
            False,
            f"'Tree audited:' line {line_no} names {sha}, which is not an ancestor of HEAD "
            f"({detail or 'not an ancestor'})",
        )
    else:
        _record(checks, failures, "audited-sha-ancestor", True, f"{sha} is an ancestor of HEAD")

    ok, behind = _git_ok(repo_root, "rev-list", "--count", f"{sha}..HEAD")
    commits_behind = int(behind) if ok and behind.isdigit() else None

    if require_head and head is not None and sha != head:
        _record(
            checks,
            failures,
            "audited-sha-is-head",
            False,
            f"strict mode: 'Tree audited:' names {sha}, but HEAD is {head}; update the header "
            "or drop --require-head",
        )
    return commits_behind


def check_not_committed(
    repo_root: Path,
    text: str,
    checks: list[dict[str, object]],
    failures: list[str],
) -> None:
    matches = list(NOT_COMMITTED_RE.finditer(text))
    if not matches:
        _record(
            checks,
            failures,
            "no-uncommitted-self-description",
            True,
            "no 'not committed' self-description",
        )
        return

    marker = COMMITTED_MARKER_RE.search(text)
    if marker is None:
        line_no = _line_of(text, matches[0].start())
        _record(
            checks,
            failures,
            "no-uncommitted-self-description",
            False,
            f"line {line_no} says the document is not committed while it is tracked in git; "
            "remove the sentence or add a 'Committed: <40-hex sha>' marker recording the commit "
            "it lives at",
        )
        return

    marker_sha = marker.group(1)
    ok, detail = _git_ok(repo_root, "cat-file", "-e", f"{marker_sha}^{{commit}}")
    if ok:
        _record(
            checks,
            failures,
            "no-uncommitted-self-description",
            True,
            f"'Committed: {marker_sha}' marker present; uncommitted self-description tolerated",
        )
    else:
        _record(
            checks,
            failures,
            "no-uncommitted-self-description",
            False,
            f"'Committed:' marker names {marker_sha}, which is not a commit in this repository "
            f"({detail or 'unknown object'})",
        )


def check_superseded_banner(
    report_text: str,
    checks: list[dict[str, object]],
    failures: list[str],
) -> None:
    match = SUPERSEDED_BANNER_RE.search(report_text)
    if match is None:
        _record(
            checks,
            failures,
            "superseded-banner",
            False,
            "completion report has no clearly delimited SUPERSEDED banner; it is a 2026-04-19 "
            "snapshot from a different tree and must not be citable as current",
        )
        return
    line_no = _line_of(report_text, match.start())
    _record(
        checks, failures, "superseded-banner", True, f"SUPERSEDED banner present (line {line_no})"
    )


def check_snapshot_currency(
    sha: str | None,
    head: str | None,
    commits_behind: int | None,
    doc_text: str | None,
    checks: list[dict[str, object]],
    failures: list[str],
) -> tuple[bool, bool]:
    """Record whether the audited tree is HEAD or a declared historical checkpoint.

    Returns (snapshot_is_current, historical_declaration). An audited commit
    older than HEAD is only acceptable when the document explicitly declares
    itself non-current; an undeclared stale snapshot is a failure.
    """
    historical_declaration = bool(
        doc_text is not None and HISTORICAL_DECLARATION_RE.search(doc_text)
    )
    if sha is None or head is None or commits_behind is None:
        return False, historical_declaration

    if sha == head:
        _record(
            checks,
            failures,
            "audit-snapshot-currency",
            True,
            "audited tree is HEAD (current snapshot)",
        )
        return True, historical_declaration

    if historical_declaration:
        _record(
            checks,
            failures,
            "audit-snapshot-currency",
            True,
            f"historical checkpoint: {sha} is {commits_behind} commit(s) behind HEAD; "
            "the document declares itself non-current (not a current audit)",
        )
        return False, True

    _record(
        checks,
        failures,
        "audit-snapshot-currency",
        False,
        f"audited tree {sha} is {commits_behind} commit(s) behind HEAD and the document "
        "does not declare itself a historical checkpoint; re-audit at HEAD or add an "
        "explicit non-current declaration (e.g. 'nothing in it should be read as current')",
    )
    return False, False


def _emit_json(payload: dict[str, object]) -> None:
    try:
        print(json.dumps(payload, indent=2))
    except BrokenPipeError:
        # Downstream closed the pipe (e.g. `| head`); exit quietly.
        devnull = os.open(os.devnull, os.O_WRONLY)
        os.dup2(devnull, sys.stdout.fileno())
        raise SystemExit(0)


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        description="Fail if an audited document cites a drifted tree or an unstamped stale report.",
    )
    parser.add_argument(
        "--repo-root",
        type=Path,
        default=None,
        help="repository root (default: checkout containing this script)",
    )
    parser.add_argument("--doc", type=Path, default=DEFAULT_DOC, help="audit document to check")
    parser.add_argument(
        "--report", type=Path, default=DEFAULT_REPORT, help="completion report to check"
    )
    parser.add_argument(
        "--json", action="store_true", help="emit a machine-readable JSON report on stdout"
    )
    parser.add_argument("--quiet", action="store_true", help="suppress the success summary")
    parser.add_argument(
        "--require-head",
        action="store_true",
        help=(
            "strict mode: the audited sha must equal HEAD, not merely be an ancestor "
            "or a declared historical checkpoint"
        ),
    )
    return parser


def main(argv: list[str] | None = None) -> int:
    args = build_parser().parse_args(argv)

    repo_root = (args.repo_root or SCRIPT_ROOT).resolve()
    doc_path = (args.doc if args.doc.is_absolute() else repo_root / args.doc).resolve()
    report_path = (args.report if args.report.is_absolute() else repo_root / args.report).resolve()

    checks: list[dict[str, object]] = []
    failures: list[str] = []

    doc_text = doc_path.read_text(encoding="utf-8") if doc_path.is_file() else None
    report_text = report_path.read_text(encoding="utf-8") if report_path.is_file() else None

    if doc_text is None:
        failures.append(f"missing audit document: {doc_path}")
        _record(checks, failures, "audit-document-exists", False, f"not found: {doc_path}")
    else:
        _record(checks, failures, "audit-document-exists", True, str(doc_path))

    if report_text is None:
        failures.append(f"missing completion report: {report_path}")
        _record(checks, failures, "completion-report-exists", False, f"not found: {report_path}")
    else:
        _record(checks, failures, "completion-report-exists", True, str(report_path))

    head = (
        check_head(repo_root, checks, failures)
        if doc_text is not None or report_text is not None
        else None
    )

    sha: str | None = None
    commits_behind: int | None = None
    if doc_text is not None:
        sha, line_no, problem = resolve_audited_sha(doc_text)
        if problem is not None:
            _record(
                checks,
                failures,
                "audited-sha-present",
                False,
                f"'Tree audited:' line {line_no}: {problem}",
            )
        elif sha is not None and line_no is not None and head is not None:
            commits_behind = check_audited_sha(
                repo_root, sha, line_no, args.require_head, head, checks, failures
            )

    if report_text is not None:
        check_superseded_banner(report_text, checks, failures)
    if doc_text is not None:
        check_not_committed(repo_root, doc_text, checks, failures)

    snapshot_is_current, historical_declaration = check_snapshot_currency(
        sha, head, commits_behind, doc_text, checks, failures
    )

    payload = {
        "ok": not failures,
        "repo_root": str(repo_root),
        "doc": str(doc_path),
        "report": str(report_path),
        "audited_sha": sha,
        "head_sha": head,
        "commits_behind": commits_behind,
        "snapshot_is_current": snapshot_is_current,
        "snapshot_status": (
            "current"
            if snapshot_is_current
            else "historical_checkpoint" if historical_declaration else "undeclared_stale"
        ),
        "historical_declaration": historical_declaration,
        "strict_head_mode": args.require_head,
        "checks": checks,
        "failures": failures,
    }

    if args.json:
        _emit_json(payload)
    elif failures:
        print("doc provenance check FAILED", file=sys.stderr)
        for failure in failures:
            print(f"  - {failure}", file=sys.stderr)
    elif not args.quiet:
        if snapshot_is_current:
            currency = "current snapshot (audited tree is HEAD)"
        elif historical_declaration:
            currency = (
                f"historical checkpoint, {commits_behind} commit(s) behind HEAD "
                "(not a current audit)"
            )
        else:
            currency = "stale snapshot without a historical declaration"
        if historical_declaration and not snapshot_is_current:
            print(
                f"WARNING: audit snapshot is a historical checkpoint "
                f"({commits_behind} commit(s) behind HEAD); it is not a current audit",
                file=sys.stderr,
            )
        tolerated = any(
            check["id"] == "no-uncommitted-self-description"
            and check["ok"]
            and "tolerated" in str(check["detail"])
            for check in checks
        )
        tail = (
            "uncommitted self-description tolerated via Committed marker"
            if tolerated
            else "no uncommitted self-description"
        )
        print(
            "doc provenance check passed"
            f": audited {sha or '(no sha)'} is {currency}; "
            "report carries a SUPERSEDED banner; "
            f"{tail}"
        )

    return 1 if failures else 0


if __name__ == "__main__":
    raise SystemExit(main())
