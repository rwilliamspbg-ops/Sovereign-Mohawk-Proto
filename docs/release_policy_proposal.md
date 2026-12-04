# Release Policy Proposal — Sovereign Mohawk Proto

> **Status:** proposal, not active policy (2026-12-04). This document does not
> assert that any proposed control exists. `docs/VERIFY_RELEASE.md` describes
> what the current release workflows actually do; this document says what a
> minimal viable release policy should require. The frozen authority for what
> may be claimed remains `docs/CLAIM_BOUNDARY_V1.md` and
> `docs/AUDIT_ASSURANCE_STATUS.md`.

## 1. Why a policy is needed

The current release process publishes through three workflows to one GitHub
Release, with per-artifact checksums and individual keyless signatures, but no
single signed manifest, no artifact-binding provenance for files, no release
gate that blocks publication on tests/Lean/scan results, and an unsigned tag.
That is enough for integrity checking by a determined verifier, and not enough
to answer “were these bytes built from this commit by this workflow?”. A policy
should close the highest-value gaps without pretending the project has a
commercial release function.

## 2. Existing posture (verified from the workflows)

| Control | Current state | Source |
|---|---|---|
| Build on tag | `release-assets.yml` and `slsa-provenance-and-signing.yml` trigger on `v*` tags | workflow YAML |
| Container images | Four images built/pushed to GHCR; OCI archives rebuilt separately | `release-assets.yml` |
| Source/image SBOM | `sbom-source.spdx.json` and per-image SBOMs generated | `release-assets.yml`, `sbom-action` |
| Checksums | `SHA256SUMS`/`SHA512SUMS` for binaries/wheel | `slsa-provenance-and-signing.yml` |
| Individual signatures | Cosign keyless signatures + certificates for 4 binaries and the wheel | same |
| Image attestation | Buildx provenance/SBOM attestations on the aggregator image | SLSA workflow |
| In-toto | `layout.json` + `*.link` generated after tests/govulncheck | `in-toto-supply-chain.yml` |
| Dependency scanning | `govulncheck`, Trivy, CodeQL in security workflows | security workflows |
| Action pinning | Most actions pinned by SHA; a few mutable tags remain | workflow audit |
| Release gate | **None**: no publish job `needs:` tests/Lean/scan; existence check only | all publish workflows |
| Tag signing | **None**: tags are annotated but unsigned | `git verify-tag v2.2.0-rc1` |
| Artifact-binding provenance | **None for files**: `slsa-provenance.json` is a hand-written template with no `subject`/digests | `slsa-provenance-and-signing.yml` |
| Complete manifest | **None**: no file lists every asset with a digest | release inventory |
| Checksum certificate | **Missing**: `SHA256SUMS.cosign.sig` ships without its certificate | release inventory |
| Binary/wheel SBOM | **Missing**: SBOM covers source and images only | release inventory |
| Reproducibility | **Not demonstrated**: unpinned network build inputs, no two-build comparison | workflow audit |
| Aggregator digest | **Unrecorded**: no digest file for the root-image aggregator | release inventory |

## 3. Proposed minimal viable policy (MVP)

The goal is a release that a third party can verify without the maintainer and
without trusting a blog post. Phase 1 is the minimum; Phase 2 and 3 are
staged so the project does not claim maturity before the controls exist.

### Phase 0 — Make the current state legible (already partly done)

- Keep `docs/VERIFY_RELEASE.md` and this proposal current; every release notes
  must state which phases apply.
- Publish the release inventory (asset names, sizes, SHA-256) as one generated
  file, not three workflow-specific checksum files.
- **Acceptance:** a third party can list every asset and its digest from the
  release alone.

### Phase 1 — Integrity and publication gating (minimum claim: “integrity-checked”)

1. **Single release manifest.** Generate `release-manifest.json` in the release
   job containing every asset, size, SHA-256, SHA-512, signature/certificate
   paths, source tag, peeled commit, workflow run ID, and builder identity.
   Sign the manifest with the same signing identity as the artifacts.
2. **Release gate.** Make every publish job `needs:` test, Lean build, formal
   bundle verification, dependency scan, and manifest validation. A failed gate
   must prevent publication, not warn. Do not use `|| echo` around verification
   steps that gate a release.
3. **No partial publishes.** Build all assets and all attestations first, then
   publish once. If a publisher fails after another has published, the release
   is inconsistent; stop and require a clean re-run, not a `--clobber` merge.
4. **Tight signing identity.** Replace `--certificate-identity-regexp '.*'`
   with the exact repository and workflow ref (e.g.
   `https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/.github/workflows/slsa-provenance-and-signing.yml@refs/tags/v*`).
   Ship the certificate for the checksum manifest, not just the blob signature.
5. **Record the aggregator digest.** Emit a `.digest` for every image, including
   the root/aggregator image, and verify the OCI archive against the pushed
   digest before publishing.
6. **No moving tags for releases.** Do not push `:latest` for release tags, or
   document that `:latest` is a moving pointer and never a release identity.
   Use immutable tag/digest references.

**Acceptance:** `sha256sum -c` passes; every asset has a manifest entry; every
signature verifies with the tight identity; the manifest verifies; a deliberate
corrupt asset fails the release job; the aggregator digest is present and the
archive matches it.

### Phase 2 — Provenance and SBOM coverage (claim: “build-attested”, not “SLSA certified”)

1. **Artifact-binding provenance.** Generate SLSA v1.0 provenance with a
   `subject` for every released file (binaries, wheel, archives, SBOMs), with
   material digests and the builder workflow run. Use a maintained generator
   (e.g. SLSA GitHub generator) rather than a hand-written template. Verify with
   `slsa-verifier`; do not claim a level until the verifier passes.
2. **SBOM coverage.** Add SBOMs for the four Go binaries and the wheel; sign
   and bind each SBOM to the artifact digest. Mark any uncovered artifact as
   “no SBOM” in the manifest rather than omitting it.
3. **Signed tag.** Use annotated, signed tags (`git tag -s` or Sigstore
   signing) and make the release workflow verify the tag before publishing.
   Publish the signing identity/key ID and the verification command. If keyless
   signing is used, bind the tag to the OIDC identity and record the certificate.
4. **Checksum manifest certificate.** Publish the certificate that verifies
   `SHA256SUMS`/`SHA512SUMS`; a signature without its certificate is not
   independently checkable.
5. **Reproducibility baseline.** Pin the runner image, base-image digests,
   action SHAs, Go/Python toolchains, and every network-installed tool
   (`benchstat`, pip packages with hashes). Run a two-build comparison and
   publish the result. Do not claim bit-reproducibility until it passes.

**Acceptance:** `slsa-verifier` passes for every file with a subject; every
binary/wheel has a bound SBOM; `git verify-tag` succeeds; a clean rebuild
matches the recorded digest (or the mismatch is documented with a cause).

### Phase 3 — Independent assurance (claim: “audited”, only after an engagement)

1. Engage an independent reviewer with the scope in `SCOPE.md` and the evidence
   index; record the engagement, scope, findings, and remediation in
   `AUDITS.md`.
2. Re-run the release gate on the audited commit; publish the audit scope,
   date, and result as an artifact, not a narrative.
3. Only then update the assurance table and public labels. Until the engagement
   closes, “audited”, “certified”, “GA”, and “production-ready” remain
   non-claims.

## 4. Signing identity and key management

**Preferred:** short-lived, keyless signing bound to a tight OIDC identity for
the release workflow. This avoids a long-lived key to leak, but it requires
trust in the OIDC issuer and the workflow ref; the certificate must be shipped
with the checksum manifest, and the identity regexp must be exact.

**If a maintainer key is used:** hardware-backed or offline, with a published
key ID, documented rotation, revocation, and recovery; separate keys for
releases vs. development; no key in CI secrets unless the workflow is trusted
and the key is scoped. A compromised key must be able to be revoked and
previously signed artifacts must remain identifiable.

**Anti-patterns to forbid:** `.*` identity regexps; signing only some assets;
a signature without its certificate; a release manifest that omits itself;
reusing a release key for non-release artifacts without separation.

## 5. Advisory and vulnerability response

- **Private reporting:** maintain a private security channel; do not require a
  public issue for exploitable reports (already stated in `SECURITY.md`).
- **Acknowledgment:** target 48 hours for an initial response (current policy).
- **Triage:** severity, affected versions, exploitability, and whether the
  issue is a claim-boundary change or a code fix.
- **Remediation:** patch on a private branch, test, cut a patched release using
  this policy, and publish an advisory with affected/ fixed versions and
  workarounds.
- **Timeline:** document targets (e.g. critical 30 days, high 90 days) and
  exceptions; do not promise a date the project cannot meet. Coordinate with
  downstream packagers.
- **Record:** every advisory, CVE request, and release note links to the
  artifact and the verification commands used.

## 6. Release checklist (operator-facing)

1. Confirm the commit and tag; verify the tag signature (Phase 2) or record that
   the tag is unsigned (Phase 0/1).
2. Run the full gate: tests, Lean build, formal bundle, scans, manifest
   validation.
3. Build all assets; generate the manifest and SBOMs; sign them.
4. Verify every artifact and signature with tight identity; verify the manifest.
5. Publish once; record the release URL, manifest digest, and workflow run ID.
6. Publish the verification record and update `AUDITS.md`/assurance status only
   if the evidence supports the stronger label.

## 7. What this proposal does not claim

It does not claim that any Phase 1–3 control is implemented, that a tag is
signed, that SLSA provenance is artifact-binding, that SBOMs cover binaries or
the wheel, that releases are reproducible, or that an external audit exists.
It is a proposal for the maintainer to adopt, phase, and verify. Until a phase
is adopted and evidenced, the corresponding public label remains out of scope.