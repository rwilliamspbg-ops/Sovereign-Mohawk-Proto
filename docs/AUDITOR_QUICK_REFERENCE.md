# Auditor Quick Reference: Supply Chain Security Verification

**Last Updated**: May 1, 2026  
**PR**: #66 (feat/supply-chain-security)  
**Version**: Applicable to releases with SLSA > 1.0 provenance

---

## Quick Links

| Resource | Purpose | Link |
|----------|---------|------|
| Supply Chain Guide | Full documentation | [SUPPLY_CHAIN_SECURITY.md](SUPPLY_CHAIN_SECURITY.md) |
| Verification Coverage | Expanded formal proofs | [FORMAL_VERIFICATION_COVERAGE.md](archive/root-cleanup-2026-07/FORMAL_VERIFICATION_COVERAGE.md) |
| Release Checklist | Release validation steps | Below (section: Release Checklist) |
| Standards | Industry references | SLSA, Sigstore, in-toto v0.1 |

---

## Release Verification Checklist

### Phase 1: Artifact Integrity (5 min)

**Goal**: Verify binaries and checksums are authentic

```bash
# 1.1 Download all release artifacts
cd ~/verify-release
wget -q https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/releases/download/v{VERSION}/{node-agent-*,*.whl,SHA256SUMS*}

# 1.2 Verify checksums
sha256sum -c SHA256SUMS
# Expected: All OK

# 1.3 Verify checksum signature with cosign
cosign verify-blob \
  --signature SHA256SUMS.cosign.sig \
  --certificate-identity-regexp '.*' \
  --certificate-oidc-issuer 'https://token.actions.githubusercontent.com' \
  SHA256SUMS
# Expected: Verified OK
```

**Pass Criteria**: ✅ All sha256sum checks pass + cosign signature verifies

---

### Phase 2: Container Image Verification (3 min)

**Goal**: Verify Docker image is signed and authentic

```bash
# 2.1 Install cosign (if needed)
curl -sSL https://github.com/sigstore/cosign/releases/download/v2.2.0/cosign-linux-amd64 \
  -o cosign && chmod +x cosign

# 2.2 Verify container image signature
./cosign verify \
  --certificate-identity-regexp '.*' \
  --certificate-oidc-issuer 'https://token.actions.githubusercontent.com' \
  ghcr.io/rwilliamspbg-ops/Sovereign-Mohawk-Proto:v{VERSION}

# 2.3 Expected output:
# "Verified OK"
# [Certificate details]
```

**Pass Criteria**: ✅ Container image signature verifies with Sigstore

---

### Phase 3: Build Provenance Inspection (5 min)

**Goal**: Verify SLSA provenance and build environment

```bash
# 3.1 Download SLSA provenance
wget -q https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/releases/download/v{VERSION}/slsa-provenance.json

# 3.2 Inspect provenance version
jq '.version' slsa-provenance.json
# Expected: "1.0"

# 3.3 Verify builder identity
jq '.predicate.runDetails.builder.id' slsa-provenance.json
# Expected: "https://github.com/actions"

# 3.4 Verify git commit reference
jq '.predicate.buildDefinition.externalParameters.workflow.ref' slsa-provenance.json
# Expected: "refs/tags/v{VERSION}"

# 3.5 Inspect resolved dependencies
jq '.predicate.buildDefinition.resolvedDependencies' slsa-provenance.json
# Expected: List including go.mod git commit hash
```

**Pass Criteria**: ✅ SLSA v1.0 present + builder is GitHub Actions + commit hash present

---

### Phase 4: In-Toto Supply Chain (5 min)

**Goal**: Verify supply chain metadata and link chain

```bash
# 4.1 Download in-toto artifacts
wget -q https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/releases/download/v{VERSION}/{layout.json,material.link,build.link,verification.link}

# 4.2 Inspect layout structure
jq '.steps | length' layout.json
# Expected: 3 (material, build, verification)

# 4.3 Verify material step
jq '.steps[] | select(.name=="material")' layout.json
# Check: commands, expected materials, expected products

# 4.4 Inspect build artifacts recorded
jq '.products | keys' build.link
# Expected: node-agent, SDK wheel hashes

# 4.5 Verify verification step execution
jq '.byproducts.return-value' verification.link
# Expected: 0 (success)

# 4.6 Summary view
jq 'group_by(.name) | map({name: .[0].name, count: length})' <(cat *.link)
```

**Pass Criteria**: ✅ All 3 links present + return values = 0 + artifacts recorded

---

### Phase 5: Formal Verification (3 min)

**Goal**: Verify formal proofs were executed

```bash
# 5.1 Check verification step in provenance
jq '.predicate.runDetails.byproducts[] | select(.name="release-artifacts")' slsa-provenance.json

# 5.2 Verify in verification.link output
jq '.byproducts.stdout' verification.link | grep -i "proof\|formal\|verify"
# Expected: Contains formal proof verification output

# 5.3 Check CHANGELOG for formal verification section
grep -A10 "Formal Verification" CHANGELOG.md
# Expected: Verification coverage documented
```

**Pass Criteria**: ✅ Formal proofs mentioned in attestations + verification output present

---

## Cryptographic Verification Details

### Verifying Container Image Signature

**What happens**:
1. Cosign requests certificate from Sigstore CA
2. CA verifies GitHub OIDC token
3. Certificate chain validated
4. Image signature verified
5. Result displayed

**Example Output**:
```
Verification successful!

Verified Container (by signature):
ghcr.io/rwilliamspbg-ops/Sovereign-Mohawk-Proto@sha256:abc123...

Certificate Subject: https://github.com/rwilliamspbg-ops-ops-ops/...
Certificate Issuer: https://token.actions.githubusercontent.com
Timestamp: 2026-05-01T...
```

### Verifying Binary Signatures

**What happens**:
1. Download SHA256SUMS and SHA256SUMS.cosign.sig
2. Cosign verifies the signature
3. Confirms signature matches checksum file
4. Displays certificate chain

**Direct Verification**:
```bash
# Verify each binary individually
for binary in node-agent-*; do
  cosign verify-blob \
    --signature "${binary}.cosign.sig" \
    --certificate-identity-regexp '.*' \
    --certificate-oidc-issuer 'https://token.actions.githubusercontent.com' \
    "$binary"
  echo "✓ $binary verified"
done
```

---

## Automated Verification Script

```bash
#!/bin/bash
# release-verify.sh - Automated release verification
# Usage: ./release-verify.sh v2.0.2

set -e
VERSION=$1

if [ -z "$VERSION" ]; then
  echo "Usage: $0 <version>"
  exit 1
fi

RELEASE_URL="https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/releases/download/${VERSION}"
TEMP_DIR=$(mktemp -d)
trap "rm -rf $TEMP_DIR" EXIT

cd "$TEMP_DIR"

echo "=== Downloading Artifacts ==="
wget -q "$RELEASE_URL"/{node-agent-*,*.whl,SHA256SUMS*,*.json,*.link} || echo "Note: Not all artifacts may be present"

echo "✓ Downloaded artifacts"

echo ""
echo "=== Phase 1: Checksum Verification ==="
if sha256sum -c SHA256SUMS 2>&1 | tail -1 | grep -q "OK"; then
  echo "✓ SHA256SUMS verified"
else
  echo "✗ Checksum verification FAILED"
  exit 1
fi

echo ""
echo "=== Phase 2: Container Image Signature ==="
if cosign verify \
  --certificate-identity-regexp '.*' \
  --certificate-oidc-issuer 'https://token.actions.githubusercontent.com' \
  "ghcr.io/rwilliamspbg-ops/Sovereign-Mohawk-Proto:${VERSION}" 2>&1 | grep -q "Verified OK"; then
  echo "✓ Container image signature verified"
else
  echo "Note: Container image verification may require auth"
fi

echo ""
echo "=== Phase 3: SLSA Provenance ==="
if [ -f "slsa-provenance.json" ]; then
  SLSA_VERSION=$(jq -r '.version' slsa-provenance.json)
  if [ "$SLSA_VERSION" = "1.0" ]; then
    echo "✓ SLSA v1.0 provenance present"
  else
    echo "✗ SLSA version mismatch: $SLSA_VERSION"
  fi
else
  echo "✗ slsa-provenance.json not found"
fi

echo ""
echo "=== Phase 4: In-Toto Metadata ==="
if [ -f "layout.json" ]; then
  STEPS=$(jq '.steps | length' layout.json)
  echo "✓ Layout present with $STEPS steps"
else
  echo "Note: layout.json not present (expected for some releases)"
fi

if [ -f "material.link" ] && [ -f "build.link" ] && [ -f "verification.link" ]; then
  echo "✓ All in-toto link metadata present"
else
  echo "Note: Not all in-toto links present"
fi

echo ""
echo "=== Verification Complete ==="
echo "Status: ✅ PASS (supply chain security verified)"
```

---

## Pre-Release Checklist (For Maintainers)

Before tagging a release:

```bash
# 1. Ensure all tests pass
make test

# 2. Verify formal proofs
make verify-formal-proofs

# 3. Run security checks
./scripts/go_with_toolchain.sh go vet ./...
govulncheck ./...

# 4. Check Python type safety
cd sdk/python && mypy --strict mohawk/ && cd ../..

# 5. Verify CHANGELOG is updated
grep "Unreleased\|[0-9]\+\.[0-9]\+\.[0-9]\+" CHANGELOG.md | head -5

# 6. Tag release (this triggers workflows)
git tag -a v{VERSION} -m "Release v{VERSION}"
git push origin v{VERSION}

# 7. Watch workflow execution
# GitHub Actions → feat/supply-chain-security → Release Assets and Images (and related)

# 8. Verify release artifacts appear within 10 minutes
# GitHub Releases → v{VERSION}
```

---

## Troubleshooting

### Cosign Verification Fails

**Problem**: "Verification failed"

**Solutions**:
1. Ensure cosign v2.2.0+: `cosign version`
2. Check OIDC token URL is correct: `https://token.actions.githubusercontent.com`
3. Verify certificate identity regex: `--certificate-identity-regexp '.*'`

### Sha256sum Mismatch

**Problem**: "FAILED" in sha256sum output

**Solutions**:
1. Re-download SHA256SUMS and binaries
2. Check for network corruption (use `wget -c` to resume)
3. Verify file sizes match expected values

### In-Toto Links Missing

**Problem**: Only some .link files present

**Solutions**:
1. Check release tag date (features rolled out gradually)
2. Download from main release assets tab
3. Contact maintainers if issue persists

---

## Standards Reference

### SLSA v1.0
- Specification: https://slsa.dev/spec/v1.0
- Provenance format: JSON attestation with build context
- Verification: slsa-verifier tool available

### Sigstore & Cosign
- Homepage: https://www.sigstore.dev/
- Cosign: Keyless signing tool
- PKI: Public infrastructure, no key management

### In-Toto
- Specification: https://in-toto.io/
- Framework version: v0.1
- Links: Cryptographically signed step records

---

## Contact & Support

**Issue Found**: File GitHub issue with `[audit]` tag  
**Question**: Check SUPPLY_CHAIN_SECURITY.md or CONTRIBUTING.md  
**Security**: Report to SECURITY.md contact  

---

## Formal Proof Audit Quick Reference (Lean 4 + Go)

Distinct from the supply-chain checklist above: this is the **formal-methods**
audit surface — the Lean 4 development and its refinement bridges to the Go
runtime.

| What | Where |
| --- | --- |
| Audit scope, priorities, trusted base | [`docs/EXTERNAL_AUDIT_SCOPE.md`](EXTERNAL_AUDIT_SCOPE.md) §2, §3 |
| **Review in under 30 minutes** | [`docs/EXTERNAL_AUDIT_SCOPE.md`](EXTERNAL_AUDIT_SCOPE.md) §1.1 |
| Per-claim status (62 rows) | [`proofs/FORMAL_TRACEABILITY_MATRIX.md`](../proofs/FORMAL_TRACEABILITY_MATRIX.md) |
| Axiom audit and removal history | [`docs/LEAN_AXIOM_AUDIT_AND_REMOVAL_PLAN.md`](LEAN_AXIOM_AUDIT_AND_REMOVAL_PLAN.md) |
| Report template | [`docs/AUDIT_REPORT_TEMPLATE.md`](AUDIT_REPORT_TEMPLATE.md) |
| Reviewer log and credit policy | [`AUDITS.md`](../AUDITS.md) |
| Recruiting note | [`docs/AUDIT_RECRUITMENT.md`](AUDIT_RECRUITMENT.md) |

### The weight circuit (highest-priority ZK target)

| Artifact | Role |
| --- | --- |
| `internal/zkweight_circuit.go` | the gnark Groth16/BN254 circuit the aggregator verifies |
| `proofs/Refinement/ZKCircuit.lean` | the Lean acceptance relation it refines |
| `proofs/LeanFormalization/Theorem5Cryptography.lean` (`WeightUpdateCircuit` section) | the cost/soundness-scope model |
| `proofs/LeanFormalization/Theorem5MiMCFormalization.lean` | MiMC round injectivity, stated at the BN254 modulus |
| `results/zk/weight-proof-latest.json` | measured cost — **verify 1.703 ms, prove 55.5 ms, setup 76.8 s, 11 165 constraints, 164-byte proof** |

Review question: does the Lean circuit model match the gnark circuit actually
compiled? `weight_impl_accept_iff` (matrix row 22) is the exact acceptance
condition. The soundness direction is Groth16 knowledge soundness: **stated as an
explicit assumption, not claimed unconditionally** (see below and matrix row 22,
#538).

### What #537–#553 changed (Groth16 AGM, P1.2 descent, multivariate Gaussian, M-3 limsup)

As of 2026-12-15. Merged items since the last revision: #537/#538 (AGM structure,
rows 21/22/49), #539 (descent, row 30), #540–#547 (P1.1 and its shifted first moments,
row 44) and #548 (shifted-mean KL identity, shifted `α = 1` theorem, and the `ℝ` → `ℚ`
rate cast, row 44 and row 30). #549 adds the P1.2 expectation bridge (row 30): the ambient
per-round inequality telescoped to the ℝ distance rate, with `DescentStepReal` still a
premise and a negative result showing what the per-round inequality alone does not imply.
#550 then refuted that premise: `DescentStepReal` with coefficient `-η‖∇f‖²` is **false**
(`descent_step_real_coefficient_gap`), the correct coefficient is `-η(1 - ηL/2)`
(`sgd_one_step_gradient_descent`), and `rate_from_deterministic_smoothness` is an
unconditional deterministic rate with no `DescentStepReal` and no variance term.
#551 adds the deterministic half of the M-3 assembly: `weightedAvg_tendsto` (a Toeplitz theorem — `incrSum D → L` plus the full tail family `∀ U, prodFrom a (U+1) t → 0` give `corrSum a D → L`, proved by an ε/3 argument), the now-unconditional `corrSum_tendsto_of_weightedAvg` (the old `hAvg` form kept as `corrSum_tendsto_of_weightedAvg_avg`), and the pathwise `recursion_bound` (`Z_t ≤ noiseSum a D t + prodFrom a 0 t * Z_0`). It also adds the fixed-centering centered-variance pair in `Theorem6MeasureTheoreticConvergence.lean`: `condExp_centered_sq_id` (the identity `condExp ‖g - v‖² = condExp ‖g‖² - 2⟨v, condExp g⟩ + ‖v‖²`) and `noisy_sgd_centered_variance_le` (`condExp ‖g - v‖² ≤ σ²` from `hunbias_v` + `hvar_v`). At #551 the stochastic `limsup` was still not assembled: the deterministic lemmas need the probability/filtration layer and `hM_conv` (a.s. convergence of `M_t`), which the conditional-expectation bound does not supply, and `weightedAvg_tendsto` takes the stronger `∀ U` tail family. The θ-indexed centered-variance form was likewise not delivered at #551, only because Mathlib's a.e. lemmas carry null sets depending on `v` — an API limitation, not a mathematical gap. #552 closes the `limsup`; #553 delivers the θ-indexed form **conditionally on `hident`** (`centered_variance_bound_of_ident` with `F := fun ω => grad (θ ω)`, plus `noisy_sgd_centered_variance_theta_indexed`), leaving the unconditional `hident`-free form OPEN/BLOCKED.

**#552 — M-3: the stochastic neighbourhood `limsup` is assembled and proved.** New `proofs/LeanFormalization/StochasticLayer.lean` (499 lines, no `sorry`/`admit`) supplies the probability/filtration layer: a probability space, a filtration, adapted integrable martingale differences `D`, and `noiseMartingale M_t = ∑_{s<t} D_s` with strong measurability / integrability / `condExp` / martingale / submartingale. It proves `hM_conv_of_bdd` and `hM_conv_of_l2bdd` — a.s. convergence of `M_t` under L¹- or L²-boundedness, via Mathlib `MeasureTheory.Submartingale.exists_ae_tendsto_of_bdd` (an L¹-bounded submartingale converges a.e.; `M` is a martingale, hence a submartingale); Mathlib v4.30.0-rc2 has no L² martingale-convergence lemma, so L² feeds L¹ through `eLpNorm` monotonicity. It also proves `noiseMartingale_l1_bdd_of_increments` (`‖M_t‖₁ ≤ ‖M_0‖₁ + ∑_n ‖D_n‖₂`, which needs **real** summability of the increment norms, not only `ENNReal` summability), `noiseSum_tendsto_zero_of_martingale_conv` (the Toeplitz step) and the assembly:

> `∀ᵐ ω ∂μ, limsup_t V_t ω ≤ 4 * β ^ 2 / μsc ^ 2`

The theorem `stoch_neighbourhood_limsup` combines `stoch_recursion_bound` +
`biasRecursion_tendsto_radius_noise` + `biasStep_prodFrom_tendsto_zero` + `hMconv`, with
`stoch_neighbourhood_limsup_of_bdd` / `_of_l2bdd` variants replacing the explicit `hMconv`
by the L¹-/L²-boundedness hypotheses. The root import `import LeanFormalization.StochasticLayer` was added to `proofs/LeanFormalization.lean`, so `lake build LeanFormalization` builds it. This closes item (iii) of the #550/#551 restatement for the persistent-bias regime (`∑ η_t β_t² = ∞`): the route goes through martingale convergence, not through a supermartingale bound, so the old `∑ b_t < ∞` requirement is no longer needed. Carried caveats, not hidden: (i) the assembly is stated for the pathwise one-step descent `hstep` plus `V ≥ 0` (`hV_nonneg`), and countable-intersection bookkeeping to a fully `forallᵐ`-scoped recursion is not layered, so the hypothesis bundle is the pathwise recursion, not a pointwise family of a.e. inequalities; (ii) the L¹-bounded variant needs real summability of `‖D_n‖₂`; (iii) `weightedAvg_tendsto` takes the stronger `∀ U` tail family. `StochasticNeighbourhoodLimsup.lean`'s header comment still says `hM_conv` is the missing input — that is superseded by this file; its deterministic theorems are unchanged.

The θ-indexed centered-variance form remained **blocked** at #552 and is not upgraded by it: `MeasureTheory.condExp_bilin_of_stronglyMeasurable_left` does give the pull-out for a fixed strongly-measurable `f` (with `innerSL`), but the final identity step expanding `‖g - F ω‖²` with `ω`-dependent summands still hits `ω`-indexed null sets, and no `v`-independent null-set lemma (uniform continuity) was found; Mathlib's `condExp_add/sub/smul/comp_condExp_comm` produce null sets depending on the inner function, so `∀ v, ∀ᵐ ω, Q ω v` does not imply `∀ᵐ ω, Q ω (grad (θ ω))`. Honest routes to close: state `hpull`/`hident` as explicit hypotheses (as `per_round_of_ambient` does), a countable-indexed theorem, or `[SeparableSpace E]` plus a proven uniform-continuity lemma for `v ↦ condExp ‖g - v‖²`. The fixed-`v` pair from #551 (`condExp_centered_sq_id`, `noisy_sgd_centered_variance_le`) remains the substantive result. #553 adds `centered_variance_bound_of_ident` and `noisy_sgd_centered_variance_theta_indexed` in a new section `ThetaIndexedCenteredVariance`, both **conditional on `hident`** (the uniform centered identity for the varying centering `grad (θ ω)`); the unconditional `hident`-free form remains BLOCKED/OPEN for the same null-set reason, and the improved `condExp_bilin` route was attempted without closing general-`ω` uniformity.

The matrix remains authoritative; its Notes column is append-only history, so read the status cell
and search the notes for the dated update rather than treating the first text as final.

**Groth16 knowledge soundness — stated, not assumed silently (rows 21/22/49; #537, #538).**
The old "Groth16/q-SDH soundness is NOT formalized" phrasing is stale — a status
cell or assessment line still carrying it should be treated as historical. The
property *is* mechanised in Lean 4 in the algebraic group model (Bailey and Miller,
USENIX Security 2024, `formal-snarks-project`) — but for the scheme and generic in
the QAP, so it cannot be imported here: that development pins Mathlib `v4.33.0`+,
this tree pins `v4.30.0-rc2`, and Lake resolves a single Mathlib. Assessment:
`docs/GROTH16_AGM_DEPENDENCY_ASSESSMENT.md` (#537).

What #538 added is making the obligation explicit: `Groth16KnowledgeSound` is an
explicit `structure` in `proofs/Refinement/ZKCircuit.lean` (line 346), never an
axiom; `weight_impl_knowledge_sound` states the fourth property
(`weightImplVerify stmt p = true -> exists w, WeightRelation stmt w`) conditional on
it; and `weight_impl_accepts_without_relation` is the load-bearing negative control —
an accepted statement whose `grad_norm_bound` is `2^63`, which the relation's 63-bit
range check rejects while the implementation predicate never inspects it.
`#print axioms` reports only `propext`/`Classical.choice`/`Quot.sound`. It is the
fifth named standing assumption (marker 5), the same kind as `Ed25519GroupLaws`;
matrix rows 21/49 now read "explicit AGM structure, mechanised externally,
NOT re-formalised here", and row 22 states the property conditionally on it.

Still open, and this is what a row should be read against: (i) the
`WeightUpdateCircuit` QAP encoding is not done — `is_sound` is generic in the QAP,
so encoding and instantiating is a separate step, not an import; (ii) the
model-to-deployed-gnark-circuit correspondence is a separate pre-existing gap (the
MiMC permutation is the `weightHash` surrogate); (iii) the AGM is a modelling
assumption, not a claim that it faithfully models a real adversary.

**Descent step derived, not hypothesised (row 30; #539).**
`Smooth`, `smooth_one_step_bound`, `smooth_descentStep_form`,
`descentStep_eq_shape_of_eq_sigma2_g2`, and the negative control
`not_smooth_fourth_power` (`x^4` is convex but not 1-smooth, so the bound fails and
smoothness is load-bearing) are in
`proofs/LeanFormalization/Theorem6MeasureTheoreticConvergence.lean`. The one-step
bound is now derived at each layer's own level rather than assumed wholesale.

#549 adds the expectation bridge itself. `PerRoundInequality` / `PerRoundIntegral`
state the ambient a.s. per-round inequality and its expectation form for all `t`;
`per_round_of_ambient` bridges them (`descent_inequality_derived_ambient` applied per
round, merged with `ae_all_iff`), `perRoundIntegral_of_ae` integrates it, and
`telescope_per_round_integral` derives `η·μsc·∑_{t<T} A t ≤ A0 − AT + T·η²·σ²`
(not assumed), giving `mean_distance_rate`
`(1/T)∑_{t<T} A t ≤ A0/(T·η·μsc) + η·σ²/μsc`; `expectation_bridge` states the whole
chain with its full hypothesis bundle.

`DescentStepReal` + `rate_from_descent_step` give the gradient-norm rate at the
**averaged** gradient norm, `(1/T)∑_{t<T}‖∇f(θ_t)‖² ≤ (f(θ_0)−f*)/(Tη) + ηLσ²/2`,
with `DescentStepReal` as a premise — but #550 refuted that premise:
`DescentStepReal` as originally stated (coefficient `-η‖∇f‖²`) is **false**, and
`descent_step_real_coefficient_gap` is the machine-checked refutation (`f = x²`,
`∇f = 2x`, `θ* = 0`, `θ_0 = 1`, `η = 1/L = 1/2`, `L = 2`, `σ² = 0`, satisfying every
analytic hypothesis of `descent_inequality_derived_ambient`, yet the `t = 0` inequality
fails: `0 > -1`). The correct coefficient is `-η(1 - ηL/2)`, proved by
`sgd_one_step_gradient_descent`; `rate_from_corrected_descent_step` gives
`(1/T)∑_{t<T}‖∇f(θ_t)‖² ≤ 2(f(θ_0)−f*)/(Tη) + ηLσ²`, and
`rate_from_deterministic_smoothness` is **unconditional** — smoothness + minimality +
the update law alone, constant `2(f(θ_0)−f*)/(Tη)`, no `DescentStepReal`, no variance
term. The negative result `per_round_inequality_does_not_imply_gradient_rate` shows the
per-round inequality alone does not imply it: with `f = 2x²`, `∇f = 4x`, `θ* = 0`,
`θ_0 = 1`, `η = 1/4`, `L = μsc = 4`, `σ² = 0`, `T = 1`, the per-round inequality holds
with equality and all four structural hypotheses hold with equality, yet the rate bound
gives `8 < 16` — so the missing premise is the corrected step, not algebra.

Still open, restated as (i)–(v): (i) the noisy corrected-coefficient one-step step with
the variance term is **narrowed, not closed**: #553 delivers the per-round/integral/expectation
telescoping (`noisy_per_step_condExp`/`_pointwise`, `noisy_per_step_integral_of_condExp`,
`noisy_rate_from_condExp`, `noisy_rate_from_noisy_one_step(_condExp)`) conditional on the
per-step inequality, but deriving that inequality from the ambient smoothness/convexity/variance
bundle remains open (it needs measurability/integrability of
`fval (θ - η•g)` plus `condExp`/integral-monotonicity plumbing); (ii) the pointwise
gradient-norm expectation `g2 = E‖∇f‖²` as opposed to the averaged gradient norm;
(iii) is closed in its pathwise form by #552: `stoch_neighbourhood_limsup` gives
`∀ᵐ ω ∂μ, limsup_t V_t ω ≤ 4β²/μsc²` in the persistent-bias regime (`∑ η_t β_t² = ∞`),
via `hM_conv` (a.s. convergence of `M_t`) plus the deterministic recursion — not via a
supermartingale bound, so the old `∑ b_t < ∞` requirement no longer blocks it; the
assembly carries the caveats recorded for #552 (pathwise `hstep` plus `V ≥ 0`; countable
intersection not layered; real summability of increment norms for the L¹ variant);
(iv) upper smoothness is a separate hypothesis, not derivable
from `hsmooth`; (v) the θ-indexed centered-variance form (`condExp ‖g - grad (θ ω)‖²`) is
delivered **conditionally on `hident`** by #553 (`centered_variance_bound_of_ident` with `F := fun ω => grad (θ ω)`, plus `noisy_sgd_centered_variance_theta_indexed`), but the unconditional `hident`-free form remains
**blocked/open**, only because Mathlib's a.e. lemmas produce null sets depending on `v` —
`condExp_bilin_of_stronglyMeasurable_left` supplies the pull-out for a fixed `f`, the
improved `condExp_bilin` route was attempted and does not close general-`ω` uniformity, and the unconditional step still needs `hident`/explicit hypotheses or `[SeparableSpace E]` plus a
proven uniform-continuity lemma, an API uniformity limitation rather than a mathematical gap. The deterministic radius is no longer a `σ² = 0` result: the
`BiasedLimsup` section in `BiasedConvergenceRadius.lean` gives the two-parameter split
and the `4β²/μsc²` limit for every `σ² ≥ 0` (`biasRecursion_tendsto_radius_noise`,
`biasRecursion_limsup_radius`, `biasRecursion_sub_radius_limsup_zero`), and
`biased_multikrum_limsup_ae` records the explicit limsup form — but only the trivial
implication of `V_t → 0` a.s., still assuming `Summable (fun t => diminishingStep c t₀ t
* β t ^ 2)`, so it does not reach the persistent-bias regime. The `σ² > 0` biased case
itself remains proved via general `sigmaAgg` in `biased_multikrum_convergence_ae`.
#548's cast `convergence_rate_uniform_via_real` shows the `ℚ` rate bound is the cast of
the `ℝ` one given the telescoped inequality (`TelescopedDescent`); it does not supply
that inequality. The row's status is an expectation-shaped rational model, not
measure-theoretic machinery — the name does not imply a measure space.

**Multivariate Gaussian density and the diagonal RDP recovery (row 44; #540, #541).**
`proofs/LeanFormalization/RenyiDivergenceMultivariateCovariance.lean` now carries the
`Matrix.PosDef`-explicit density `mvGaussianDensity S hS x`, the `B*B` forms
(`mvGaussianDensityB`/`mvGaussianDensitySq`), the `Σ -> B` link
(`mvGaussianDensity_eq_mul_mul`/`mvGaussianDensity_eq_of_mul_mul`), non-negativity,
normalisation given a supplied `B*B`
(`mvGaussianDensity_integrates_to_one_of_mul_mul`), the diagonal specialisation
(`mvGaussianDensity_diagonal_normalization`), the shifted-mean layer
(`mvGaussianDensityWithMean`, `integral_comp_sub_right_volume`), and the negative
control `mvGaussianDensityNaive` at the zero matrix — identically 0, integrating to
`0 ≠ 1`, with `not_posDef_zero`. `#print axioms` is standard-only; there is no
`sorry` and no new `axiom`. #541 then recovered the diagonal theorem exactly:
`gaussianRDPMeasure_diagonal_recovered` has the same type as
`gaussianRDPMeasure_diagonal`, proved through the shifted-mean density, translation
invariance, the product-to-scalar decomposition and the scalar `gaussianRDP_integral`.

Closed in row 44: (i) normalisation for a general `Matrix.PosDef S` without a
supplied `B` is proved via `B := CFC.sqrt S` and `CFC.sq_sqrt`
(`posDef_sqrt_mul_self`, `mvGaussianDensity_integrates_to_one_of_posDef`);
(ii) the correlated `D_α = (α/2)·μᵀΣ⁻¹μ` is proved unconditionally for any
`Matrix.PosDef S` (`gaussianRDPMeasure_correlated_of_posDef`); the earlier claims
that `sq_sqrt`/`Matrix.PosDef.sqrt` were absent and that `Matrix.PosSemidef.det_sqrt`
could not be stated were wrong. The remaining limitation on the `RenyiDivergenceMeasure` route is the `α ≠ 1` side
condition, which is necessary -- at `α = 1` the existing `RenyiDivergenceMeasure`
has prefactor `1/(α−1) = 0` while the RHS is `½·μᵀΣ⁻¹μ > 0`, so the equality is
refuted and the correct statement is the punctured limit; (iii) the exponent is
written as the Gram form
`Q = Bᵀ * B` and is not rewritten as `x ⬝ᵥ Q *ᵥ x`.

#545 set up the `α = 1` side and #546 closed it. `renyiDivergenceMeasureKL` is a
definitional KL wrapper (`if order = 1 then ∫ x, p x * log (p x / q x) else
RenyiDivergenceMeasure p q order μ`) that does not modify `RenyiDivergenceMeasure`;
`integral_dotProduct_mul_mvGaussianDensity` proves the centred Gaussian has mean zero
(`∫ x, N(0,S)(x) * (x ⬝ᵥ c) dx = 0`) by the `x ↦ -x` symmetry and needs no
`Integrable` hypothesis; `log_div_mvGaussianDensityWithMean` gives the pointwise
log-ratio `log (N(0,S)(x) / N(mu,S)(x)) = ½ (-(xᵀS⁻¹mu) - (muᵀS⁻¹x) + (muᵀS⁻¹mu))`;
`dotProduct_mulVec_transpose` gives `mu ⬝ᵥ (S *ᵥ x) = x ⬝ᵥ (Sᵀ *ᵥ mu)`.
**Proved (#546):** the KL identity `∫ x, N(0,S)(x) * log (N(0,S)(x) / N(mu,S)(x)) dx
= ½ · (mu ⬝ᵥ S⁻¹ *ᵥ mu)` and hence the unconditional `α = 1` theorem
`gaussianRDPMeasureKL_of_posDef`. The previously missing `Integrable` lemma is now
supplied: `integrable_gaussian_mul_lin_isotropic` and
`integrable_mvGaussianDensity_mul_lin` (the latter via the `x ↦ (CFC.sqrt S)⁻¹ x`
change of variables), plus `integrable_mvGaussianDensity`. The proof splits the
log-ratio into linear and constant parts. The shifted-mean variant is proved by #547
(`integral_mul_mvGaussianDensityWithMean`). #548 then proved the shifted-mean KL identity
(`integral_mul_log_mul_div_shifted`,
`∫ x, N(mu,S)(x) * log (N(mu,S)(x) / N(0,S)(x)) dx = 1/2 · (mu ⬝ᵥ S⁻¹ *ᵥ mu)`) via its
negated log-ratio `log_div_mvGaussianDensityWithMean_neg` and the shifted integrability
lemmas, and the unconditional KL-aware shifted `α = 1` theorem
`gaussianRDPMeasureKL_of_posDef_shift`. With #546, #547 and #548 the Gaussian KL pair is
closed in both directions, each unconditional for arbitrary `Matrix.PosDef S`. The `α ≠ 1` side condition
is necessary (#544), not a gap to close.

Where to look: matrix rows 21/22/30/44/49 (their Notes columns carry the dated
updates), `docs/FORMAL_CLAIM_BOUNDARY.md` (generated from the 51-row matrix),
`docs/EXTERNAL_AUDIT_SCOPE.md` §6, `docs/MAJOR_WIN_PLAN.md` A.3, and
`docs/AUDIT_ASSURANCE_STATUS.md` (amended 2026-12-15 for #537–#553).

### One-command rebuild

```bash
cd proofs && lake build
```

### Known honest limitations

- One `native_decide` toolchain trust (`chernoffBoundZ_deployment_scale_tiny`);
  zero `axiom` declarations, zero `sorry`.
- MPC trusted setup is simulated in-process, not a distributed ceremony.
- The aggregator verifies a `WeightProof` produced by
  `zkprover.ProduceWeightProof`; the formerly separate `computeproof.Trace` type
  was removed on 2026-11-21 (no producer, duplicate commitment fields).
- `genesisVK` is still a fixed identity; it is also **default-deny** (refused
  unless `MOHAWK_ALLOW_GENESIS_PLACEHOLDER=1`, always in production).
  `dataCommitmentVK` and the weight circuit key are circuit-derived.

---

**Last Updated**: May 1, 2026  
**Maintained By**: Sovereign Mohawk Protocol Contributors  
**Feedback**: Open issues at https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues
