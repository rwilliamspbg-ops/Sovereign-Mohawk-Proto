"""Tests for the composition-aware zCDP DP budget."""

import math
import unittest

from dp_composition import (
    dp_from_zcdp,
    zcdp_budget,
    zcdp_rho_from_dp,
)


class ZcdpBudgetTests(unittest.TestCase):
    def test_rho_roundtrip(self):
        eps, delta = 1.0, 1e-5
        rho = zcdp_rho_from_dp(eps, delta)
        self.assertAlmostEqual(dp_from_zcdp(rho, delta), eps, places=9)

    def test_budget_matches_target(self):
        eps, delta, rounds = 2.0, 1e-5, 30
        b = zcdp_budget(eps, delta, rounds, sensitivity=0.02)
        self.assertAlmostEqual(b.epsilon, eps, places=9)
        self.assertAlmostEqual(b.delta, delta, places=15)
        self.assertGreater(b.per_round_sigma, 0.0)
        self.assertAlmostEqual(b.rho_total, rounds * b.per_round_rho, places=12)

    def test_composition_is_noisier_than_single_round(self):
        # The composed per-round sigma must be larger than the single-release
        # sigma for the same total budget (strictly stronger guarantee).
        eps, delta, rounds = 2.0, 1e-5, 30
        b = zcdp_budget(eps, delta, rounds, sensitivity=0.02)
        single = math.sqrt(2.0 * math.log(1.25 / delta)) / eps
        self.assertGreater(b.per_round_sigma, single)

    def test_invalid_inputs(self):
        with self.assertRaises(ValueError):
            zcdp_budget(0.0, 1e-5, 10, sensitivity=0.1)
        with self.assertRaises(ValueError):
            zcdp_budget(1.0, 0.0, 10, sensitivity=0.1)
        with self.assertRaises(ValueError):
            zcdp_budget(1.0, 1e-5, 0, sensitivity=0.1)


if __name__ == "__main__":
    unittest.main()
