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
5. **Clean 120r single seed (0.3050) is below MK+DP 120r (0.3595)** — single-seed variance,
   not a ceiling; a multi-seed clean reference (clean-seed run) is needed to bound MK+DP 120r.

## 8. Artifacts (`benchmarks/cifar10_byzantine/cap_runs/`)

- JSON/MD results: `cifar_w2_mk_dp_sigma_{0.5,0.25,0.125}`, `cifar_w2_fedavg_dp_sigma_0.25`
  (F), `cifar_w2_clean_60r`, `cifar_w2_clean_30r`, `cifar_w1_clean`, `cifar_cap_w2`,
  `cifar_w2_multikrum_dp_60r`, `femnist_leaf_*`.
- Logs (`_log_*.txt`): byz_{0.0,0.2,0.4,0.5}, ce_s{0.125,0.25,0.5}_r120, clean_r120,
  w3_s0.25, iid/fem_* (FEMNIST severity sweep — JSON/MD did not persist in background
  namespace; log-only).
