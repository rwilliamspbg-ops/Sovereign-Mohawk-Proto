"""zCDP/RDP composition for the per-round Gaussian DP-FedAvg mechanism.

The harness treats ``--eps`` as a single-release budget and adds one Gaussian
noise draw per round with that sigma. This module implements a composition-aware
mode (``--dp-composition zcdp``): the total (epsilon, delta) budget is converted
to a zCDP rho, the per-round rho is split evenly across rounds, and the per-round
Gaussian sigma is derived from that rho. The reported total budget is then
converted back to (epsilon, delta) for the JSON.

Convention: the DP-FedAvg mean release has sensitivity C/n_sel per round and
Gaussian noise sigma * C/n_sel, so its per-round zCDP is rho_round =
1 / (2 * sigma^2). With R rounds and even composition, rho_total = R * rho_round
= R / (2 * sigma^2), hence sigma = sqrt(R / (2 * rho_total)).

Poisson subsampling amplification
---------------------------------
When each client is selected independently with probability q per round (Poisson
sampling), the per-round zCDP of the subsampled Gaussian mechanism is bounded by
q^2 times the non-subsampled value, so the amplified per-round rho is

    rho_round_eff = q^2 / (2 * sigma^2)

and the sigma that meets a total rho_total is

    sigma = q * sqrt(R / (2 * rho_total)).

This is the standard amplification-by-subsampling bound for the sampled Gaussian:
it is exact at q = 1 (no amplification) and the leading-order term for small q.
The harness applies the same q to the actual per-round client selection, so the
accountant and the mechanism cannot drift apart. The factor is recorded in the
artifact (``dp.total_budget[*].amplification_factor``) so the assumption is
auditable rather than implicit.
"""

from __future__ import annotations

import math
from dataclasses import dataclass


@dataclass(frozen=True)
class ZcdpBudget:
    """Total zCDP budget and the (epsilon, delta) it implies."""

    rho_total: float
    epsilon: float
    delta: float
    rounds: int
    per_round_rho: float
    per_round_sigma: float  # noise multiplier (sigma in the harness)
    sampling_rate: float = 1.0
    amplification_factor: float = 1.0  # q**2


def zcdp_rho_from_dp(epsilon: float, delta: float) -> float:
    """Invert the standard zCDP -> (epsilon, delta) conversion.

    epsilon = rho + 2 * sqrt(rho * log(1/delta))
    """

    if epsilon <= 0:
        raise ValueError("epsilon must be positive")
    if not (0 < delta < 1):
        raise ValueError("delta must be in (0, 1)")
    log_term = math.log(1.0 / delta)
    root = math.sqrt(log_term + epsilon) - math.sqrt(log_term)
    return root * root


def dp_from_zcdp(rho: float, delta: float) -> float:
    """Convert zCDP rho to (epsilon, delta) via epsilon = rho + 2 sqrt(rho log(1/delta))."""

    if rho < 0:
        raise ValueError("rho must be non-negative")
    if not (0 < delta < 1):
        raise ValueError("delta must be in (0, 1)")
    log_term = math.log(1.0 / delta)
    return rho + 2.0 * math.sqrt(rho * log_term)


def sampling_amplification(sampling_rate: float) -> float:
    """Return the zCDP amplification factor q**2 for Poisson sampling rate q."""

    if not (0.0 < sampling_rate <= 1.0):
        raise ValueError("sampling_rate must be in (0, 1]")
    return sampling_rate * sampling_rate


def zcdp_budget(
    epsilon: float,
    delta: float,
    rounds: int,
    sensitivity: float,
    noise_multiplier: float | None = None,
    sampling_rate: float = 1.0,
) -> ZcdpBudget:
    """Build a composition-aware budget.

    ``sensitivity`` is C/n_sel for the mean release. If ``noise_multiplier`` is
    None, it is chosen so that the total zCDP rho equals the rho implied by the
    requested (epsilon, delta); otherwise it is used as the per-round noise
    multiplier and the achieved total budget is reported.

    ``sampling_rate`` is the per-round Poisson client selection probability q.
    The per-round zCDP is amplified by q**2, so a target budget yields a q times
    smaller noise multiplier than full participation (q = 1).
    """

    if rounds <= 0:
        raise ValueError("rounds must be positive")
    if sensitivity <= 0:
        raise ValueError("sensitivity must be positive")
    amplification = sampling_amplification(sampling_rate)
    rho_total = zcdp_rho_from_dp(epsilon, delta)
    if noise_multiplier is None:
        # rho_total = R * q^2 / (2 sigma^2)  =>  sigma = q * sqrt(R / (2 rho_total))
        sigma = math.sqrt(rounds * amplification / (2.0 * rho_total))
    else:
        sigma = float(noise_multiplier)
    per_round_rho_base = 1.0 / (2.0 * sigma * sigma)
    per_round_rho = amplification * per_round_rho_base
    achieved_rho = rounds * per_round_rho
    achieved_epsilon = dp_from_zcdp(achieved_rho, delta)
    return ZcdpBudget(
        rho_total=achieved_rho,
        epsilon=achieved_epsilon,
        delta=delta,
        rounds=rounds,
        per_round_rho=per_round_rho,
        per_round_sigma=sigma,
        sampling_rate=float(sampling_rate),
        amplification_factor=amplification,
    )


def per_round_noise_std(sigma: float, clip_norm_C: float, n_used: int) -> float:
    """Gaussian noise std for a mean over n_used clipped updates.

    Sensitivity of the mean is C/n_used, so the noise is sigma * C / n_used.
    n_used (the number actually aggregated), not the number selected, is the
    correct denominator: Multi-Krum aggregates n - f - 2 of the n selected.
    """
    if n_used <= 0:
        raise ValueError(f"n_used must be positive, got {n_used}")
    return float(sigma) * float(clip_norm_C) / float(n_used)


def as_dict(budget: ZcdpBudget) -> dict:
    return {
        "accountant": "zCDP (Gaussian mechanism, even per-round composition)",
        "target_epsilon": budget.epsilon,
        "delta": budget.delta,
        "rounds": budget.rounds,
        "sampling_rate": budget.sampling_rate,
        "amplification_factor": budget.amplification_factor,
        "amplification_formula": "rho_round_eff = q^2 / (2 * sigma^2); sigma = q * sqrt(R / (2 * rho_total))",
        "per_round_rho": budget.per_round_rho,
        "per_round_sigma": budget.per_round_sigma,
        "achieved_rho_total": budget.rho_total,
        "achieved_epsilon": budget.epsilon,
        "achieved_epsilon_zcdp_derived": budget.epsilon,
        "achieved_epsilon_is_exact": False,
        "epsilon_status": "zCDP-derived total budget; not a formal (epsilon, delta) proof",
        "epsilon_basis": "target (epsilon, delta) -> zCDP rho -> even composition -> back-conversion; q^2 is exact at q=1 and leading-order for small q",
        "expected_n_denominator": "budget uses C / max(round(q * n_clients), 1); realized noise uses C / n_used; these differ and are not a fixed-participation guarantee",
        "multikrum_sensitivity": "Multi-Krum selection is data-dependent; the fixed-participation 2C/n bound does not apply; see docs/DP_SENSITIVITY_MULTIKRUM.md",
        "femnist_clean_accuracy_ceiling": "~5% for the reduced r734 FEMNIST configuration; see docs/DP_ACCOUNTING_BOUNDARY.md",
        "claim_boundary": "docs/DP_ACCOUNTING_BOUNDARY.md",
        "note": (
            "The target epsilon is the total composed budget; the per-release epsilon is larger "
            "(noisier per round). q=1 reproduces the full-participation sigma; q<1 applies the "
            "standard Poisson-subsampling zCDP bound q^2 (exact at q=1, leading order for small q). achieved_epsilon is a zCDP-derived total budget, not an exact (epsilon, delta) guarantee: the budget uses the expected selected count while realized noise uses n_used, Multi-Krum selection is data-dependent, and the reduced r734 FEMNIST configuration has a ~5% clean-accuracy ceiling. See docs/DP_ACCOUNTING_BOUNDARY.md."
        ),
    }