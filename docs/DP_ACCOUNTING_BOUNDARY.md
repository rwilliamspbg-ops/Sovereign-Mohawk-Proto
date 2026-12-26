# DP Accounting Boundary — PR #734 / r734 `achieved_epsilon`

**Status:** 2026-12-25. This page is the claim boundary for the zCDP numbers
emitted by `benchmarks/cifar10_byzantine/dp_composition.py` and recorded in the
r734 artifacts. It is a relabeling/boundary document, not a formal proof of an
`(epsilon, delta)` guarantee.

## What `achieved_epsilon` is

`achieved_epsilon` is the total `(epsilon, delta)` value obtained by:

1. converting the target `(epsilon, delta)` to zCDP rho via
   `rho = (sqrt(log(1/delta) + epsilon) - sqrt(log(1/delta)))^2`;
2. splitting rho evenly across the configured number of rounds;
3. applying the q^2 Poisson-subsampling amplification factor
   (`rho_round_eff = q^2 / (2 sigma^2)`);
4. converting the achieved total rho back to epsilon with
   `epsilon = rho + 2 sqrt(rho log(1/delta))`.

It is a **derived budget**, not an empirical measurement and not a formal
`(epsilon, delta)` proof. The name is retained for schema compatibility; new
consumers should treat it as `achieved_epsilon_zcdp_derived`.

## What is exact, and what is asymptotic/leading-order

- The Gaussian zCDP identity `D_alpha = alpha * Delta^2 / (2 sigma^2)` and the
  even-composition sum are exact under the stated scalar Gaussian model.
- The zCDP-to-`epsilon` conversion is an exact algebraic identity for the
  stated rho and delta.
- The Poisson-subsampling factor `q^2` is **exact at q = 1** (no amplification)
  and the **leading-order term for small q**; it is a standard bound, not an
  exact equality for arbitrary q. The harness records
  `amplification_factor` and `amplification_formula` so this is auditable.
- The sensitivity denominator is `C / n_used` for a mean over `n_used` clipped
  updates (`dp_composition.per_round_noise_std`). The harness budget calculation
  uses the **expected** selected count, `C / max(round(q * n_clients), 1)`, while
  the realized noise uses the actual `n_used`. These are different denominators;
  where `n_used > expected_selected`, the realized noise is lower than the
  budgeted noise. A valid per-release DP claim therefore requires a fixed,
  data-independent participation denominator (or a conservative bound using the
  minimum possible `n_used`), not the observed Multi-Krum keep-set.

## Multi-Krum / data-dependent selection

Multi-Krum selection is data-dependent. The fixed-participation
`2C/n` (replace-one) / `C/n` (add-remove) mean sensitivity does **not** transport
to a data-chosen keep-set: changing one update can reorder scores and change the
selected set, so the selector's sensitivity is not `O(C/n)`. The benchmark's
`full_stack` / `multikrum_dp` configurations combine Multi-Krum with DP noise;
under the documented accounting they are **not** a valid DP guarantee unless the
selector is fixed or the whole Multi-Krum output is wrapped with the conservative
`2C` sensitivity. See `docs/DP_SENSITIVITY_MULTIKRUM.md` and
`docs/DP_RELEASE_BOUNDARY.md` §4. The DP budget recorded for those runs is an
accounting artifact under the stated model, not a privacy proof for the
data-dependent selector.

## FEMNIST utility-limit adjacency

The r734 FEMNIST run is a reduced-scale 16k-parameter run on a 62-class leaf
split. Its clean baselines are approximately **4.47% best / 0.64% final** for
`baseline_fedavg_clean`, and the non-DP Byzantine controls reach about
**5.2–5.5%**. The practical clean-accuracy ceiling for this reduced FEMNIST
configuration is therefore around **5%**. Any DP utility claim at this scale
must be read next to that ceiling: a drop from 5.5% to 0.38% is a feasibility
result for the q=1/no-amplification Multi-Krum configuration, not a measurement
of a DP mechanism's utility cost, and a 5.52% q=0.1 FedAvg result is not evidence
that epsilon=0.5 is safe for the q=1 configuration. The artifact's skipped rounds
(35/50 for the q=1 Multi-Krum run) and co-varying clipping/keep-set effects mean
the collapse is scoped to that configuration, not to the budget in general.

## Required wording in new claims

New docs, READMEs, or JSON consumers must not state `exact epsilon`,
`epsilon is exact`, or that `achieved_epsilon` is an exact guarantee. Use one
of:

- “zCDP-derived total budget; q^2 is exact at q=1 and leading-order for small q;
  sensitivity denominator and Multi-Krum assumptions are in
  `docs/DP_ACCOUNTING_BOUNDARY.md`.”
- “Approximate/asymptotic accounting; not a formal (epsilon, delta) proof.”

The claim lint `scripts/ci/check_dp_epsilon_claims.py` enforces the forbidden
affirmative wording across root/docs/benchmark markdown and the emitting
benchmark code, requires the markers above to stay in this page,
`dp_composition.py`, and `harness.py`, and runs in CI through
`check_claim_boundary_enforcement.py`. Historical captured artifacts keep
their original fields; read them under this boundary, not as exact claims.
