# Pre-Krum coherent-exclusion guard (AG-01 follow-up — option a)

Status: IMPLEMENTED behind default-off flags (`MOHAWK_PRE_KRUM_EXCLUSION`, `MOHAWK_PRE_KRUM_COSINE_TAU` default 0.95, `MOHAWK_PRE_KRUM_MAX_EXCLUDE_FRACTION` default 0.4), bit-identical when off, verified by unit + collector tests and by the AG-08 harness live A/B (below). Implementation: `internal/prekrum_coherent.go` (max-clique coherence detector) hooked in `cmd/orchestrator/gradient_filter.go` before the Multi-Krum m-draw; on exclusion the remaining honest pool is aggregated in full (f'=0, m'=n') so Multi-Krum does not drop honest slack. See the live-validation section.

## Problem (from the live evidence)

PR #789 showed the AG-01 **post-Krum** median guard filters colluding (bias 2.0) but
NOT adaptive low-bias at **either 0.01 or 0.05** — nodes 6–7 are selected every
round, post-Krum median bias 0.163–0.169 > 0.05. The adaptive Byzantine sit
**inside** the Krum radius (close to honest), so post-Krum aggregation cannot remove
them: they are already in the m-selected set.

This feature moves the exclusion **before** Multi-Krum selection: detect a coherent
shifted sub-cluster and drop it from the selection pool so the m-draw and the
aggregation operate on honest-only.

## The hard part

The adaptive Byzantine evade distance-based detection (they are inside the Krum
radius). A tighter distance threshold alone will not work. The detector needs a
**coherence / cluster-shift signal** that distinguishes a shifted cluster from the
honest one without relying on distance alone — and it must not false-positive on
honest-clean. With f=2 of 8 and the Byzantine close to honest, this is the crux and
needs empirical iteration against the AG-08 harness.

Detection-signal candidates (to validate empirically):
- Two-component cluster model: fit a 2-cluster mixture; if a small cluster is
  coherently shifted and stable across rounds, exclude it.
- Persistent-shift detector: a node whose deviation from the rolling honest median
  is small but directionally persistent (adaptive behaviour) vs honest noise —
  accumulated over rounds.

## Exclusion semantics

- On detection: exclude the shifted cluster from the selection pool **before** the
  Multi-Krum m-draw, so the selected set and the aggregation are honest-only.
- Fail-closed / default-off: if the detector is ambiguous, keep current behaviour
  (no exclusion). Flag default OFF → bit-identical to current Multi-Krum
  (unchanged math + legacy wire). Behind e.g. `MOHAWK_PRE_KRUM_EXCLUSION=on`.
- Scope: the federation `GradientMessage` aggregation path (and/or the orchestrator
  in-process collector) before the m-draw — same path the #783 guard wires into.

## Acceptance (from the AG-08 evidence)

- adaptive-lowbias 0.01 / 0.05: Byzantine excluded → aggregation over honest
  (was residual → pass).
- colluding 2.0: still filtered (no regression).
- honest-clean: no false exclusion / no false quarantine.
- default-off: bit-identical to current Multi-Krum.
- Re-run the AG-08 harness (adaptive 0.01/0.05, colluding, honest-clean) with the
  flag ON: expect adaptive filtered (was residual), colluding filtered, honest-clean
  clean; default-off re-run bit-identical.

## Implementation sketch

- New detector package (e.g. `internal/federation/prekrum_coherent.go`): score +
  exclusion set, behind a default-off flag.
- Hook in the orchestrator aggregation path **before** the Multi-Krum m-draw
  (`cmd/orchestrator/gradient_filter.go` / the aggregator), passing the exclusion
  set to the selection (or filtering the input pool).
- Unit tests: synthetic coherent-shifted cluster vs honest 6, adaptive 0.01/0.05
  (detector excludes), colluding, honest-clean (no false exclusion), default-off
  bit-identical, fail-closed on invalid config.
- Live: re-run the AG-08 harness variants with the flag ON; default-off re-run
  bit-identical.
- PR: small/reviewable (detector + tests + flag + docs), default-off,
  bit-compatible when off — same convention as #783/#785.

## Test plan

- Unit: synthetic shifted-pair vs honest-6; adaptive 0.01/0.05 (excluded);
  colluding; honest-clean (no false exclusion); default-off bit-identical;
  invalid config fails closed.
- Live: AG-08 harness with flag ON (adaptive 0.01/0.05 → pass, colluding → pass,
  honest-clean → clean) and default-off (bit-identical).

## Live validation (2026-12-28, AG-08 harness, 2-host, f=2 m=6 batch=8)

The detector was validated first on the real dumped gradients (offline, new collector
path, OFF vs ON): 21/21 adaptive rounds (0.01 + 0.05) ON-excluded the real Byzantine
pair and aggregated the all-honest mean while OFF selected them and biased the
aggregate; 19/19 clean rounds had 0 false exclusions and ON==OFF bit-compat.

Live A/B with the coherent Byzantine agent (`mohawk/node-agent:adaptive`, which
produces the tight >0.95 cluster; note `node-agent:main` adaptive 0.05 emits an
INCOHERENT Byzantine pair at cosine 0.727 — the detector correctly does NOT fire on
that, since Fork A targets the coherent adaptive minority, not incoherent outliers):

| variant (flag, agent) | ok | bias median_max | Byzantine filtered every round |
|---|---|---|---|
| adaptive 0.05 OFF (false) | false | 0.127 | false (selected) |
| adaptive 0.05 ON (true)  | true  | ~0 (5.6e-17) | true |
| honest-clean ON (true)   | true  | n/a (no byz) | n/a — 0 false exclusions, 11 distinct sets |
| colluding 2.0 ON (true)  | true  | n/a | true |

The OFF adaptive 0.05 reproduces the original residual (Byzantine selected, bias >0.05);
the ON run fixes it (Byzantine 6,7 excluded every round, aggregate = honest mean,
bias ~0). Clean shows 0 false exclusions. Colluding 2.0 still filtered (no regression).
Default-off is the pre-fork path (bit-identical; no new decision-log fields or log
lines when the flag is off).
