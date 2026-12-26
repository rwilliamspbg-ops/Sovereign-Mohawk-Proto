#!/usr/bin/env python3
"""Negative-control tests for scripts/ci/check_dp_epsilon_claims.py.

The r734 achieved_epsilon is a zCDP-derived budget, not an exact guarantee.
Affirmative exact-epsilon wording must fail; the negated boundary wording
must pass.
"""

from __future__ import annotations

import importlib.util
import unittest
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
CHECKER = REPO_ROOT / "scripts" / "ci" / "check_dp_epsilon_claims.py"

spec = importlib.util.spec_from_file_location("check_dp_epsilon_claims", CHECKER)
assert spec and spec.loader
lint = importlib.util.module_from_spec(spec)
spec.loader.exec_module(lint)


class FindViolationsTests(unittest.TestCase):
    def test_affirmative_exact_wording_fails(self):
        for text in (
            "The exact epsilon is 0.5.",
            "achieved epsilon is exact.",
            "This gives an exact (epsilon, delta) guarantee.",
            "This gives an exact DP guarantee.",
            '"achieved_epsilon_is_exact": true',
        ):
            self.assertTrue(lint.find_violations(text), text)

    def test_negated_boundary_wording_passes(self):
        for text in (
            "achieved_epsilon is a zCDP-derived total budget, not an exact "
            "(epsilon, delta) guarantee.",
            "q^2 is exact at q=1 and leading-order for small q.",
            '"achieved_epsilon_is_exact": False',
        ):
            self.assertEqual(lint.find_violations(text), [], text)

    def test_repository_passes(self):
        self.assertEqual(lint.main(["--repo-root", str(REPO_ROOT)]), 0)


if __name__ == "__main__":
    unittest.main()
