"""Tests for the #699 required-gates classifier and poller logic."""

from __future__ import annotations

import re
import unittest

import sys
from pathlib import Path

REPO = Path(__file__).resolve().parents[3]

sys.path.insert(0, str(REPO / "scripts" / "ci"))

import classify_change  # noqa: E402
import poll_required_gates  # noqa: E402

# The workflows that own the formal gate set.  Their `on.*.paths` filters must
# trigger on every path classify_change treats as formal.
FORMAL_WORKFLOW_FILES = (
    REPO / ".github" / "workflows" / "proof-regression-check.yml",
    REPO / ".github" / "workflows" / "verify-formal-proofs.yml",
)


def trigger_paths(workflow: Path) -> set[str]:
    """The quoted globs in a workflow's `on:` block, without a YAML dependency.

    Only the trigger block is read (everything before the top-level `jobs:`
    key); step entries use different quoting, so they do not match.
    """
    head = workflow.read_text(encoding="utf-8").split("\njobs:", 1)[0]
    return set(re.findall(r"^\s*-\s*'([^']+)'\s*$", head, flags=re.MULTILINE))


def covers(pattern: str, path: str) -> bool:
    """GitHub path-filter match for the `**` / `*` globs this repo uses."""
    regex = re.escape(pattern).replace(r"\*\*", ".*").replace(r"\*", "[^/]*")
    return re.fullmatch(regex, path) is not None


def job_ids(workflow: Path) -> set[str]:
    """Top-level job ids declared under `jobs:`.

    These are the check-run names the aggregator polls for; the workflows here
    do not set a separate display `name:` on their jobs.
    """
    text = workflow.read_text(encoding="utf-8")
    body = text.split("\njobs:", 1)[1] if "\njobs:" in text else ""
    return set(re.findall(r"^  ([A-Za-z0-9_-]+):\s*$", body, flags=re.MULTILINE))


class ClassifyChangeTests(unittest.TestCase):
    def test_lean_source_is_formal(self) -> None:
        result = classify_change.classify(["proofs/LeanFormalization/Foo.lean"])
        self.assertTrue(result["formal"])
        self.assertFalse(result["runtime"])
        self.assertNotIn("fuzz", result["gates"])
        for gate in (
            "full-validation-fast",
            "proof-regression-check",
            "theorem-dependency-audit",
        ):
            self.assertIn(gate, result["gates"])

    def test_ed25519_adds_named_gate(self) -> None:
        result = classify_change.classify(["proofs/LeanFormalization/Ed25519Test.lean"])
        self.assertTrue(result["formal"])
        self.assertTrue(result["ed25519"])
        self.assertIn("ed25519-vector-gate", result["gates"])

    def test_runtime_go_change_adds_fuzz(self) -> None:
        result = classify_change.classify(["internal/dpwire/wire.go"])
        self.assertTrue(result["runtime"])
        self.assertTrue(result["go"])
        self.assertIn("fuzz", result["gates"])
        self.assertNotIn("full-validation-fast", result["gates"])

    def test_docs_only_is_go_test_race_only(self) -> None:
        result = classify_change.classify(["docs/README.md"])
        self.assertEqual(result["gates"], ["go-test-race"])

    def test_gate_logic_change_is_formal(self) -> None:
        result = classify_change.classify(["scripts/ci/poll_required_gates.py"])
        self.assertTrue(result["formal"])
        self.assertIn("proof-regression-check", result["gates"])


class PollEvaluationTests(unittest.TestCase):
    def test_all_green(self) -> None:
        runs = {
            "go-test-race": {"status": "completed", "conclusion": "success"},
            "fuzz": {"status": "completed", "conclusion": "success"},
        }
        failed, pending, missing = poll_required_gates.evaluate(["go-test-race", "fuzz"], runs)
        self.assertEqual((failed, pending, missing), ([], [], []))

    def test_skipped_gate_is_failure(self) -> None:
        runs = {
            "go-test-race": {"status": "completed", "conclusion": "success"},
            "fuzz": {"status": "completed", "conclusion": "skipped"},
        }
        failed, pending, missing = poll_required_gates.evaluate(["go-test-race", "fuzz"], runs)
        self.assertEqual(failed, ["fuzz"])
        self.assertEqual((pending, missing), ([], []))

    def test_pending_gate_is_not_a_pass(self) -> None:
        runs = {
            "go-test-race": {"status": "completed", "conclusion": "success"},
            "fuzz": {"status": "in_progress", "conclusion": ""},
        }
        failed, pending, missing = poll_required_gates.evaluate(["go-test-race", "fuzz"], runs)
        self.assertEqual(failed, [])
        self.assertEqual(pending, ["fuzz"])

    def test_missing_gate_is_not_a_pass(self) -> None:
        runs = {"go-test-race": {"status": "completed", "conclusion": "success"}}
        failed, pending, missing = poll_required_gates.evaluate(["go-test-race", "fuzz"], runs)
        self.assertEqual(missing, ["fuzz"])
        self.assertEqual((failed, pending), ([], []))


class WorkflowPathFilterTests(unittest.TestCase):
    """Every gate the classifier can emit must be triggerable by its owner.

    classify_change's own docstring states the invariant -- over-inclusion only
    runs a gate unnecessarily, while under-inclusion makes the required-gates
    aggregator poll for a check run that never appears.  It went unenforced
    until issue #794: a PR touching only `scripts/ci/check_claim_counts.py`
    classified as formal, so the aggregator waited for `proof-regression-check`
    and `theorem-dependency-audit`, neither of which that workflow's path filter
    matched.  The poller would have failed the required check after its 2-hour
    timeout with nothing wrong with the change itself.

    The check is per *owner*, not a union over all formal workflows: the
    aggregator polls for a check-run name, and only the workflow declaring that
    job id produces it.  A union would pass while the owning workflow stays
    silent.
    """

    def _owners(self) -> dict[str, list[Path]]:
        owners: dict[str, list[Path]] = {}
        for workflow in sorted((REPO / ".github" / "workflows").glob("*.yml")):
            for job_id in job_ids(workflow):
                owners.setdefault(job_id, []).append(workflow)
        return owners

    def _emitting_paths(self) -> dict[str, set[str]]:
        formal = set(classify_change.FORMAL_EXACT_FILES)
        formal |= set(classify_change.FORMAL_WORKFLOWS)
        formal |= set(classify_change.GATE_LOGIC_FILES)
        for prefix in classify_change.FORMAL_PREFIXES:
            formal.add(prefix + "LeanFormalization/Example.lean")
        runtime = {prefix + "wire.go" for prefix in classify_change.RUNTIME_PREFIXES}
        runtime |= set(classify_change.RUNTIME_WORKFLOWS)
        everything = formal | runtime | {"docs/README.md", "go.mod", "cmd/orchestrator/main.go"}
        return {
            # go-test-race is planned for every change set.
            "go-test-race": everything,
            "fuzz": runtime,
            "full-validation-fast": formal,
            "proof-regression-check": formal,
            "theorem-dependency-audit": formal,
            "ed25519-vector-gate": {"proofs/LeanFormalization/Ed25519Test.lean"},
        }

    def test_every_planned_gate_is_triggerable_by_its_owning_workflow(self) -> None:
        owners = self._owners()
        problems: list[str] = []
        for gate, paths in self._emitting_paths().items():
            self.assertIn(gate, owners, f"no workflow declares the job id {gate!r}")
            for workflow in owners[gate]:
                globs = trigger_paths(workflow)
                if not globs:
                    continue  # no path filter: the workflow always runs
                uncovered = sorted(p for p in paths if not any(covers(g, p) for g in globs))
                if uncovered:
                    problems.append(
                        f"{workflow.name} owns {gate!r} but its on.*.paths misses {uncovered}"
                    )
        self.assertEqual(
            problems,
            [],
            "a planned gate cannot be triggered by its owning workflow, so the "
            "required-gates aggregator would poll until timeout:\n  " + "\n  ".join(problems),
        )

    def test_trigger_globs_parse(self) -> None:
        globs = trigger_paths(REPO / ".github" / "workflows" / "proof-regression-check.yml")
        self.assertIn("scripts/ci/**", globs)
        self.assertIn("tests/scripts/ci/**", globs)
        self.assertIn("proofs/**", globs)
        self.assertIn(".github/workflows/verify-formal-proofs.yml", globs)

    def test_glob_matcher_handles_the_repo_globs(self) -> None:
        self.assertTrue(covers("scripts/ci/**", "scripts/ci/check_claim_counts.py"))
        self.assertTrue(covers("scripts/ci/**", "scripts/ci/nested/deep.py"))
        self.assertFalse(covers("scripts/ci/**", "scripts/other/x.py"))
        self.assertTrue(covers("Makefile", "Makefile"))
        self.assertFalse(covers("Makefile", "Makefile.extra"))
        self.assertTrue(covers("*.py", "a.py"))
        self.assertFalse(covers("*.py", "pkg/a.py"))


if __name__ == "__main__":
    unittest.main()
