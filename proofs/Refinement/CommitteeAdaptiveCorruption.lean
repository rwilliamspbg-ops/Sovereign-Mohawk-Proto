import Mathlib

/-!
# Small model: adaptive committee-targeted corruption vs. static per-epoch bounds

Toy finite model with exact rational arithmetic. No probability library, no Go
code, and no claim about the deployed election: this records why the static
per-epoch numbers are not upper bounds on an adaptive adversary that conditions
on the elected committee and retries, and that the two static models differ, so
the choice of static model is load-bearing.

Explicit toy model:
* `N = 20` candidates, target committee size `k = 5`.
* A1: the adversary has a fixed pool of `b = 3` keys, no beacon or candidate-list
  control, and may wait for an epoch whose elected committee contains all 3 pool
  keys, then corrupt exactly those 3.
* Static uniform-subset model: each epoch's elected committee is a uniform 5-
  subset of the 20; the pool is a fixed 3-subset. Per-epoch probability that the
  elected 5 contains the pool is `C(17,2)/C(20,5) = 1/114`.
* Static i.i.d. Bernoulli model: each of the 5 committee nodes is Byzantine
  independently with `p = b/N = 3/20` (fixed committee, independent labels).
  `P(at least 3 of 5 Byzantine) = 42579/1600000 = 0.026611875`.
* Adaptive strategy: retry epochs until the elected 5 contains the pool, then
  corrupt those 3. Per-epoch success `1/114`; after `T` epochs the success
  probability is `1 - (1 - 1/114)^T`. After 100 epochs it exceeds `1/2` and
  exceeds both static per-epoch probabilities. As `T -> infinity` it tends to 1
  (standard geometric limit; not formalized here).

What this does NOT say: the runtime's VRF sortition is not the uniform-subset
model (row 51: verifiable pseudorandom approximation, no Lean instantiation); the
beacon process, the federation aggregation guard, and any Go-binary behavior are
out of scope. The Go demo `TestRow54AdaptiveCommitteeTargetedCorruption` finds a
favorable epoch on a fixed fixture (78 epochs) and is empirical, not this
theorem.

No `sorry`, no `axiom`, no `native_decide`.
-/

namespace CommitteeAdaptiveCorruption

def N : Nat := 20
def k : Nat := 5
def b : Nat := 3

/-- Number of k-subsets of an N-set: the static uniform-subset model's sample
space size. -/
def committeeCount : Nat := N.choose k

/-- Number of k-subsets containing a fixed b-subset: choose the remaining k-b
from the N-b candidates outside the pool. -/
def committeesContainingPool : Nat := (N - b).choose (k - b)

/-- Per-epoch fixed-pool probability that the elected committee contains the
whole adversary pool. -/
def poolPerEpoch : ℚ := (committeesContainingPool : ℚ) / (committeeCount : ℚ)

/-- Per-node Byzantine probability in the i.i.d. Bernoulli model, `b/N`. -/
def p : ℚ := (b : ℚ) / (N : ℚ)

/-- i.i.d. Bernoulli(p) per-node labels on a fixed committee of size k:
`P(at least b of k committee nodes are Byzantine)`. The coefficients are
`C(5,3)=10`, `C(5,4)=5`, `C(5,5)=1`. -/
def iidPerEpoch : ℚ :=
  (10 : ℚ) * p ^ 3 * (1 - p) ^ 2 +
  (5 : ℚ) * p ^ 4 * (1 - p) ^ 1 +
  (1 : ℚ) * p ^ 5

/-- Adaptive strategy success probability after T independent epochs: at least
one epoch in which the elected committee contains the whole pool. -/
def adaptiveSuccessAfter (T : Nat) : ℚ := 1 - (1 - poolPerEpoch) ^ T

theorem committeeCount_eq : committeeCount = 15504 := by
  decide

theorem committeesContainingPool_eq : committeesContainingPool = 136 := by
  decide

theorem poolPerEpoch_eq : poolPerEpoch = 1 / 114 := by
  rw [poolPerEpoch, committeesContainingPool_eq, committeeCount_eq]
  norm_num

theorem iidPerEpoch_eq : iidPerEpoch = 42579 / 1600000 := by
  norm_num [iidPerEpoch, p, N, b]

/-- The two static models give different per-epoch numbers for the same pool
size, so a proof that only uses a per-node marginal cannot determine the
committee-tail; the joint/adversarial choice is load-bearing. -/
theorem poolPerEpoch_lt_iidPerEpoch : poolPerEpoch < iidPerEpoch := by
  rw [poolPerEpoch_eq, iidPerEpoch_eq]
  norm_num

/-- After 100 epochs the adaptive retry has exceeded one half, while the static
per-epoch probabilities remain fixed below that. -/
theorem adaptiveSuccessAfter_100_gt_one_half : 1 / 2 < adaptiveSuccessAfter 100 := by
  rw [adaptiveSuccessAfter, poolPerEpoch_eq]
  norm_num

/-- The adaptive retry after 100 epochs also exceeds both static per-epoch
probabilities; neither static per-epoch number bounds the adaptive eventual
success. -/
theorem adaptiveSuccessAfter_100_gt_iidPerEpoch : iidPerEpoch < adaptiveSuccessAfter 100 := by
  rw [adaptiveSuccessAfter, iidPerEpoch_eq, poolPerEpoch_eq]
  norm_num

end CommitteeAdaptiveCorruption