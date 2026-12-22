"""Tests for the #699 required-gates classifier and poller logic."""

from __future__ import annotations

import unittest

import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "scripts" / "ci"))

import classify_change  # noqa: E402
import poll_required_gates  # noqa: E402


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
        failed, pending, missing = poll_required_gates.evaluate(
            ["go-test-race", "fuzz"], runs
        )
        self.assertEqual((failed, pending, missing), ([], [], []))

    def test_skipped_gate_is_failure(self) -> None:
        runs = {
            "go-test-race": {"status": "completed", "conclusion": "success"},
            "fuzz": {"status": "completed", "conclusion": "skipped"},
        }
        failed, pending, missing = poll_required_gates.evaluate(
            ["go-test-race", "fuzz"], runs
        )
        self.assertEqual(failed, ["fuzz"])
        self.assertEqual((pending, missing), ([], []))

    def test_pending_gate_is_not_a_pass(self) -> None:
        runs = {
            "go-test-race": {"status": "completed", "conclusion": "success"},
            "fuzz": {"status": "in_progress", "conclusion": ""},
        }
        failed, pending, missing = poll_required_gates.evaluate(
            ["go-test-race", "fuzz"], runs
        )
        self.assertEqual(failed, [])
        self.assertEqual(pending, ["fuzz"])

    def test_missing_gate_is_not_a_pass(self) -> None:
        runs = {"go-test-race": {"status": "completed", "conclusion": "success"}}
        failed, pending, missing = poll_required_gates.evaluate(
            ["go-test-race", "fuzz"], runs
        )
        self.assertEqual(missing, ["fuzz"])
        self.assertEqual((failed, pending), ([], []))


if __name__ == "__main__":
    unittest.main()
