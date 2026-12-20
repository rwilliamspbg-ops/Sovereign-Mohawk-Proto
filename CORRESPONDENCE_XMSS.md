# CORRESPONDENCE_XMSS.md — default XMSS enrollment/verify path (Stream C)

- Status: empirical correspondence evidence for the Go runtime only.
- Claim-surface impact: none. This document adds no Lean theorem, no matrix row, and no change to `FORMAL_CLAIM_BOUNDARY.md` or `status_manifest.json`.
- Scope: `internal/tpm` default XMSS attestation mode (`MOHAWK_TPM_IDENTITY_SIG_MODE` unset or `xmss`). No production certification, no hardware-TPM claim, no scale/throughput claim.
- Artifacts: this document and new test file `internal/tpm/xsms_correspondence_test.go`. No production code was modified in the final tree (see §3.3 for the temporary guard-sensitivity patch and its revert).

## 1. Chosen path and why

The default mode is XMSS: `ActiveAttestationSignatureMode()` reads `MOHAWK_TPM_IDENTITY_SIG_MODE` and `ParseAttestationSignatureMode` maps `""`, `default`, `pqc`, `xmss`, `lms`, and `xmss-lms` to `AttestationSignatureXMSS`. Stream C therefore pins the path that runs when no mode is configured.

Chosen path (issuer → boundary → verifier), all names as they appear in the code:

1. Issuer: `Attestor.GenerateQuote` (`internal/tpm/tpm.go:906`).
   - Per-index public key: `buildHashSigPublicKey(seed, index)` (`tpm.go:982`), derived only from the hash seed and the signature index.
   - Signed payload: `QuoteEnvelope.payloadDigest` (`tpm.go:1080`), which binds `node_id`, `pcr_digest`, `issued_at`, `expires_at`, `signature_algo`, `hash_sig_key_id`, `cert_fingerprint`, `hash_sig_pubkey_id`, and `signature_index`. `HashSigPublic` itself is not in the payload; its SHA-256 (`hash_sig_pubkey_id`, `tpm.go:71`) is.
   - Enrollment: `enrollIdentity` (`internal/tpm/identity.go:167`) records the exact `(node_id, cert_fingerprint, hash_sig_key_id, hash_sig_pubkey_id, signature_index)` and writes it in memory; when `MOHAWK_TPM_IDENTITY_STATE_DIR` is set, `writeEnrollmentRecord` (`identity.go:338`) atomically installs a `0600` `<hex(nodeID)>-<index>.identity` file.
2. Cross-process boundary: `ProvisionEnrollmentFromQuote` (`identity.go:243`) parses the quote and calls `ProvisionEnrollment` (`identity.go:215`), which re-checks the certificate fingerprint, the certificate identity against `node_id`, the XMSS algorithm label, and the `hash_sig_public` → `hash_sig_pubkey_id` hash before recording. This is the issuer-side API; the verifier-side gate is read-only by design.
3. Verifier: `Verify` (`internal/tpm/tpm.go:240`) parses the quote, checks expiry, parses and chain-validates the certificate, binds the certificate to `node_id` (`verifyNodeIdentity`, `identity.go:111`) and to the envelope fingerprint (`verifyEnvelopeCertificateFingerprint`, `identity.go:128`), then in the XMSS branch: checks the public-key/identifier hash, looks up the enrollment for the exact `(nodeID, signatureIndex)` (`lookupIdentityEnrollment`, `identity.go:307`; in-memory first, then the durable file), requires every field to match (`verifyEnrolledIdentity`, `identity.go:141`), verifies the stateful hash signature (`verifyStatefulHashSignature`, `tpm.go:1021`), and applies the replay watermark (`xmssSeenIndex`, `tpm.go:334`).
4. Verifier-side pre-gate: `CheckEnrollmentProvisioned` (`identity.go:287`) is read-only and returns `ErrEnrollmentNotProvisioned` when no record exists for the exact `(nodeID, index)`.

Why this path: it is the default; the enrollment decision is made in the verifier from a record the issuer produced (not from the quote), so a substituted public key/signature pair cannot self-certify; and the durable record is the freshest deployment evidence because it is written at issuance, provisioned at the process boundary, and read back by the verifier. The existing cross-process tests already show the failure mode when the store is not shared (fail closed, no fallback to the quote).

## 2. Inventory: existing Go tests vs Lean statements

### 2.1 Scope fact: there is no Lean module for XMSS enrollment/verify

Verified by searching `proofs/` (read-only; nothing was added):

```
$ grep -rli "xmss" proofs/ --include=*.lean | wc -l
0
$ find proofs -iname "*xmss*"
(no output)
$ grep -rn "XMSS\|xmss" proofs/status_manifest.json proofs/theorem_claims.json proofs/CLAIM_TRANSITIONS.md
(no output)
```

`proofs/FORMAL_TRACEABILITY_MATRIX.md` has no row for XMSS enrollment/verify or for attestation signatures; its nearest rows (8 and 9) are PQC migration-continuity models requiring dual signatures across cutover phases, not this path. `docs/FORMAL_CLAIM_BOUNDARY.md` likewise contains no XMSS mention. The 50-row matrix is unchanged.

Consequence: the correspondence is one-directional. Go behavior is pinned by tests; there is no Lean statement to correspond to, so this document cannot and does not claim a machine-checked correspondence.

### 2.2 Go test inventory (`internal/tpm`, 32 top-level tests, 2 helpers that skip when run directly)

New in this stream (`xsms_correspondence_test.go`, 10 top-level, 1 helper):

| Test | What it pins |
|---|---|
| `TestXMSSEnrollmentRecordMatchesQuote` | Durable `.identity` record fields equal the quote binding fields; record `hash_sig_pubkey_id` equals SHA-256 of the quote public key; `enrolled_at` present and after issue. |
| `TestXMSSReplayedAndStaleIndexRejected` (4 subtests) | Exact replay rejected; stale lower index after a newer one rejected; forward 0→1→2 verifies; expired quote with valid signature and real enrollment rejected on expiry. |
| `TestXMSSSubstitutedKeyAndSignatureRejected` | Attacker key+sig at the victim's index/cert: with the real enrollment the read-only gate passes but `Verify` rejects on the enrolled public-key id; after removing memory+disk enrollment the same quote is rejected by the existence gate (`ErrEnrollmentNotProvisioned` / "no enrollment record"). |
| `TestXMSSRSAInXMSSModeRejected` (2 subtests) | RSA-PSS over the exact payload labelled `xmss` rejected; XMSS-signed payload labelled RSA rejected. Each control is genuine under the other primitive. |
| `TestXMSSPerIndexPublicKeyValueBinding` | 32 distinct per-index keys for one seed; index-0 signature fails under index-1 key; live relabel to the next index carrying the next index's enrolled key but the previous signature is rejected on the signature (read-only gate passes). |
| `TestXMSSIndexPersistsAcrossAttestorRestart` | Same leaf cert/key/seed, 4 pre-restart quotes, cached attestor and in-memory enrollments dropped, rebuilt attestor continues at index 4 (disk file contains `4`), pre/post-restart quotes verify with a fresh watermark, oldest replay rejected. |
| `TestXMSSSingleUseAdvance` | 5 consecutive quotes have indexes 0–4, each verifies once, every repeated quote is rejected as a replay. |
| `TestVerifierEnrollmentGateIsReadOnly` | `CheckEnrollmentProvisioned` passes from an in-memory record while creating 0 files in a fresh store; an unenrolled index returns `ErrEnrollmentNotProvisioned` and still writes 0 files. |
| `TestXSMSCrossProcessSubstitutedKeyRejectedByFreshVerifier` | Three processes: A issues+provisions the real record, B crafts a substituted quote with an attacker key at the victim index (no store), C (fresh address space, only the shared store) rejects it on the enrolled public-key id after a positive control that the substituted signature verifies under its own key. |
| `TestXSMSCrossProcessHelper` | Child-process entry point for the above; skips when run directly. |

Pre-existing (22 top-level, 1 helper): `TestCrossProcessEnrollmentProvisioning`, `TestCrossProcessEnrollmentFailsClosedWithoutProvisioning`, `TestCrossProcessEnrollmentUnsharedStoreFailsClosed`, `TestCrossProcessVerifierGateDoesNotSelfProvision`, `TestCrossProcessHelper` (skip), `TestVerifyAcceptsMatchingIdentityXMSS`, `TestVerifyAcceptsMatchingIdentityRSA`, `TestVerifyRejectsCertIdentityMismatch`, `TestVerifyRejectsSwappedXMSSPubkey`, `TestNegativeControlPreFixAcceptedIdentityMismatch`, `TestNegativeControlPreFixAcceptedSwappedXMSSPubkey`, `TestVerifyRejectsUnenrolledXMSSQuote`, `TestEnrollmentPersistsAcrossAttestorRecreate`, `TestCertIdentityExtraction`, `TestVerifyEnrolledIdentityRejectsTamperedFields` (6 subtests), `TestSignStatefulHashDigestRefactorKeepsSignature`, `TestGetVerifiedQuoteLeaseCache`, `TestGenerateAndVerifyQuoteRSA`, `TestGenerateAndVerifyQuoteXMSSReplayProtection`, `TestXMSSIndexPersistenceRoundTrip`, `TestXMSSStateDirUnsetMeansInMemoryCounter`, `TestXMSSSignatureIndexSurvivesAttestorRecreate`.

The new file reuses the existing in-package helpers (`mustXMSSAttestor`, `craftXMSSQuote`, `forgetEnrollments`, `writeCrossProcessCA`, `writeCrossProcessSeed`) and production functions (`buildHashSigPublicKey`, `signStatefulHashDigestWithPublicKey`, `hashSigPubKeyID`, `enrollIdentity`, `lookupIdentityEnrollment`, `verifyEnrolledIdentity`, `CheckEnrollmentProvisioned`); it adds no new production code and no new Lean.

Several pre-existing tests carry the same weight and are referenced in §4: the substituted-pubkey rejection (`TestVerifyRejectsSwappedXMSSPubkey`), the verifier read-only gate (`TestCrossProcessVerifierGateDoesNotSelfProvision`), replay protection (`TestGenerateAndVerifyQuoteXMSSReplayProtection`), and index persistence across attestor recreation (`TestXMSSSignatureIndexSurvivesAttestorRecreate`, `TestEnrollmentPersistsAcrossAttestorRecreate`).

### 2.3 What is not in Lean

No Lean module, theorem, definition, or matrix row covers enrollment, per-index keys, the replay watermark, or mode binding. The Lean tree was not modified. Any claim of the form "Lean proves the XMSS enrollment/verify path" would be false; the only defensible statement is the empirical one in §3.

## 3. Pinned cases and observed outputs

### 3.1 Commands and results (final tree)

```
$ go test ./internal/tpm/... -count=1
ok  	github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/tpm	11.636s

$ go test -list '.*' ./internal/tpm/ | grep -c '^Test'
32

$ go vet ./internal/tpm/...
(no output; exit 0)

$ go build ./...
(no output; exit 0)
```

Verbose run: 30 test functions execute, all pass; 2 helpers skip when run directly (`TestCrossProcessHelper`, `TestXSMSCrossProcessHelper`), both by design. New tests all pass, including the three-process cross-process case. Wall time varies with machine load (observed 11.6–15.3 s across runs); the pass/fail result is stable.

`-race` was not available in this environment:

```
$ go test -race ./internal/tpm/ -run 'TestXMSS|TestXSMS' -count=1
go: -race requires cgo; enable cgo by setting CGO_ENABLED=1
```

So concurrency under the race detector is **not** verified (the replay and enrollment maps are mutex-protected by inspection; no race result is claimed).

### 3.2 Pinned observations (exact rejection strings)

| Control | Construction | Observed |
|---|---|---|
| Replayed quote | Verify the same quote twice | `xmss verification failed: replay index N <= N` |
| Stale lower index | Verify index 0, then index 2, then index 0 | `xmss verification failed: replay index 0 <= 2` |
| Forward sequence | Verify 0, 1, 2 in order | all `nil` |
| Expired, validly signed, enrolled | Re-sign a real quote with `expires_at` one minute in the past | `attestation for <node> expired` (checked before the enrollment lookup) |
| Substituted key+sig, enrollment present | Attacker key/sig at victim `(node,index)`, victim cert | `xmss enrollment public key id "<victim>" does not match quote "<attacker>"`; read-only gate passes |
| Substituted key+sig, enrollment absent | Same quote after deleting memory+disk record | `xmss verification failed: no enrollment record for node <node> signature index <i>` / `ErrEnrollmentNotProvisioned` from `CheckEnrollmentProvisioned` |
| RSA-PSS labelled XMSS | RSA-PSS over the exact payload, `signature_algo=xmss` (3072-bit certificate key → 384-byte signature) | `xmss verification failed: signature length 384 != 8192` (XMSS branch, length check) |
| XMSS signature labelled RSA | XMSS signature over the RSA-labelled payload | `rsa-pss verification failed: ...` (RSA branch) |
| Index relabel | Next index's enrolled key + previous index's signature | `xmss verification failed: signature mismatch at bit <b>` |
| Restart, replay after restart | Oldest quote after a fresh watermark and new index 4 | `xmss verification failed: replay index 0 <= 4` |
| Cross-process substituted | Fresh verifier, shared store with the real enrollment only | `xmss enrollment public key id ... does not match quote ...` (child exit 0 with the rejection marker; parent asserts the marker) |

### 3.3 Guard sensitivity (temporary patch, reverted)

To show the new tests fail if the enrollment binding is removed, `internal/tpm/tpm.go` was temporarily patched so the XMSS branch built the enrollment from the quote's own fields instead of looking it up (simulating a verifier that trusts the quote). Result:

```
--- FAIL: TestCrossProcessVerifierGateDoesNotSelfProvision
    crossprocess_enrollment_test.go:157: expected Verify to reject the substituted XMSS public key
--- FAIL: TestVerifyRejectsSwappedXMSSPubkey
    tpm_identity_test.go:150: expected rejection when the XMSS public key is substituted
--- FAIL: TestXMSSSubstitutedKeyAndSignatureRejected
    xsms_correspondence_test.go:328: expected Verify to reject the substituted XMSS public key/signature
--- FAIL: TestXSMSCrossProcessSubstitutedKeyRejectedByFreshVerifier
    ... fresh verifier did not cleanly reject the substituted XMSS key/signature ...
```

The other new tests (replay/stale, mode confusion, per-index relabel, restart, single-use, read-only gate) still passed, as expected: they do not depend on accepting a substituted pair. The patch was then reverted, `git diff --stat internal/tpm/tpm.go` is empty, and the full suite passes (§3.1). No production change remains.

## 4. Negative controls (requested list)

| # | Control | Status |
|---|---|---|
| 1 | Replayed/stale XMSS signature index | Pinned: exact replay, stale lower-after-newer, expired-with-valid-signature. See §3.2. |
| 2 | Substituted XMSS public key+sig | Pinned in-process and end-to-end cross-process (fresh verifier, shared store only). Guard sensitivity demonstrated in §3.3. |
| 3 | RSA-in-XMSS-mode rejection | Pinned both directions (RSA-PSS labelled XMSS; XMSS-labelled RSA). |
| 4 | Ephemeral per-index public key binding | Pinned: 32 distinct keys per seed, cross-index signature rejection, live index relabel. |
| 5 | Index persistence across restart | Pinned: same leaf/key/seed, dropped in-memory state, rebuilt attestor continues at index 4, disk counter `4`, old quotes verify, replay rejected. |
| 6 | Single-use advance | Pinned: 5 consecutive indexes 0–4, each single-use, all replays rejected. |

Additional negative: the verifier gate does not self-provision (`TestVerifierEnrollmentGateIsReadOnly`, and pre-existing `TestCrossProcessVerifierGateDoesNotSelfProvision`).

Not negative-controlled here (and not claimed): a compromised/malicious issuer that calls `ProvisionEnrollment`/`GenerateQuote` with an arbitrary `(node,index,key)` triple. The gate binds quotes to issuer-provisioned records; it does not attest the issuer's integrity.

## 5. Non-claims and ceilings

- No Lean theorem, no matrix row, no formal claim. The correspondence is empirical and Go-only (§2.1, §2.3).
- The construction used by the code (`buildHashSigPublicKey`, `signStatefulHashDigestWithPublicKey`) is a SHA-256-based per-index hash signature; the tests do not establish conformance to any standard XMSS/SLH-DSS specification, and no independent/reference implementation is used. A consistent mis-implementation of both the signer and the verifier in the repo would not be caught by these tests, because they exercise the repo's own pair and the enrollment wiring.
- No hardware-TPM claim: tests use software CAs and in-process attestors. The production `linux,has_tpm` build gate (`enforceProductionHardwareTPMBuild`) is separate and is not exercised here.
- No cross-host/network claim: the cross-process case uses child OS processes of the same test binary with a shared temporary directory and no sockets, TLS, or second machine. True cross-host deployment is not exercised by these tests.
- No throughput, latency, or scale claim; runtimes in test output are test execution times, not benchmarks. No WAN or multi-node-scale claim.
- Enrollment is bounded: `maxEnrollmentsPerNode = 64` (`identity.go:55`) with oldest-first eviction from the in-memory map. With `MOHAWK_TPM_IDENTITY_STATE_DIR` unset, an evicted record is gone, so a legitimate old quote can later fail the existence gate; with the durable store set, the lookup falls back to disk. This is a designed bound, not a tested guarantee beyond the 64-entry behavior (not separately tested).
- The replay watermark is the last verified index, not the maximum (observed: a genuine index 1 was rejected after index 2 with `replay index 1 <= 2`, while in-order 0,1,2 passes). This is fail-closed but limits out-of-order verification. It is documented here and flagged in §6; it is not patched and not pinned by a committed test.
- Issuer trust is a residual: the enrollment record is plain JSON with no signature; trust rests on the issuer process and store permissions. A compromised issuer can enroll any `(node,index,key)` triple, and a verifier cannot distinguish that from legitimate issuance.
- The tests are white-box (in-package) and use unexported helpers; they pin wiring and guards, not the cryptographic primitive's security.

## 6. What remains empirical; open questions for the paper/review brief

Remaining empirical work (all outside this artifact):

1. A differential test against an independent XMSS/hash-based-signature implementation, if any "XMSS" naming is to be carried into a paper claim. None is used here.
2. A real two-host or network-partition test for the cross-process path; current evidence is cross-process only.
3. Concurrency verification (the race detector was unavailable: `CGO_ENABLED=1` not set).
4. Behavior at the 64-entry eviction boundary in in-memory-only mode, and certificate rotation with a reused index (not tested).

Open questions:

- Should the replay watermark be the maximum verified index instead of the last? Current code is last-wins; the observed out-of-order rejection is fail-closed but could reject a valid quote from a parallel/out-of-order verifier.
- Is 64 per-node in-memory enrollments the right bound given the disk fallback, and should eviction be logged/metricized?
- Can the enrollment record be signed or otherwise attested so a verifier does not have to trust the issuer process wholesale?
- Is the cross-process helper's child-process model sufficient evidence for the paper's "cross-host" wording, or is a separate two-host test required?

## 7. Reproduction

```
cd /c/Users/rwill/Sovereign-Mohawk-Proto
go test ./internal/tpm/... -count=1
go vet ./internal/tpm/...
go build ./...
```

New tests only: `go test ./internal/tpm/ -run 'TestXMSS|TestXSMS' -v`.
Cross-process substituted-key case: `go test ./internal/tpm/ -run TestXSMSCrossProcessSubstitutedKeyRejectedByFreshVerifier -v` (spawns three child processes via `TestXSMSCrossProcessHelper`).

- Lean (unchanged tree): `cd proofs && lake build LeanFormalization Specification Refinement` → `Build completed successfully (8410 jobs)`, exit 0. No Lean file was added or modified.
- CI check scripts that do not regenerate artifacts: `python3 scripts/ci/check_doc_provenance.py` → pass (exit 0; it reports the checked-in audit document as a historical checkpoint behind HEAD (not a current audit) and the 2026-04-19 report carries a SUPERSEDED banner), `python3 scripts/ci/check_claim_counts.py` → pass (50 matrix rows, 5 standing assumptions), `python3 scripts/ci/lint_formal_proof_claims.py --repo-root .` → exit 0 (93 Lean files, 7 protected docs).
- `make audit-ready-check` and `make docs-check` were not run: `make` is not installed in this shell environment, and the full audit target regenerates tracked artifacts under `results/proofs/`, which I did not modify. The constituent read-only checks above were run directly.