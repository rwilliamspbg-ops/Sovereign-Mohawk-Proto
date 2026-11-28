# Multi-Krum selection bias: obstruction to supplying the convergence hypothesis

**Outcome:** documented obstruction, not a proved bias bound. This is a negative
result about what the current hypotheses license, not a claim that convergence
is false.

## The gap

Row 16's `multikrum_convergence_ae` assumes exact unbiasedness
`E[ĝ | F_t] = ∇θ_t`. Row 43's `biased_multikrum_convergence_ae` replaces it with
a quantitative condition `∑ η_t β_t² < ∞`, where
`β_t = ‖E[mkAggregate | F_t] − ∇θ_t‖`, but explicitly does **not** assert that
the Go/Lean Multi-Krum rule satisfies any particular `β`
(`proofs/FORMAL_TRACEABILITY_MATRIX.md`, row 43 Notes;
`proofs/LeanFormalization/MultiKrumConvergenceBias.lean`). The machine-checked
control `constant_bias_not_summable` shows a constant nonzero bias breaks the
summability condition; it does not supply a bias bound.

## Why selection cannot be unbiased in general

Krum selects a candidate as a function of the realized gradient values. Write
`S` for the selected index and `g_i = ∇F(θ) + ξ_i` for honest gradients with
`E[ξ_i] = 0`. Conditioning on `S = i` is conditioning on an event determined by
the `ξ_j`; `E[g_S | F_t] = ∇F(θ) + E[ξ_S | F_t]` is therefore not generally
`∇F(θ)`. Neither the separation model of row 19 nor the guard arithmetic of
rows 1/17 constrains `E[ξ_S | F_t]`.

Concrete finite illustration (not machine-checked here; included as an
obstruction witness, not as a theorem): take four candidates with honest values
`+a` and `-a` symmetric about zero and one Byzantine value at `0`, with Krum
parameter `k = n - f - 2 = 1`. If two honest values are `+a` and one is `-a`,
the `+a` candidate has nearest-neighbour score `a²` while the `-a` candidate's
score is `5a²`; selection picks `+a`. With the mirrored counts it picks `-a`.
The conditional selected mean is therefore `+a` or `-a` according to the
realized majority, although each honest gradient is zero-mean. A bound in terms
of the honest variance alone cannot distinguish these two realizations.

The separation model bounds *distances* between honest and Byzantine points; it
does not bound the conditional expectation of the selection indicator against
the noise. Translating a distance separation into a bias bound would require an
additional hypothesis on the noise distribution (e.g. bounded, symmetric and
independent of the selection statistic). No such hypothesis is present in the
Lean development or in the Go runtime, so adding it would be a new model
assumption, not a derivation.

## What was attempted and what is missing

1. Checked the existing convergence theorem and its controls: the bias condition
   is a hypothesis, and the only machine-checked negative control is
   `constant_bias_not_summable`.
2. Checked row 19's separation statement
   (`neighborScoreReal_minimizer_in_honest_or_near`): it identifies honest or
   Near winners, but says nothing about the *expectation* of the selected
   aggregate conditional on the filtration.
3. Searched the pinned Mathlib for a ready-made selection-bias lemma; none
   applies. A bound would need a finite-sample concentration result for a
   data-dependent selection statistic, which is not in scope at this pin.

## Honest conclusion

Do **not** claim `β_t` is bounded by honest variance or by the separation
margin. Keep row 43's theorem conditional on `β`, keep row 16's unbiasedness
hypothesis flagged as unsupplied, and treat the empirical selection-bias
estimate requested by WS4 as future work. A Go empirical test would be labelled
`empirical` and would not discharge the Lean hypothesis.

TODO(citation): a reference for data-dependent selection bias in robust
aggregation would be needed before asserting any quantitative bound; none is
claimed here.
