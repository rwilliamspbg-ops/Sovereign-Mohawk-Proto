# DP-Analysis Roadmap — Seeded Private-Seed ZK Noise

Scope: `internal/zkweight_seeded_circuit.go` (`DeriveWeightNoiseFromSeed`) on
branch `feat/zk-private-seed-migration` (`HEAD c919620c9`), cross-referenced with
`docs/ZK_FINALIZATION_PLAN.md` (DP liability statement) and the DP accounting code.
The question this roadmap supports/refutes: **can the centered 16-bit truncated-PRF
noise of the seeded circuit serve as differential privacy noise?**

---

## 1. Formal model of the noise

### 1.1 Exact definition

For a fixed update, the circuit derives a single 128-bit secret key and a per-round
`NoiseSeed`:

```
seed      = MiMC(SEED_TAG, RoundNonce, ClientSecret)   // key derivation
noise[i]  = ( low16( MiMC(COMPONENT_TAG, i, seed) )    // 16-bit slice of the BN254 field output
            - 2^15 )                                  // centered sign
          ∈ [-2^15, 2^15 - 1]                          // [-32768, 32767], 65536 atoms
```

The domain tags are protocol constants: `COMMIT_TAG = "MOHAWK_SECRET_COMMIT_V2"`,
`SEED_TAG = "MOHAWK_NOISE_SEED_V2"`, `COMPONENT_TAG = "MOHAWK_NOISE_COMPONENT_V2"`.
The previous construction (`seed = MiMC(ClientSecret, RoundNonce)`) was
length-extendable from the public commitment and has been replaced; see
`docs/ZK_SEEDED_PRIVACY_ADVISORY.md`. The change is to the *keying* of the
derivation, not to the shape of the noise: the distribution discussion below is
unchanged.

- `MiMC` is instantiated over BN254 (`fr.Modulus()`).
- `DeriveWeightNoiseFromSeed` is the exact host-side replica of the in-circuit
  derivation: in-circuit, `noiseHasher.Write(COMPONENT_TAG, i, noiseSeed)` followed by
  `api.ToBinary(..., 16 bits)` then `FromBinary(...)` minus `1<<(NoiseSeedBits-1)`.
- The witness `WeightSeededWitness` carries **no** noise field: noise is derived,
  not provided. A prover cannot choose it independently of the secret.

### 1.2 Distribution facts

- Range: exactly 65536 atoms; `NoiseSeedBits = 16`.
- If MiMC is a secure PRF keyed by `seed` and the 16-bit slice of its output is
  (computationally) uniform, then `noise_i` is a centered, truncated uniform over
  `[-32768, 32767]`, with:
  - mean 0 (by construction),
  - variance `(2^16^2 − 1)/12 ≈ 3.579e8`,
  - σ ≈ 1.89e4.
- Empirically (executed host-side `DeriveWeightNoiseFromSeed`, 20,000 seeds):
  - sampled atoms 17264 / 65536 — matching the uniform-sampling expectation
    `65536·(1 − e^(−20000/65536)) ≈ 17236`, i.e. the distribution spreads over the
    atoms like a uniform;
  - mean ≈ 0 (85), variance ≈ 3.58e8 (theoretical uniform 357,913,941.25);
  - min/max within `[-32768, 32767]` (`-32766`/`32767` sampled; `-32768` has
    probability 1/65536, ≈0.3 expected counts in 20k samples).
- Not Gaussian, not Laplace, not simplex: bounded, almost-uniform.

### 1.3 Joint distribution across the 8 components

- `MiMC(COMPONENT_TAG, i, seed)` is a permutation over the field, so outputs at distinct `i` are
  distinct (with overwhelming probability). The 8 components are therefore **not
  independent**; they are pairwise-distinct pseudorandom values derived from one
  PRF key `seed`. DP depends on the *joint* distribution, so this structure is
  relevant but not a blocker.

### 1.4 The truncation gap

PRF security is a statement about the *whole output*. A PRF's output bits are not
automatically uniform in an arbitrary slice ("uniform in the middle, constant at
the ends" is a possible PRF). The low-16-bit-slice uniformity in §1.2 is a
**bit-slice lemma** that must be proved or explicitly assumed — it does not follow
from `MiMC` being a PRF alone. This is the single largest open item for the
"uniform-ish" characterization.

---

## 2. What must be proven/analyzed

### 2.1 Noise-distribution proof

1. Formalize MiMC at BN254 and prove (or instantiate from) PRF security.
2. Prove the **bit-slice lemma**: the first 16 bits of `MiMC_k(i)` are
   computationally uniform over `Z_{2^16}` for pseudorandom `k` (the `seed` is
   derived from a CSPRNG secret, so this transfers to `noise_i`).
3. Characterize the joint distribution of `noise[0..7]` (pairwise distinctness /
   near-independence), and state whether the aggregator or the proof ever relies
   on independence.

### 2.2 Gradient sensitivity and clipping

1. Pin down the **released query**: the noised gradient vector
   `g̃ = clip(g(D)) + noise` that the aggregator consumes (the node broadcasts it
   in the clear; `sampledcheck` re-verifies components), not just the 254-bit
   `UpdateHash`.
2. Derive the **L2 and L∞ sensitivity** of `clip(g(·))` under the exact adjacency
   relation and the aggregator's actual clipping policy (`scaleVector`, Krum,
   trim, selection, quorum) — traced through `ProcessGradientBatch` →
   `ProcessUpdates`, not assumed from `GradNormBound`.
3. Prove the clipping theorem: the released vector's norm and per-coordinate
   sensitivity are bounded by a *documented, circuit-verified* bound
   (`GradNormBound`, `NoiseNormBound`), and quantify Δ in fixed-point units.

### 2.3 Calibrator: silence the "DP budget" field

1. The circuit hashes `DPEpsilon` into `UpdateHash` but **never checks** it
   against any computed function of sensitivity/noise scale. Either:
   - add a constraint tying `DPEpsilon = f(Δ, σ, δ)` (and re-derive the DP math),
     or
   - remove the DP claim and treat `DPEpsilon` as an unchecked, caller-supplied
     parameter.
2. Until this is resolved, **no in-circuit statement says anything about the
   privacy budget**.

### 2.4 Composition and accounting

1. Choose the accounting framework. The existing `RDPAccountant` records
   `ε(α) = α/(2σ²)` (Gaussian formula) — **not applicable** to bounded truncated
   PRF noise.
2. Derive the Rényi/divergence or moments bound of the *bounded uniform-ish*
   mechanism, for `T` rounds under adaptive vs non-adaptive composition, and the
   analytic `(ε,δ)` conversion. Note: standard bounded noise does **not** satisfy
   pure `ε`-DP or `(ε,δ)`-DP (its privacy loss is infinite on the exclusive tails;
   only the overlap region has bounded loss) — so the claim "the noise gives DP"
   is false under the standard definitions unless a bespoke, explicitly scoped
   "bounded DP" is adopted and defined.
3. Document the budget's `δ` floor and the `α` choice; tie the accountant's
   `RecordStep` calls to the actual mechanism steps.

### 2.5 End-to-end implementation

1. Formal lemma: `DeriveWeightNoiseFromSeed` ≡ circuit noise derivation (already
   consistent by construction, but certify it; the witness field layout is part
   of the proof).
2. Prove ClientSecret generation is CSPRNG and stored/erased securely; the code
   only enforces a 128-bit length floor — it cannot prove entropy or nonce
   uniqueness.
3. Prove RoundNonce uniqueness/ordering semantics (the circuit checks only
   non-zero); otherwise the PRF key is derived from a non-unique or guessable
   value, collapsing the noise distribution.
4. Replace the in-process MPC simulation (`single_party_dev`) with a real ceremony
   (or formally downgrade the whole path to "development-only"); the proof path
   is not production-secure otherwise.

---

## 3. Numbered analysis plan (open items + minimal evidence)

### Phase A — Noise distribution
- **Open items**: bit-slice uniformity of MiMC output; exact 16-bit-slice
  extraction convention in gnark's `ToBinary`/`FromBinary` (endianness/slice
  position); joint structure of the 8 components; whether any aggregation step
  *increases* the effective noise spread (e.g. Krum/trim/selection).
- **Minimal evidence**: (a) a Lean lemma for the bit-slice lemma, or a white-paper
  assumption with a per-vendor note; (b) an exhaustive/statistical test of
  `DeriveWeightNoiseFromSeed` over all 65536 atom values for a fixed seed, plus
  cross-seed sampling; (c) a test asserting the 8 components are distinct for a
  sample of seeds.

### Phase B — Sensitivity & clipping
- **Open items**: exact clipping rule in `ProcessUpdates`/`scaleVector`; whether
  the noised vector, not the raw gradient, is the DP query; the fixed-point scale
  of `GradNormBound`/`NoiseNormBound` (Q32.32?) vs the integer LSB units.
- **Minimal evidence**: a verified lemma that the aggregator's clipped vector is
  the mechanism's input; a theorem bounding `Δ₂` and `Δ∞` in LSB units for
  adjacent datasets; a test/fuzz over gradient pairs verifying the bound.

### Phase C — Calibrator
- **Open items**: is `DPEpsilon` meant to be enforced in-circuit, or is it
  caller-supplied and untrusted?
- **Minimal evidence**: a circuit constraint `DPEpsilon == f(Δ, σ, δ)` plus a
  proof that the constraint is satisfiable by the calibrator (e.g. an oracle that
  computes ε from the measured σ and Δ); or a documented "no DP claim" note that
  marks `DPEpsilon` as non-verified.

### Phase D — Composition & accounting
- **Open items**: number of rounds `T` and adaptivity; the `δ` floor; the exact
  RDP/privacy-loss formula for the bounded uniform-like mechanism (or the
  decision to switch to a calibrated Laplace/Gaussian mechanism).
- **Minimal evidence**: a formally stated composition theorem for the chosen
  mechanism; a numerical audit that `ε_total` and `δ` computed from the
  measured noise/sensitivity meet a stated budget; a test that the accountant
  rejects non-DP noise (it currently cannot — it only knows the Gaussian formula).

### Phase E — End-to-end
- **Open items**: CSPRNG + secret storage; nonce uniqueness; trusted-setup
  ceremony; host↔circuit agreement of the noise derivation.
- **Minimal evidence**: a test that `DeriveWeightNoiseFromSeed` exactly matches
  the circuit's derived noise for a set of seeds; a fuzz that rejects weak
  secrets/nonzero-nonce reuse; a setup-provenance record (`setup_provenance` =
  `ceremony` or explicitly `dev-only`); regenerating `results/zk/weight-proof-seeded-latest.json` per the documented command.

---

## 4. Current-scope statement

**The seeded circuit proves deterministic, centered truncated-PRF noise only.**

- It proves **uniform-ish noise**, NOT Gaussian, NOT Laplace, NOT DP.
- It provides **no DP guarantee by itself** — the docs and the code agree — because:
  1. the noise is bounded and truncated (no exponential tails), so it cannot
     satisfy pure `ε`-DP or standard `(ε,δ)`-DP under the standard
     additive-mechanism analysis;
  2. the `DPEpsilon` field is hashed but **never checked** against any
     sensitivity/noise-scale calibrator, so the statement carries no
     privacy-budget relation;
  3. the accounting engine (`RDPAccountant`) is Gaussian-formula-based and cannot
     certify a bounded-noise mechanism;
  4. the PRF key is derived from a caller-supplied secret and nonce with only a
     bit-length floor and a non-zero check — entropy and nonce-uniqueness are not
     provable.
- A DP guarantee would require the mechanisms in §2 (distribution lemma,
  sensitivity/clipping theorem, in-circuit calibrator, DP-compliant accountant,
  end-to-end implementation) to be completed and formally linked. Without those,
  `DPEpsilon` is an unchecked number; the seeded mode is a **ZK-binding mode for
  the update, not a privacy mechanism**.
- What the circuit *does* provide: a bounded noise magnitude cap
  (`NoiseNormBound` enforced in-circuit, `Sum(noise²) ≤ NoiseNormBound²`), a
  secret commitment (`SecretCommit`), and binding of nonce/secret to the update
  hash — all useful for the aggregation-integrity story, not for DP.

---

## 5. What I could not verify

- The full `go test` suite was not run; only `go build ./internal/...` plus the
  probe binaries. Host-side execution confirmed the noise range and distribution
  shape, but I did not execute the end-to-end `ProduceWeightProof` → `ProcessRound`
  flow with the DP accountant wired in.
- The bit-slice extraction convention (gnark `ToBinary`/`FromBinary` slice
  position/endianness) and the host `mimcFields` round count were read but not
  executed.
- I did not trace the exact `ProcessUpdates` norm-clamp in `internal/aggregator.go`
  in full (only `scaleVector`, Krum, trim, and quorum), so the closed-form
  `Δ₂/Δ∞` statement is not yet certified.
- The MiMC PRF-security instantiation at BN254 for this exact seed chain (and the
  dependent bit-slice lemma) is not yet a Lean theorem in the repo. The
  domain-separated, secret-last derivation removes the length-extension break in
  the seed keying; it is not a machine-checked security proof of the
  construction.
- `ClientSecret` entropy, CSPRNG usage, and global nonce uniqueness are not
  provable from the code; `ProduceWeightProof` fails closed but the development
  path remains non-production-secure.
- The DP-support/robustness edge cases (e.g. `NoiseNormBound` = 0, or a client
  whose derived noise violates an assumed bound) were not exercised.

---

## 6. Bottom line

**The claim "the seeded circuit's truncated-PRF noise gives (ε,δ)-DP" must be
assumed false as written.** The evidence: the noise is a bounded 2^16-atom
centered uniform; the DP-calibrator field is unconstrained in-circuit; the
accountant cannot certify bounded noise; and the secret/nonce/trusted-setup
premises are unverified. The roadmap above is a support/refutation scaffold:
either complete §2 and encode the result (making the DP claim true by construction),
or formally retract the DP claim and keep `DPEpsilon` as an unchecked
configuration value. Either outcome is a *computed* claim, not a stated one.
