"""zCDP/RDP composition for the per-round Gaussian DP-FedAvg mechanism.

The harness currently treats ``--eps`` as a single-release budget and adds one
Gaussian noise draw per round with that sigma. This module implements a
composition-aware mode (``--dp-composition zcdp``): the total (epsilon, delta)
budget is converted to a zCDP rho, the per-round rho is split evenly across
rounds, and the per-round Gaussian sigma is derived from that rho. The reported
total budget is then converted back to (epsilon, delta) for the JSON.

Convention: the DP-FedAvg mean release has sensitivity C/n_sel per round and
Gaussian noise sigma * C/n_sel, so its per-round zCDP is rho_round =
1 / (2 * sigma^2). With R rounds and even composition, rho_total = R * rho_round
= R / (2 * sigma^2), hence sigma = sqrt(R / (2 * rho_total)).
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


def zcdp_budget(
    epsilon: float,
    delta: float,
    rounds: int,
    sensitivity: float,
    noise_multiplier: float | None = None,
) -> ZcdpBudget:
    """Build a composition-aware budget.

    ``sensitivity`` is C/n_sel for the mean release. If ``noise_multiplier`` is
    None, it is chosen so that the total zCDP rho equals the rho implied by the
    requested (epsilon, delta); otherwise it is used as the per-round noise
    multiplier and the achieved total budget is reported.
    """

    if rounds <= 0:
        raise ValueError("rounds must be positive")
    if sensitivity <= 0:
        raise ValueError("sensitivity must be positive")
    rho_total = zcdp_rho_from_dp(epsilon, delta)
    if noise_multiplier is None:
        # rho_total = R / (2 sigma^2)  =>  sigma = sqrt(R / (2 rho_total))
        sigma = math.sqrt(rounds / (2.0 * rho_total))
    else:
        sigma = float(noise_multiplier)
    per_round_rho = 1.0 / (2.0 * sigma * sigma)
    achieved_rho = rounds * per_round_rho
    achieved_epsilon = dp_from_zcdp(achieved_rho, delta)
    return ZcdpBudget(
        rho_total=achieved_rho,
        epsilon=achieved_epsilon,
        delta=delta,
        rounds=rounds,
        per_round_rho=per_round_rho,
        per_round_sigma=sigma,
    )


def as_dict(budget: ZcdpBudget) -> dict:
    return {
        "accountant": "zCDP (Gaussian mechanism, even per-round composition)",
        "target_epsilon": budget.epsilon,
        "delta": budget.delta,
        "rounds": budget.rounds,
        "per_round_rho": budget.per_round_rho,
        "per_round_sigma": budget.per_round_sigma,
        "achieved_rho_total": budget.rho_total,
        "achieved_epsilon": budget.epsilon,
        "note": "The target epsilon is the total composed budget; the per-release epsilon is larger (noisier per round).",
    }
