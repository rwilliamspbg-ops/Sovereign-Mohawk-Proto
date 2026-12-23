"""Tests for the composition-aware zCDP DP budget."""

import os as _os
import sys as _sys

_sys.path.insert(0, _os.path.dirname(_os.path.abspath(__file__)))
_sys.path.insert(0, _os.path.join(_os.path.dirname(_os.path.abspath(__file__)), "cifar10_byzantine"))

import math
import unittest

from dp_composition import (
    dp_from_zcdp,
    sampling_amplification,
    zcdp_budget,
    zcdp_rho_from_dp,
    per_round_noise_std,
)



class NoiseStdTests(unittest.TestCase):
    def test_noise_uses_n_used_not_n_selected(self):
        # Multi-Krum keeps n - f - 2 = 26 of the 50 selected; the mean's
        # sensitivity is C/26, so the noise must be sigma*C/26, not sigma*C/50.
        sigma, C, n_used, n_selected = 68.5904, 1.0, 26, 50
        correct = per_round_noise_std(sigma, C, n_used)
        understated = sigma * C / n_selected
        self.assertAlmostEqual(correct, sigma * C / n_used, places=12)
        self.assertAlmostEqual(understated, correct * n_used / n_selected, places=12)
        self.assertGreater(correct, understated)

    def test_zero_n_used_rejected(self):
        with self.assertRaises(ValueError):
            per_round_noise_std(1.0, 1.0, 0)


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


class AmplificationTests(unittest.TestCase):
    def test_amplification_factor_is_q_squared(self):
        self.assertAlmostEqual(sampling_amplification(1.0), 1.0)
        self.assertAlmostEqual(sampling_amplification(0.1), 0.01)
        self.assertAlmostEqual(sampling_amplification(0.5), 0.25)

    def test_q1_matches_full_participation(self):
        # q=1 must reproduce the pre-amplification sigma exactly.
        eps, delta, rounds = 1.0, 1e-5, 30
        full = zcdp_budget(eps, delta, rounds, sensitivity=0.02, sampling_rate=1.0)
        expected = math.sqrt(rounds / (2.0 * zcdp_rho_from_dp(eps, delta)))
        self.assertAlmostEqual(full.per_round_sigma, expected, places=12)
        self.assertAlmostEqual(full.amplification_factor, 1.0)

    def test_q_lowers_sigma_but_not_the_total_budget(self):
        eps, delta, rounds = 1.0, 1e-5, 30
        full = zcdp_budget(eps, delta, rounds, sensitivity=0.02, sampling_rate=1.0)
        sub = zcdp_budget(eps, delta, rounds, sensitivity=0.02, sampling_rate=0.1)
        # sigma scales linearly with q ...
        self.assertAlmostEqual(sub.per_round_sigma, 0.1 * full.per_round_sigma, places=12)
        # ... while the total rho stays on target (the per-round rho is unchanged,
        # because sigma shrank by the same factor q that the amplification applied).
        self.assertAlmostEqual(sub.amplification_factor, 0.01)
        self.assertAlmostEqual(sub.rho_total, full.rho_total, places=12)
        self.assertAlmostEqual(sub.epsilon, eps, places=9)

    def test_amplification_at_fixed_sigma(self):
        # At a fixed noise multiplier, q<1 lowers the per-round and total rho by q^2.
        full = zcdp_budget(1.0, 1e-5, 30, 0.02, noise_multiplier=5.0, sampling_rate=1.0)
        sub = zcdp_budget(1.0, 1e-5, 30, 0.02, noise_multiplier=5.0, sampling_rate=0.1)
        self.assertAlmostEqual(sub.per_round_rho, 0.01 * full.per_round_rho, places=15)
        self.assertAlmostEqual(sub.rho_total, 0.01 * full.rho_total, places=15)
        # Same noise, strictly less privacy loss (amplification is a gain, not a loss).
        self.assertLess(sub.epsilon, full.epsilon)

    def test_much_noisier_baseline_still_improves_with_q(self):
        # The (a) run shape: 50 rounds, eps=0.5, sensitivity C/28.
        b_full = zcdp_budget(0.5, 1e-5, 50, sensitivity=1.0 / 28, sampling_rate=1.0)
        b_sub = zcdp_budget(0.5, 1e-5, 50, sensitivity=1.0 / 28, sampling_rate=0.1)
        self.assertAlmostEqual(b_sub.per_round_sigma, 0.1 * b_full.per_round_sigma, places=9)
        self.assertLess(b_sub.per_round_sigma, 10.0)
        self.assertAlmostEqual(b_sub.epsilon, 0.5, places=9)

    def test_monotone_in_q(self):
        sigmas = [
            zcdp_budget(1.0, 1e-5, 30, 0.02, sampling_rate=q).per_round_sigma
            for q in (1.0, 0.5, 0.1)
        ]
        self.assertGreater(sigmas[0], sigmas[1])
        self.assertGreater(sigmas[1], sigmas[2])

    def test_invalid_sampling_rate(self):
        for q in (0.0, -0.1, 1.5):
            with self.assertRaises(ValueError):
                zcdp_budget(1.0, 1e-5, 10, 0.1, sampling_rate=q)
        with self.assertRaises(ValueError):
            sampling_amplification(0.0)


if __name__ == "__main__":
    unittest.main()