#!/usr/bin/env python3
"""Regression tests for the doc-provenance gate.

Plain stdlib script (this repo has no pytest). Each case builds a temporary
fixture and runs the real gate as a subprocess, so the tests exercise the actual
CLI and exit codes rather than a reimplementation.

Fixtures:
  * the real audit document and completion report, copied and edited; and
  * an isolated git repository (git init + commits) used as a sha fixture, so
    the gate can be exercised without touching the real tree.

Cases:
  a. real repository -> passes (after the header/report edits)
  b. audit document with a bogus sha -> exit 1
  c. "It is not committed" with no Committed marker -> exit 1
  d. report without a SUPERSEDED banner -> exit 1
  e. isolated repo whose commit the document cites -> passes
  f. --require-head against an older cited commit -> exit 1 (default passes)
  g. "It is not committed" WITH a valid Committed marker -> tolerated, passes
  h. short sha in the Tree audited line -> exit 1 (full 40-hex required)
  i. stale sha without a historical declaration -> exit 1 (undeclared stale audit)
  j. stale sha WITH a historical declaration -> passes, but reports
     snapshot_is_current=false / snapshot_status=historical_checkpoint
  k. real repository -> with --json, reports the shipped audit as a
     historical checkpoint (snapshot_is_current=false, commits_behind>0)
"""

from __future__ import annotations

import json
import re
import subprocess
import sys
import tempfile
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
SCRIPT = REPO_ROOT / "scripts" / "ci" / "check_doc_provenance.py"
DOC = REPO_ROOT / "docs" / "FORMAL_VERIFICATION_GAP_AUDIT_AND_ROADMAP.md"
REPORT = REPO_ROOT / "proofs" / "test-results" / "lean_formalization_completion_report.txt"

TREE_SHA_RE = re.compile(r"(Tree audited:[^\n]*?`)[0-9a-f]{40}(`?)")
BANNER_LINE_RE = re.compile(r"^\s*(?:(?:#|=+|-+)\s*)?SUPERSEDED\b", re.IGNORECASE)


def run_gate(*args: str) -> tuple[int, str]:
    proc = subprocess.run(
        [sys.executable, str(SCRIPT), *args],
        capture_output=True,
        text=True,
        cwd=REPO_ROOT,
    )
    return proc.returncode, proc.stdout + proc.stderr


def run_git(cwd: Path, *args: str) -> subprocess.CompletedProcess[str]:
    proc = subprocess.run(
        ["git", "-C", str(cwd), *args],
        capture_output=True,
        text=True,
        check=False,
    )
    if proc.returncode != 0:
        raise SystemExit(f"FAIL: git {' '.join(args)} failed: {proc.stderr.strip()}")
    return proc


def make_repo(base: Path, commits: int = 1) -> tuple[Path, list[str]]:
    """Create an isolated repo with the given number of commits; return (repo, shas)."""
    repo = base / "repo"
    repo.mkdir(parents=True)
    run_git(repo, "init", "-q", "-b", "main")
    run_git(repo, "config", "user.email", "test@example.invalid")
    run_git(repo, "config", "user.name", "Doc Provenance Tests")
    shas: list[str] = []
    for index in range(commits):
        (repo / "file.txt").write_text(f"fixture commit {index}\n", encoding="utf-8")
        run_git(repo, "add", "-A")
        run_git(repo, "commit", "-q", "-m", f"fixture commit {index}")
        shas.append(run_git(repo, "rev-parse", "HEAD").stdout.strip())
    return repo, shas


def set_tree_sha(text: str, sha: str) -> str:
    new, count = TREE_SHA_RE.subn(
        lambda match: match.group(1) + sha + match.group(2), text, count=1
    )
    if count != 1:
        raise SystemExit("FAIL: fixture setup: could not replace the 'Tree audited:' sha")
    return new


def strip_banner(text: str) -> str:
    """Remove the SUPERSEDED banner block, leaving the original body intact."""
    lines = text.splitlines(keepends=True)
    out: list[str] = []
    index = 0
    removed = 0
    while index < len(lines):
        if BANNER_LINE_RE.match(lines[index]):
            if out and set(out[-1].strip()) <= {"="} and out[-1].strip():
                out.pop()
            following = index + 1
            while (
                following < len(lines)
                and lines[following].strip()
                and set(lines[following].strip()) <= {"="}
            ):
                following += 1
            index = following
            removed += 1
            continue
        out.append(lines[index])
        index += 1
    if removed != 1:
        raise SystemExit(f"FAIL: fixture setup: expected one banner, removed {removed}")
    return "".join(out)


def check(condition: bool, message: str) -> None:
    if not condition:
        raise SystemExit(f"FAIL: {message}")
    print(f"  ok: {message}")


def fixture_doc(tmp: Path, sha: str, historical: bool = False) -> Path:
    tmp.mkdir(parents=True, exist_ok=True)
    doc = tmp / "audit.md"
    text = (
        "# Fixture audit\n\n"
        f"**Tree audited:** `main` @ `{sha}`\n\n"
        "This document is a working artifact, not a claim surface. It is tracked in git.\n"
    )
    if historical:
        text += "Nothing in it should be read as current.\n"
    text += f"**Committed:** `{sha}`\n"
    doc.write_text(text, encoding="utf-8")
    return doc


def fixture_report(tmp: Path) -> Path:
    tmp.mkdir(parents=True, exist_ok=True)
    report = tmp / "report.txt"
    report.write_text(REPORT.read_text(encoding="utf-8"), encoding="utf-8")
    return report


def test_real_repository_passes() -> None:
    # The gate needs the audited commit to exist in the clone. CI jobs that
    # check out with the default shallow depth do not contain the base commit
    # the document was audited against, so the real-repo integration case
    # cannot run there; the gate logic is covered by the isolated-repo
    # fixtures below. Skip only that specific condition (shallow clone and
    # the missing-sha failure), so genuine provenance failures still fail.
    shallow = (
        subprocess.run(
            ["git", "rev-parse", "--is-shallow-repository"],
            cwd=REPO_ROOT,
            capture_output=True,
            text=True,
        ).stdout.strip()
        == "true"
    )
    rc, out = run_gate()
    if rc != 0:
        print(out)
    if (
        rc != 0
        and shallow
        and ("not a commit in this repository" in out or "not an ancestor of HEAD" in out)
    ):
        print(
            "  skip: real repository is a shallow clone without the audited commit "
            "(gate logic covered by the isolated-repo fixtures)"
        )
        return
    check(rc == 0, f"real repository passes (rc={rc})")
    check("doc provenance check passed" in out, "success summary emitted")


def test_bogus_sha_fails(tmp: Path) -> None:
    tmp.mkdir(parents=True, exist_ok=True)
    doc = tmp / "audit.md"
    doc.write_text(set_tree_sha(DOC.read_text(encoding="utf-8"), "0" * 40), encoding="utf-8")
    rc, out = run_gate("--repo-root", str(REPO_ROOT), "--doc", str(doc))
    check(rc == 1, "bogus sha is rejected (rc=1)")
    check("0" * 40 in out, "the bogus sha is named in the failure")
    check("not a commit" in out, "failure says the sha is not a commit")


def test_uncommitted_self_description_fails(tmp: Path) -> None:
    tmp.mkdir(parents=True, exist_ok=True)
    doc = tmp / "audit.md"
    text = DOC.read_text(encoding="utf-8")
    text = re.sub(
        r"^\s*\**\s*Committed:[^\n]*\n",
        "",
        text,
        flags=re.IGNORECASE | re.MULTILINE,
    )
    text = text.replace(
        "This document is a working artifact, not a claim surface.",
        "This document is a working artifact, not a claim surface. It is not committed.",
    )
    doc.write_text(text, encoding="utf-8")
    check("It is not committed." in text, "fixture: defect sentence present")
    check("**Committed:**" not in text, "fixture: Committed marker removed")
    rc, out = run_gate("--repo-root", str(REPO_ROOT), "--doc", str(doc))
    check(rc == 1, "'It is not committed' without a Committed marker is rejected (rc=1)")
    check("not committed" in out.lower(), "failure names the self-description")


def test_report_without_banner_fails(tmp: Path) -> None:
    tmp.mkdir(parents=True, exist_ok=True)
    report = tmp / "report.txt"
    report.write_text(strip_banner(REPORT.read_text(encoding="utf-8")), encoding="utf-8")
    rc, out = run_gate("--repo-root", str(REPO_ROOT), "--report", str(report))
    check(rc == 1, "report without a SUPERSEDED banner is rejected (rc=1)")
    check("SUPERSEDED" in out, "failure names the missing banner")


def test_isolated_repo_with_real_commit_passes(tmp: Path) -> None:
    repo, shas = make_repo(tmp / "e")
    doc = fixture_doc(tmp / "e", shas[0])
    report = fixture_report(tmp / "e")
    rc, out = run_gate("--repo-root", str(repo), "--doc", str(doc), "--report", str(report))
    check(rc == 0, f"isolated repo with a real cited commit passes (rc={rc})")
    check(shas[0] in out, "the fixture sha is the one the gate accepted")


def test_strict_head_mode_fails_on_older_commit(tmp: Path) -> None:
    repo, shas = make_repo(tmp / "f", commits=2)
    doc = fixture_doc(tmp / "f", shas[0], historical=True)
    report = fixture_report(tmp / "f")
    rc, _ = run_gate("--repo-root", str(repo), "--doc", str(doc), "--report", str(report))
    check(rc == 0, "ancestor sha passes by default (rc=0)")
    rc, out = run_gate(
        "--repo-root", str(repo), "--doc", str(doc), "--report", str(report), "--require-head"
    )
    check(rc == 1, "--require-head rejects an older cited commit (rc=1)")
    check("strict mode" in out, "failure names strict head mode")


def _real_repo_skip_reason() -> str | None:
    """Return why the real-repo integration case cannot run, or None."""
    shallow = (
        subprocess.run(
            ["git", "rev-parse", "--is-shallow-repository"],
            cwd=REPO_ROOT,
            capture_output=True,
            text=True,
        ).stdout.strip()
        == "true"
    )
    rc, out = run_gate("--json")
    if (
        rc != 0
        and shallow
        and ("not a commit in this repository" in out or "not an ancestor of HEAD" in out)
    ):
        return "shallow clone without the audited commit"
    return None


def test_stale_without_historical_declaration_fails(tmp: Path) -> None:
    repo, shas = make_repo(tmp / "i", commits=2)
    doc = fixture_doc(tmp / "i", shas[0], historical=False)
    report = fixture_report(tmp / "i")
    rc, out = run_gate("--repo-root", str(repo), "--doc", str(doc), "--report", str(report))
    check(rc == 1, "stale sha without a historical declaration is rejected (rc=1)")
    check(
        "does not declare itself a historical checkpoint" in out,
        "failure names the missing historical declaration",
    )


def test_stale_with_historical_declaration_passes_and_flags_not_current(tmp: Path) -> None:
    repo, shas = make_repo(tmp / "j", commits=2)
    doc = fixture_doc(tmp / "j", shas[0], historical=True)
    report = fixture_report(tmp / "j")
    rc, out = run_gate(
        "--repo-root", str(repo), "--doc", str(doc), "--report", str(report), "--json"
    )
    check(rc == 0, "declared historical checkpoint passes (rc=0)")
    data, _ = json.JSONDecoder().raw_decode(out)
    check(data["snapshot_is_current"] is False, "json snapshot_is_current is false")
    check(
        data["snapshot_status"] == "historical_checkpoint",
        "json snapshot_status is historical_checkpoint",
    )
    check(data["commits_behind"] == 1, "json commits_behind is 1")
    check(data["historical_declaration"] is True, "json historical_declaration is true")
    rc, out = run_gate("--repo-root", str(repo), "--doc", str(doc), "--report", str(report))
    check("historical checkpoint" in out, "text labels the snapshot historical")
    check("not a current audit" in out, "text states the snapshot is not a current audit")


def test_real_repository_reports_snapshot_currency() -> None:
    skip = _real_repo_skip_reason()
    if skip:
        print(f"  skip: real repository {skip} (gate logic covered by the isolated-repo fixtures)")
        return
    rc_json, out_json = run_gate("--json")
    rc_text, out_text = run_gate()
    check(rc_json == 0 and rc_text == 0, f"real repository passes (rc={rc_json}/{rc_text})")
    data, _ = json.JSONDecoder().raw_decode(out_json)
    check(data["ok"] is True, "json ok is true")
    expected_current = data["audited_sha"] == data["head_sha"]
    check(
        data["snapshot_is_current"] is expected_current,
        "json snapshot_is_current equals audited_sha == head_sha",
    )
    check(
        data["snapshot_status"] == ("current" if expected_current else "historical_checkpoint"),
        "json snapshot_status matches the audited commit",
    )
    if expected_current:
        check("current snapshot" in out_text, "current snapshot is reported")
    else:
        check(
            data["commits_behind"] is not None and data["commits_behind"] > 0,
            "json commits_behind is positive",
        )
        check(
            data["historical_declaration"] is True,
            "json historical_declaration is true when behind HEAD",
        )
        check(
            "historical checkpoint" in out_text and "not a current audit" in out_text,
            "text reports the historical checkpoint as not a current audit",
        )


def test_marker_tolerates_uncommitted_sentence(tmp: Path) -> None:
    repo, shas = make_repo(tmp / "g")
    doc = tmp / "g" / "audit.md"
    doc.write_text(
        "# Fixture audit\n\n"
        f"**Tree audited:** `main` @ `{shas[0]}`\n\n"
        "This document is a working artifact, not a claim surface. It is not committed.\n\n"
        f"**Committed:** `{shas[0]}`\n",
        encoding="utf-8",
    )
    report = fixture_report(tmp / "g")
    rc, out = run_gate("--repo-root", str(repo), "--doc", str(doc), "--report", str(report))
    check(rc == 0, "valid Committed marker tolerates the self-description (rc=0)")
    check("tolerated" in out, "marker is reported as the tolerated escape hatch")


def test_short_sha_rejected(tmp: Path) -> None:
    tmp.mkdir(parents=True, exist_ok=True)
    doc = tmp / "audit.md"
    doc.write_text(set_tree_sha(DOC.read_text(encoding="utf-8"), "e6f6ce6"), encoding="utf-8")
    rc, out = run_gate("--repo-root", str(REPO_ROOT), "--doc", str(doc))
    check(rc == 1, "short sha is rejected (rc=1)")
    check("full 40-hex" in out, "failure explains the full-sha requirement")


def main() -> int:
    print("doc-provenance gate tests")
    with tempfile.TemporaryDirectory() as tmp:
        tmp_path = Path(tmp)
        test_real_repository_passes()
        test_bogus_sha_fails(tmp_path / "b")
        test_uncommitted_self_description_fails(tmp_path / "c")
        test_report_without_banner_fails(tmp_path / "d")
        test_isolated_repo_with_real_commit_passes(tmp_path / "e")
        test_strict_head_mode_fails_on_older_commit(tmp_path / "f")
        test_marker_tolerates_uncommitted_sentence(tmp_path / "g")
        test_short_sha_rejected(tmp_path / "h")
        test_stale_without_historical_declaration_fails(tmp_path / "i")
        test_stale_with_historical_declaration_passes_and_flags_not_current(tmp_path / "j")
        test_real_repository_reports_snapshot_currency()
    print("doc-provenance gate tests passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
