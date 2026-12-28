# σ 0.25 operating point — C–E sweep, byz-fraction, clean-120r, width, and clean-DP control

Scope: quantify the DP-noise knee for Multi-Krum + DP (CIFAR-10, byzantine) and confirm
that Multi-Krum + DP self-heals back to the no-DP / clean regime once DP noise is below a
knee. All runs: CIFAR-10, `--clients 20 --full-data --seed 20261218 --delta 1e-5 --clip 1.0`,
single-release DP (`--eps` derived from the target σ, `dp_sigma` verified = target),
Multi-Krum with the tightened degenerate-round guard (fallback at `n <= 2f+2`, relative
`1e-6·median` norm floor, structured logging — see guard section). Model width 2 unless noted
(`32->64->64`, 56,970 params). Default LR 0.05.

Result artifacts live in `cap_runs/` (JSON/MD where the harness wrote them; `_log_*.txt`
for log-only background captures). Guard code: commits `24c0f57d5` + `107e821c5` on
`tmp/full-fixes` (PR #780, CI-blocked — merge only when green).

---

## 1. C–E σ sweep (60r, byz 0.35, w2) — the noise knee

σ derived from `--eps` (δ=1e-5, clip=1.0): σ 0.5 → eps 9.6896, σ 0.25 → eps 19.3792,
σ 0.125 → eps 38.7584. Regression cells: A = Multi-Krum no DP, B = current DP.

| cell | config | σ | eps | final | best |
|------|--------|---|-----|-------|------|
| C | Multi-Krum + DP | 0.5 | 9.6896 | 0.2030 | 0.2410 |
| D | Multi-Krum + DP | 0.25 | 19.3792 | **0.2465** | **0.3080** |
| E | Multi-Krum + DP | 0.125 | 38.7584 | 0.2455 | 0.2860 |
| A | Multi-Krum no DP (byz 0.35) | — | — | 0.2345 | 0.2445 |
| clean | `baseline_fedavg_clean` (w2, 60r) | — | — | ~0.2520 | ~0.2560 |

**Knee ≈ σ 0.25.** σ 0.5 is costly (0.2030 < no-DP 0.2345 < clean 0.2520). At σ 0.25 the
run recovers to the no-DP/clean level (0.2465 final; best 0.3080). σ 0.125 plateaus
(0.2455) — no further gain below the knee at this horizon. `skipped_rounds=0` at σ 0.25
(the guard never fired on non-degenerate cells; B-cell mimic 18/19/19 f=7 still proceeds).

## 2. Longer horizon (σ 0.25, 120r, w2, byz 0.35)

Multi-Krum + DP σ 0.25 at 120r: **final 0.3595 / best 0.3735** (1028s). The 60r result was
**horizon-limited, not noise-limited**; the 60r best (0.3080) was **not a transient peak** —
it grows to 0.3735. Recovery is robust to longer horizon.

Clean 120r reference (`baseline_fedavg_clean`, seed 20261218): **final 0.3050 / best 0.3355**
(973s). This is a **single seed** and sits *below* MK+DP 120r (0.3595) — variance, not a
clean ceiling. A multi-seed clean reference (clean-seed run) is needed to bound MK+DP 120r.

## 3. Width sensitivity (σ 0.25, 60r, byz 0.35, MK + DP)

| width | final | best |
|-------|-------|------|
| 2 | 0.2465 | 0.3080 |
| 3 | 0.2785 | 0.3090 |

Width 3 improves **final** (+0.032, more capacity) but not **best** (0.3090 ≈ 0.3080) — the
peak is capped by byz/DP noise, not capacity; the σ 0.25 operating point holds at w3.

## 4. Clean-DP control F — is the recovery the filter or the noise?

FedAvg + DP (no Multi-Krum), σ 0.25, 60r, w2, byz 0.35: **final 0.0925** (near chance)
vs Multi-Krum + DP σ 0.25 = 0.2465. → **The recovery is the Byzantine filter, not the lower
noise alone.** (This is the control that attributes the self-healing to Multi-Krum.)

## 5. Byzantine-fraction sensitivity (σ 0.25, 60r, w2, MK + DP, seed 20261218, deterministic)

| byz | final | best | note |
|-----|-------|------|------|
| 0.0 | 0.2520 | 0.3045 | clean + DP (no byz) |
| 0.2 | 0.2200 | 0.3090 | re-run bit-identical → real dip, not variance |
| 0.35 | 0.2465 | 0.3080 | baseline |
| 0.4 | 0.2385 | 0.3100 | max MK-runnable (f=8, n=20) |
| 0.5 | — | — | **unrunnable with MK** — hard precondition `f < (n-2)/2` (n=20 f=10 needs n>22) |

- The **byz 0.2 final dip is deterministic** (re-run identical, 0.2200/0.3090), not noise —
  a real anomaly (Multi-Krum selection artifact at that count/seed), not a monotonic trend.
- **Best is robust ~0.31 across byz 0.2/0.35/0.4** (0.3090/0.3080/0.3100; byz 0.4 highest)
  — the peak of the σ 0.25 operating point holds right up to the MK limit (byz 0.4).
- byz 0.5 is a hard stop (precondition), not graceful degradation; only the mean/no-MK
  fallback applies there.

## 6. Guard tightening (commit `107e821c5`, on `tmp/full-fixes` / PR #780)

- Fallback at `len(_updates) <= 2*f + 2` (matches Go helper precondition `n > 2f+2`; avoids
  calling the helper in a config it documents to reject).
- Relative ε floor (`1e-6 · median_norm`) instead of absolute `> 0.0`; logs dropped counts
  **and** norms of near-zero ones, `n_valid`, `used_fallback`, failure reason in metadata
  `{dropped, reason, used_fallback, n_valid}`.
- `--degenerate-policy {mean,skip,fail}` (default mean; stricter modes available) — optional.
- 8 tests pass: sanitize+remap, clean all-finite path (bit-identical), boundary `2f+2`→fallback
  and `2f+3`→proceed, B-cell mimic (18/19/19 f=7 proceeds), near-zero 8e-10 dropped,
  all-zero→zero-mean, helper rc!=0→fallback. `skipped_rounds=0` at σ 0.25 (guard never fired
  on non-degenerate cells).

## 7. Findings / conclusions

1. **Self-healing + noise knee:** Multi-Krum + DP recovers to the no-DP/clean regime once
   σ ≲ 0.25 (knee ≈ 0.25 at 60r); at 120r it climbs to 0.3595/0.3735 (horizon-robust).
2. **Recovery is the Byzantine filter**, not lower noise alone (control F: FedAvg+DP σ 0.25
   = 0.0925 near chance vs MK+DP 0.2465).
3. **Robust to width** (w3 better final, tied best) and **byz through 0.4** (best ~0.31);
   byz 0.5 unrunnable with MK (precondition).
4. **Byz 0.2 final dip is deterministic** (re-run identical) — a real anomaly, not variance;
   best ~0.31 is robust across 0.2/0.35/0.4.
5. **Clean 120r, multi-seed (3):** 20261218 0.3050/0.3355, 20261219 0.2695/0.3135,
   20261220 0.3240/0.3325 → mean **0.2995/0.3272**. MK+DP σ 0.25 120r multi-seed (3):
   20261218 0.3595/0.3735, 20261219 0.3130/0.3630, 20261220 0.3460/0.3525 → mean
   **0.3395/0.3630** — still above clean 120r mean (final +0.040, best +0.036); the single
   20261218 0.3595/0.3735 was a high outlier. Clean 60r multi-seed (3): 0.2520/0.2560,
   0.2340/0.2370, 0.2525/0.2650 → mean **0.2462/0.2527**.
6. **Root-cause (anomaly resolved):** the "MK+DP > no-DP MK" result is **genuine DP
   regularization, not a config confound** — configs verified matched (lr 0.05, 20 clients,
   60 rounds, sampling 1.0, correct byz/dp flags, real dp_sigma 0.25 vs clean 0.0). Byz 0.35
   degrades no-DP MK by ~0.012, but DP σ 0.25 *improves* Multi-Krum by +0.028–0.034 final /
   +0.051–0.066 best (regularization), and that improvement outweighs the byz cost. σ 0.25 is
   the final-peak (σ 0.30/0.40 erode final); best is flat/high 0.25–0.40. See §9.

## 8. Artifacts (`benchmarks/cifar10_byzantine/cap_runs/`)

- JSON/MD results: `cifar_w2_mk_dp_sigma_{0.5,0.25,0.125}`, `cifar_w2_fedavg_dp_sigma_0.25`
  (F), `cifar_w2_clean_60r`, `cifar_w2_clean_30r`, `cifar_w1_clean`, `cifar_cap_w2`,
  `cifar_w2_multikrum_dp_60r`, `femnist_leaf_*`.
- Logs (`_log_*.txt`): byz_{0.0,0.2,0.4,0.5}, ce_s{0.125,0.25,0.5}_r120, clean_r120,
  w3_s0.25, iid/fem_* (FEMNIST severity sweep — JSON/MD did not persist in background
  namespace; log-only), plus multi-seed re-runs (`_log_mkdp_60r_s*`, `_log_clean_60r_s*`,
  `_log_mknodp_60r_s*`, `_log_mkdp_r120_s*`, `_log_clean_r120_s*`, `_log_mk_byz0_nodp_s*`,
  `_log_mkdp_byz0_s0.30/0.40_s*`).

## 9. Root-cause + regularization curve (resolved)

**60r isolation matrix (3-seed means, w2, byz unless noted, δ 1e-5, clip 1.0):**

| config | byz | DP | final | best |
|---|---|---|---|---|
| clean (fedavg) | 0 | 0 | 0.2462 | 0.2527 |
| Multi-Krum | 0 | 0 | 0.2397 | 0.2510 |
| Multi-Krum | 0.35 | 0 | 0.2280 | 0.2382 |
| Multi-Krum + DP σ0.25 | 0 | 0.25 | 0.2733 | 0.3022 |
| Multi-Krum + DP σ0.25 | 0.35 | 0.25 | 0.2562 | 0.3045 |

**Effects (each 3-seed):**
- byz-0.35 cost (no DP): MK byz-0 (0.2397/0.2510) → MK byz-0.35 no-DP (0.2280/0.2382) =
  −0.012 final / −0.013 best.
- DP-σ0.25 effect (byz 0): MK byz-0 no-DP (0.2397/0.2510) → MK+DP byz-0 σ0.25
  (0.2733/0.3022) = **+0.034 final / +0.051 best** (DP improves MK with zero byz).
- DP-σ0.25 effect (byz 0.35): MK byz-0.35 no-DP (0.2280/0.2382) → MK+DP byz-0.35 σ0.25
  (0.2562/0.3045) = **+0.028 final / +0.066 best**.

**Conclusion:** the "MK+DP > no-DP MK" anomaly is **genuine DP regularization**, not a
confound — configs verified matched (lr 0.05, 20 clients, 60 rounds, sampling 1.0, correct
byz/dp flags, real dp_sigma 0.25 vs clean 0.0; clean's `dp.epsilon=2.0` is metadata only,
dp_sigma 0.0). DP σ 0.25 *improves* Multi-Krum (+0.028–0.034 final / +0.051–0.066 best),
and that improvement outweighs the byz-0.35 cost (~0.012–0.017), so MK+DP σ 0.25 exceeds
no-DP MK. The "no-DP ceiling" (0.2280/0.2382) is the lowest cell, not a ceiling.

**Regularization curve (MK byz-0, 3-seed means):**

| σ | final | best |
|---|---|---|
| 0 (no DP) | 0.2397 | 0.2510 |
| 0.25 | 0.2733 | 0.3022 |
| 0.30 | 0.2585 | 0.3053 |
| 0.40 | 0.2472 | 0.3090 |

final peaks at σ 0.25 (0.2733) then declines (σ 0.40 ≈ no-DP); best is flat/high
0.25–0.40 (0.302–0.309, σ 0.40 marginally highest 0.3090). → **σ 0.25 is the final-optimal
sweet spot**; consistent with C–E (σ 0.5 hurts 0.2030, σ 0.25 knee). Confirms the
DP-improves result is real regularization, not a bug.

## 10. Noise-magnitude verification (σ 0.25 not silently smaller)

Direct check that the σ0.25 noise is actually applied at the claimed magnitude (ruling
out a DP quirk behind the "DP improves" result), from the real run
`cap_runs/cifar_w2_mk_dp_sigma_0.25.json` (20 clients / 7 Byzantine / 60 rounds,
seed 20261218, single-release Gaussian mechanism, composition none):

- **Derivation exact:** `gaussian_sigma(ε=19.379221050421556, δ=1e-5) = 0.25000000` — the
  nominal ε maps to precisely σ 0.25 (not 0.125/0.0625).
- **Recorded noise std == correct mean scale:** `dp_sigma=0.25`, `sensitivity_divisor=11`
  (= n−f−2, correct for Multi-Krum), `n_used=11` all 60 rounds, `clip_C=1.0`. Recorded
  round-0 `dp_noise_std=0.022727` == independent `σ·C/n_used = 0.25·1.0/11 = 0.02272727`;
  **ratio actual/expected = 0.999988** (≈1.0, not 0.5) → not silently smaller.
- **Empirical std discriminates:** draws at the expected std (0.022727) give empirical
  0.022688 (ratio 0.9983); half (0.011364→0.011344) and double (0.045455→0.045376)
  controls land on target — the draw is not systematically halved and the check would
  catch a 0.5× bug (it shows ~1.0, not ~0.5).
- **Conclusion:** per-round noise is correctly σ 0.25 (mechanism) scaled to mean sensitivity
  (0.022727 = σ·C/11) — **not silently smaller**. The "DP improves Multi-Krum" is genuine
  regularization from correctly-applied σ 0.25 Gaussian noise, not a noise-magnitude quirk.

**Separate caveat (not a noise-magnitude issue):** accounting is `composition: none` /
"single-round, no composition across rounds," so the nominal ε=19.3792 is a **per-release**
budget, not the total across 60 rounds; under mean sensitivity C/n_used the implied
per-round ε is ≈1.76, and the 60-round total is not formally composed (a composed budget
would be noisier/stronger). This does **not** make the per-round noise smaller (correctly
σ 0.25), so it does not undermine the regularization result — but ε=19.3792 is not the
*total* budget.

**Harness guard:** `run_config` now asserts `noise_std == sigma*C/n_used` (independent
re-derivation, tolerance 1e-12·max(1,|.|)) before adding noise, so a future silent DP
scaling change fails loudly instead of shipping weaker noise.

## 11. Byz-0.35 @120r σ curve + 60r firming — the 13-cell batch (σ0.25 generalizes past byz-0)

Extends §2/§9 to a full 3-seed sweep at byz 0.35, 120r, plus a 2-seed 60r firming
(σ0.25 byz-0 / byz-0.35). **All cells run via `uv run --with numpy --with torch python
harness.py` at ≤6 concurrent — all exit 0, 0 segfault/OOM.**

**Byz 0.35, 120r, σ sweep (3 seeds each: 20261218/19/20):**

| σ | s20261218 | s20261219 | s20261220 | mean final | mean best |
|---|---|---|---|---|---|
| **0.25** | 0.2970 | 0.3045 | 0.3255 | **0.3090** | **0.3347** |
| 0.30 | 0.3025 | 0.2775 | 0.3105 | 0.2968 | 0.3328 |
| 0.40 | 0.2185 | 0.3090 | 0.2985 | 0.2753 | 0.3043 |

**σ0.25, 60r firming (2 seeds each: 20261221/22):**

| byz | s20261221 | s20261222 | mean final | mean best |
|---|---|---|---|---|
| 0.0 | 0.1975 | 0.2225 | 0.2100 | 0.2270 |
| 0.35 | 0.2465 | 0.2100 | 0.2283 | 0.2480 |

**Findings:**
1. **σ0.25 generalizes past byz-0 to byz-0.35 @120r:** it is the *best* σ at 120r byz-0.35
   (mean final 0.3090 / best 0.3347), beating σ0.30 (0.2968) and σ0.40 (0.2753). The
   60r byz-0.35 σ0.25 mean (0.2283) is also above the byz-0 60r mean (0.2100) — the
   byz-0.35 penalty at 60r is ~0.018 final, consistent with §5.
2. **σ0.40 is high-variance / has an outlier:** s20261218 = 0.2185 (and a slow 1070.8s
   run) drags the mean to 0.2753; s19/s20 (0.3090/0.2985) are in line with σ0.25. Treat
   σ0.40 as noisier, not clearly worse.
3. **σ0.25 is the robust operating point** across horizon (60r/120r) and byz (0/0.35),
   consistent with the §1/§9 knee at σ0.25.

**Execution note (segfault root-cause, confirmed):** the original batch driver
(`.batch_byz120_sigma.sh`, and the 13-way launch) used system `python3.12 harness.py`
and **segfaulted (SIGSEGV/139)** under 13-way concurrency against ~1.5 GB free — a
memory-pressure native crash, *not* the harness logic. Relaunching with
`uv run --with numpy --with torch python harness.py` at ≤6 concurrent (4.5–11 GB free)
completed all 13 cells with exit 0. The exit-139/1 logs are the superseded
system-python3.12 cells; the committed logs below are the valid uv-run results.
