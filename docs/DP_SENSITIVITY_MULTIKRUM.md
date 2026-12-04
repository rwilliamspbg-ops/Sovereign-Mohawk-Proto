# Sensitivity and Data-Dependent Multi-Krum

**Status:** design analysis for the `feat/dp-wiring-spike` branch. It derives the fixed-participation sensitivity bound, shows why data-dependent selection invalidates the simple `2C/n` bound, and recommends the v1 path and the analyzed DP-robust alternative. It is not a formal proof of Multi-Krum's privacy properties; it establishes why the standard bound cannot be transported to Multi-Krum and gives safe alternatives.

**Non-claims.** This document does not claim that the existing Multi-Krum aggregation path is DP. It does not claim that the fixed-partition median-of-means alternative has been implemented or audited; it gives the sensitivity argument and the parameters needed to implement it. The DP release helper `internal/dpwire` rejects data-dependent selection and implements only the fixed-participation path.

---

## 1. Setup

Let a client's raw update be `g_i`, and let `clip(g) = g * min(1, C/||g||)` be the per-update L2 clip to bound `C`. Every clipped update satisfies `||clip(g_i)|| <= C`.

Define the **fixed-participation mean** over a roster of `n` slots:

```
Q(D) = (1/n) * sum_{i=1..n} clip(g_i)
```

where a missing slot contributes zero and `n` is a protocol constant, not the number of clients that happened to respond. The **sum** variant is `S(D) = sum_i clip(g_i)` with no denominator.

Neighboring datasets use one of two adjacencies:

- **Replace-one:** `D` and `D'` differ in exactly one slot (one client's update is replaced by another). Both have the same roster size `n`.
- **Add/remove:** `D` and `D'` differ by one client's update being present or absent. Under the fixed-denominator convention, the absent slot contributes zero, so the query still divides by `n`.

The L2 sensitivity of a query `Q` is `max_{D~D'} ||Q(D) - Q(D')||`.

---

## 2. Fixed-participation sensitivity derivation

### 2.1 Replace-one mean

`D` and `D'` differ only in slot `j`. Then

```
Q(D) - Q(D') = (clip(g_j) - clip(g_j')) / n
```

and both clipped updates have norm at most `C`, so

```
||Q(D) - Q(D')|| <= (C + C) / n = 2C / n.
```

This is tight: choose `clip(g_j) = C*u` and `clip(g_j') = -C*u` for a unit vector `u`; the difference is exactly `2C/n * u`.

### 2.2 Add/remove mean

Under the fixed-denominator convention, adding a client changes one slot from zero to `clip(g_j)`:

```
Q(D) - Q(D') = clip(g_j) / n,   ||...|| <= C/n.
```

Tight with `clip(g_j) = C*u`.

### 2.3 Sum variant

```
||S(D) - S(D')|| <= 2C  (replace-one),  <= C  (add/remove).
```

The sum sensitivity does not depend on `n` at all. This is why the sum is the safe fallback when participation cannot be pinned.

| Release | Replace-one | Add/remove |
|---|---|---|
| Mean, fixed `n` | `2C/n` | `C/n` |
| Sum | `2C` | `C` |

### 2.4 What the bound requires

The `2C/n` bound is valid only when all of the following hold:

1. `n` is fixed and known, and the denominator is `n` even when some slots are missing (missing = zero).
2. Every update is clipped to `C` before the query.
3. The averaging weights are fixed (`1/n` per slot); no data-dependent weighting.
4. The averaging set is fixed before seeing the updates, or its membership is independent of the update values. Missing slots with a fixed roster satisfy this because the slot values are bounded and the denominator is fixed; a data-dependent *selection of slots* does not.
5. The released value is the only release derived from the same data (no separate release of norms, selection counts, or per-client updates that would break the composition).

If any of these fails, the bound must be rederived with the actual query.

---

## 3. Why data-dependent participation breaks the bound

If the denominator is the observed count `n(D)` rather than a fixed roster size, the query is

```
Q(D) = (1/n(D)) * sum_{i in S(D)} clip(g_i)
```

and `n(D)` is a function of the data. The standard proof no longer applies: changing one client can change both the numerator and the denominator, and the denominator's change is not bounded by `C/n` because `n` itself can jump.

**Counterexample (illustrative, not a neighboring dataset).** Suppose the roster has 1000 slots. In dataset `D`, all 1000 slots respond: one has update `C*u` and 999 are zero, so `Q(D) = C*u/1000`. In dataset `D'`, only 2 slots respond: the same `C*u` and one zero, so `Q(D') = C*u/2`. This is not a replace-one/add-remove neighboring pair — it changes 998 slots — and is included only to show the magnitude of the error when an observed count is used as the denominator. The formal point is that `n(D)` is data-dependent: an observed `n` cannot be plugged into the fixed-roster bound. The output changes by approximately `0.499*C*u`, while the `2C/n` bound evaluated at the observed large `n=1000` is `0.002*C`; the bound understates the sensitivity by a factor of about 250. If `n` can vary from 2 to 1000, any bound using a single observed `n` is unsafe; the safe worst case is the mean of a set of norm at most `C` against another such mean, i.e. `2C` under replace-one and `C` under add/remove, independent of `n`.

The same failure occurs when participation is determined by a data-dependent filter: an age/validity threshold, a Byzantine screen, a top-k utility cutoff, or a buffered window that keeps the last N inputs. The filter's output (which slots are included) is itself a function of the data. Even if the final mean is clipped, the selection is not accounted. The fixed-roster convention avoids this by making the slot set constant and the missing slots zero; the operator must actually pin `n` and the slot-to-client mapping.

**Operational rule.** If the protocol cannot guarantee a fixed roster size and a fixed slot mapping, use the sum (sensitivity `2C`/`C`) or an analyzed robust alternative with a fixed partition. Do not divide by the observed count.

---

## 4. Why data-dependent Multi-Krum invalidates the simple `2C/n` bound

Multi-Krum (as implemented in `internal/multikrum.go`) does the following:

1. Compute all pairwise squared L2 distances.
2. For each update `i`, score it by the sum of the `n-f-2` smallest squared distances to the other updates.
3. Select the `m = n-f-2` updates with the smallest scores.
4. Return the mean of the selected updates.

The selected set `S(D)` is a function of the update values, including the update being replaced. Under a one-client replacement, the distances to the replaced update change, every score that includes that distance can change, the ranking can change, and `S(D)` and `S(D')` can differ substantially (they are not required to overlap). The released value is

```
Q_MK(D) = (1/m) * sum_{i in S(D)} clip(g_i).
```

The coefficients are `1/m` for selected slots and `0` for unselected slots, and the indicators depend on `D`. The standard sensitivity proof for a fixed linear combination does not apply because replacing one input changes the coefficients of many other inputs, not only the replaced one. The best general bound is obtained by bounding the two means independently:

```
||Q_MK(D) - Q_MK(D')|| <= ||mean_S|| + ||mean_S'|| <= C + C = 2C
```

because each selected update has norm at most `C`, so each mean has norm at most `C`. Under add/remove the same argument gives `C`. These bounds are independent of `n`, `m`, and `f`; the `2C/n` bound is not justified for Multi-Krum.

The bound is worst-case, not tight for a particular Multi-Krum run, but that is the point: without a Multi-Krum-specific stability analysis, the defensible sensitivity is `O(C)`, not `O(C/n)`. A small change in one update can reorder scores and change the selected set, so the query is discontinuous in the data and local-sensitivity arguments do not yield a `1/n` factor.

Additional problems specific to the current implementation:

- **The selected count is data-dependent too.** `m = n-f-2` depends on `n`; if `n` is data-dependent, both the set and the count vary. The code computes `f = floor(ByzantineToleranceFrac*n)` and decrements it until `n > 2f+2`, so even `f` is data-dependent.
- **Async mode mixes rounds.** `flushAsync` aggregates gradients from multiple rounds within a staleness window; the "participation" is a union across rounds and is not a per-round fixed roster.
- **Selection metadata can leak.** The current code logs selected counts and scores (not indices), but any deployment that logs indices, per-client selection flags, or per-round participation adds another release whose sensitivity is not accounted. The mean alone is not the only output.
- **Robustness is not privacy.** Multi-Krum's Byzantine tolerance is a worst-case guarantee over adversarial updates; DP is a worst-case guarantee over neighboring datasets. A rule can be robust and non-private (Multi-Krum is the standard example) or private and not robust (the fixed mean). The properties are independent.

**What clipping does and does not buy.** Clipping bounds each update by `C`, which is necessary for the `O(C)` sensitivity of the selected mean. It does not make the selector fixed, so it does not restore `2C/n`. Adding noise calibrated to `2C/n` to the Multi-Krum mean leaves the selector's data dependence unaccounted: the noise covers the mean's value, not the fact that the mean is taken over a data-chosen set.

---

## 5. Numeric illustration

Take `C = 1`, replace-one adjacency, target `epsilon = 8`, `delta = 1e-5`. The simple Gaussian mechanism bound is `sigma = delta_q * sqrt(2 ln(1.25/delta)) / epsilon`, with `sqrt(2 ln(1.25/1e-5)) ~= 4.845`.

| Query | Sensitivity | Noise sigma (per coordinate) |
|---|---|---|
| Fixed-participation mean, `n = 1000` | `2C/n = 0.002` | `~0.00121 C` |
| Fixed-participation sum | `2C = 2` | `~1.21 C` |
| Multi-Krum selected mean, safe wrapper | `2C = 2` | `~1.21 C` |
| Fixed-partition median-of-means, `k = 10` groups | `2Ck/n = 0.02` | `~0.0121 C` |

The fixed-mean noise is 1000x smaller than the Multi-Krum safe wrapper for the same `C` and target. That is the utility price of the data-dependent selection: either accept the much larger noise (and still avoid releasing selection metadata), or change the selection rule to a fixed-partition design.

The median-of-means row uses `k` groups of size `n/k`; one client changes one group mean by at most `2C/(n/k) = 2Ck/n`, and the coordinate-wise median of the group means moves by at most that amount, so the sensitivity is `2Ck/n` (replace-one) or `Ck/n` (add-remove). Byzantine robustness holds if fewer than `k/2` groups are Byzantine and the partition is fixed and independent of the update values. The cost is a factor of `k` more noise than the plain fixed mean; the benefit is tolerance to up to `f < k/2` Byzantine groups.

---

## 6. Recommendation

### 6.1 v1 authoritative path: fixed participation, no data-dependent selection

Use the `internal/dpwire` fixed-participation mean (or sum when the roster cannot be pinned), with:

- per-update clipping to `C`;
- a fixed roster size `n` and fixed slot mapping (missing slots zero), or the sum with no denominator;
- Gaussian or Poisson-sampled-Gaussian noise calibrated to `2C/n` (mean) or `2C` (sum), replace-one; use add-remove only if the adjacency is genuinely add/remove and the roster convention supports it;
- one ledger record per release, fail-closed budget, no release without a committed record;
- no Multi-Krum, top-utility, norm trimming, adaptive quorum, or async round mixing on the DP path.

This is the only path in the spike for which a DP claim is supported by the derived bound. The code enforces the selection restriction by rejecting `SelectionMultiKrum` and by treating any non-`SelectionNone` step as invalid.

### 6.2 If Byzantine robustness is required: analyzed fixed-partition median-of-means

Partition the fixed roster into `k` fixed groups of size `n/k` by a rule independent of the update values (for example, a hash of the fixed client slot index). Compute each group mean (fixed denominator `n/k`), then release the coordinate-wise median of the `k` group means, with Gaussian noise calibrated to `2Ck/n` (replace-one) or `Ck/n` (add-remove). The median is robust to up to `f < k/2` Byzantine groups; the sensitivity analysis is in Section 5. Do not release the group means or the assignment of clients to groups if either is data-dependent; the partition must be fixed/public. This is the recommended path if the product requires Byzantine tolerance while retaining a DP claim. It has not been implemented in this spike; the sensitivity derivation and the parameters are the deliverable for the follow-up implementation and test.

### 6.3 If Multi-Krum must be kept: conservative DP wrapper, with explicit non-claims

If the product insists on Multi-Krum, the only defensible DP wrapper is to treat the entire Multi-Krum output as one query with sensitivity `2C` (replace-one) or `C` (add-remove), add noise at that scale, and **not** claim `2C/n`. Document that the bound is worst-case over the selector, that the selected indices and any selection-dependent metadata must not be released, and that the utility is poor (noise of order `C` against a mean of order `C`). This is DP-valid for the released mean under the clipping assumption, but it is not the efficient fixed-participation path and it does not make the existing un-noised Multi-Krum code DP.

### 6.4 What not to do

- Do not apply Multi-Krum and then divide by the observed selected count with noise at `2C/n`.
- Do not describe Multi-Krum as "DP because updates are clipped." Clipping bounds each update; it does not fix the averaging set.
- Do not use the streaming async path (mixed rounds) or the pyapi admission filters as part of a fixed-participation DP query without modeling the selection and the denominator.
- Do not release the selected indices, per-client selection scores, or per-round participation as free metadata; each is an additional release.

---

## 7. Test and implementation follow-ups

1. `internal/dpwire` tests cover fixed `n` with missing slots, both adjacencies, mean/sum modes, one ledger record, budget fail-closed, and rejection of `SelectionMultiKrum`.
2. Add a test that a data-dependent selector (top-k by norm) produces a different selected set under a one-client replacement and that the DP releaser rejects the resulting configuration; this documents the boundary in executable form.
3. If the median-of-means alternative is implemented, add a sensitivity test with a fixed partition and a synthetic Byzantine group, plus a test that the partition is independent of the update values (for example, permute client order and verify the partition is stable).
4. Add a production monitor that alerts when the observed roster count deviates from the pinned `n`; a deviation may be legitimate (missing slots) but a change in the slot mapping or denominator is a policy violation.
5. Re-run the sensitivity derivation if the aggregation rule changes (weighted means, hierarchical grouping, or a different clipping norm); the bound is query-specific.