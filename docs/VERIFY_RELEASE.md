# Verifying a Sovereign Mohawk Proto release

> **Status:** proposed verification procedure (`audit/readiness-v1`), 2026-12-04.
> This document lets a third party check a release **without asking the
> maintainer**. It describes what this repository actually does, not what it
> would like to do. Where the honest answer is "you cannot verify that", it says so.
>
> **Scope.** Research prototype. No general availability, no external audit, no
> independent review, no production-hardening claim. This document does not
> strengthen any claim. If it conflicts with
> [`docs/CLAIM_BOUNDARY_V1.md`](CLAIM_BOUNDARY_V1.md) or
> [`docs/AUDIT_ASSURANCE_STATUS.md`](AUDIT_ASSURANCE_STATUS.md), those frozen
> control documents govern and this document is wrong.
>
> **What "verified" means here.** A verifier can confirm, from public inputs:
> (a) a tag resolves to a commit and the release assets are the files the
> publishing workflows upload; (b) the bytes of those assets match published
> checksums and cryptographic signatures; (c) the Lean development at that
> commit type-checks, and the released formal bundle is internally consistent
> and matches a bundle rebuilt from the tag. A verifier **cannot** confirm that
> the binaries were compiled from that commit by that workflow, because no
> attested build, reproducible build, or artifact-binding provenance exists
> today (see §8).

---

## 0. Which release are you verifying? (read this first)

| Item | Value (observed) |
|---|---|
| Repository | `rwilliamspbg-ops/Sovereign-Mohawk-Proto` |
| Branch this document was written against | `audit/readiness-v1` |
| HEAD | `38955441fd5ceebd5cfae10d589fee277f781379` (`docs(audit): freeze claim boundary v1 and assurance status`, 2026-12-04) |
| Example release | `v2.2.0-rc1`, published 2026-11-14T01:41:30Z, 51 assets |
| Commit the tag points to | `5cfdef658f2a918f2058aaedb4278a8af98f9427` (2026-11-13, `fix(ci): drop duplicate-basename asset…`) |
| Commits between tag and HEAD | **163** |
| Tag object type | annotated tag object (`objecttype: tag`), **unsigned** |
| Release object's `target_commitish` | `"main"` (a branch name, not the tag commit) |

Two consequences that change the whole exercise:

1. **The release is not `main`.** HEAD is 163 commits past the release commit.
   Verifying a release means verifying the **tree at the tag**, not the current
   checkout. Any claim about current documentation, Lean sources, or Go code
   must be re-established at `v2.2.0-rc1` (or whichever tag you are checking).
2. **Nothing in the release object binds the assets to the tag commit.** The
   release records `target_commitish: main`. The only link between the assets
   and a commit is the workflow's checkout of the tag ref, which is recorded in
   the Actions run log, not in the release. Always re-resolve the tag yourself
   (§5.1) and record the commit you verified.

`v2.2.0-rc1` is also flagged **not** a GitHub prerelease, even though the name
contains `-rc`. `gh release create` (used by `release-assets.yml`) does not pass
`--prerelease`, and this release is not flagged prerelease, which is consistent
with that path having created it; the SLSA workflow would have set the flag from
the tag name. Do not infer maturity from the flag — infer it from the tag naming
and the notes.

---

## 1. How releases are actually produced

Five workflows touch release behavior. Only three publish GitHub Release assets
for `v*` tags; the fourth publishes the Python SDK on `sdk-v*` tags; the fifth
is a tag-time safety check that does not publish anything.

| Workflow | Trigger | What it builds / does | What it publishes | Gates publishing? |
|---|---|---|---|---|
| `.github/workflows/release-assets.yml` | `push: tags: v*`, `workflow_dispatch` (default `dry_run_only: true`) | 4 container images (orchestrator, node-agent, fl-aggregator, api-dashboard) built and **pushed to GHCR**; OCI archives rebuilt by a second build; source SBOM + per-image SBOMs; formal bundle (`make package-formal-verification-artifacts`, report generator, bundle builder); benchmark/simulator evidence; testnet tarball; npm packs | GitHub Release: benchmarks, npm, `sbom-source.spdx.json`, testnet tarball, `formal/*`, `docker/*` | **No.** The only check (`validate-release-bundle`) asserts 15 expected files exist and are non-empty. No tests, no Lean build, no scan. |
| `.github/workflows/slsa-provenance-and-signing.yml` | `push: tags: v*` (and dispatch, dry-run only) | 4 `node-agent` binaries (`CGO_ENABLED=0`) + Python SDK wheel; `SHA256SUMS`/`SHA512SUMS`; cosign keyless blob signatures on binaries+wheel and on `SHA256SUMS`; buildx provenance+SBOM attestations on the aggregator image; cosign keyless signature on the image digest | Own GitHub Release: binaries, wheel, checksums, `*.cosign.sig`, `*.cosign.crt`, `slsa-provenance.json`, image | **No.** No test, Lean, or scan gate. The post-sign `cosign verify` step ends in `|| echo "Note: …"`, so a verification failure does **not** fail the job. |
| `.github/workflows/in-toto-supply-chain.yml` | `push: tags: v*` | Go/Python tests + `govulncheck` (a real gate inside this workflow), then generates in-toto `layout.json` and `*.link` files | In-toto metadata + its own release creation/update with a generated body | Partially: this workflow's test/vuln gate blocks **its own** link generation, but not the other two publishers. |
| `.github/workflows/publish-python-sdk.yml` | `push: tags: sdk-v*` | Builds sdist+wheel, `twine check`, `sha256sums.txt`, verifies tag == `__version__` | PyPI upload (if `PYPI_API_TOKEN` is set) + SDK GitHub Release | Yes, for the SDK tag/version match only. |
| `.github/workflows/ga-tag-safety.yml` | `push: tags: v*` | Runs `scripts/enforce_ga_tag_safety.py`: for tags matching `^v\d+\.\d+\.\d+$` only (so **not** `v2.2.0-rc1`), requires the latest TPM-closure and strict go-live gate artifacts to pass | Nothing | **No.** No release job declares `needs: ga-tag-safety`. A failure does not stop publishing. |

Consequences a verifier must internalize:

* **One tag can produce a merged release written by three workflows.** `v2.2.0-rc1`
  has 51 assets and a body generated by the in-toto workflow
  ("Release v2.2.0-rc1 - In-Toto Attestations"). The workflows create/update the
  same release and upload with `--clobber`. Ordering is not specified, so the
  final asset set is the union of whatever ran, and a run can partially fail
  while others still publish.
* **There is no single release manifest.** Checksums exist per artifact class
  (§4). No file lists every asset with a digest.
* **Images are pushed before anything is validated.** `release-assets.yml` pushes
  all four images to GHCR in `build-and-push-release-images` and only then runs
  the existence check in a separate job. A broken release can still leave fresh
  images under the tag.
* **The aggregator image has no digest recorded in the release.** The SLSA
  workflow publishes `ghcr.io/<owner>/<repo>:<tag>` (and `:latest`) from the root
  `Dockerfile` (which builds `cmd/aggregator`), prints the digest to the log, and
  writes no digest file. The four `.digest` files in the release belong to the
  `sovereign-mohawk-<name>` images from `release-assets.yml`. The release body's
  example image path (`ghcr.io/rwilliamspbg-ops/Sovereign-Mohawk-Proto:v2.0.2`)
  matches the SLSA path convention, not the `sovereign-mohawk-*` path used for
  the other four.
* **`:latest` moves on every `v*` tag**, including release candidates, because the
  SLSA workflow pushes `:latest` unconditionally. `:latest` is not a pointer to a
  reviewed release.
* **The OCI archives are rebuilds, not the pushed manifests.**
  `release-assets.yml` pushes an image, then runs a second `docker buildx build
  --output type=oci` and uploads that. Nothing compares the archive's manifest
  digest to `steps.build_push.outputs.digest`. Treat the `.digest` file as the
  identity of the *pushed* image and the `.oci.tar` as a separate rebuild; prove
  equality only by pulling by digest and comparing.

---

## 2. What a third party can and cannot establish

| Question | Answer today |
|---|---|
| Are the release bytes what the workflows upload? | Partly. Per-file SHA-256 is recorded by GitHub and by the project's own checksum files; per-workflow upload lists are in the workflow YAML. But no signature covers the *set*, so a substituted asset could ship with a matching entry in an older manifest if one existed. There is no complete manifest. |
| Are the binaries signed? | Yes, individually, with keyless cosign signatures and certificates shipped as `*.cosign.sig` / `*.cosign.crt` (4 binaries + wheel). `SHA256SUMS` is signed by signature **without a shipped certificate** (see §4). |
| Does a signature prove who built it? | It proves a GitHub Actions OIDC identity signed at that time, if you check the certificate identity tightly. The documented commands use `--certificate-identity-regexp '.*'`, which accepts **any** GitHub Actions identity — that is not a binding to this repo's release workflow. |
| Is there SLSA provenance? | A file named `slsa-provenance.json` is published, but it is a **hand-written JSON template**, not generated by a build system, not signed, and not bound to any artifact (no `subject`, no artifact digests). It should be treated as a description, not evidence. The buildx image attestations are real buildx/provenance attestations attached to the image index, but they are not the released file and no SLSA level is claimed. |
| Is there an SBOM? | Yes, for the repository source and for the four container images (`sbom-source.spdx.json`, `sbom-<image>.spdx.json`). **No SBOM for the four Go binaries or the wheel.** No SBOM is signed, and none is bound to a binary digest. |
| Are the Lean proofs verified? | The Lean code compiles and the repo ships a machine-readable report plus a manifest with a Merkle root. A third party can rebuild the proofs at the tag and can verify the bundle's internal consistency. That establishes "the checked-in Lean type-checks with this toolchain", nothing about the Go binary. |
| Is the release reproducible? | Not demonstrated. No two-build comparison is performed, and several build inputs are unpinned network installs (`benchstat@latest`, `pip install build`, `pip install -e ./sdk/python[dev,flower]`, `ubuntu-latest` runner image, base image tags). Do not claim bit-reproducibility. |
| Is anything audited? | No. No external audit, no independent formal review, no security review of this release. See `docs/AUDIT_ASSURANCE_STATUS.md` (external audit: **None**). |

---

## 3. Asset inventory of the worked example (`v2.2.0-rc1`, 51 assets)

Grouped for verification. Exact names and per-asset SHA-256 digests are
available from the API:

```bash
REPO=rwilliamspbg-ops/Sovereign-Mohawk-Proto
gh api "repos/$REPO/releases/tags/v2.2.0-rc1" \
  --jq '.tag_name, .published_at, (.assets[] | "\(.name)\t\(.size)\t\(.digest)")'
```

| Group | Assets (observed) | Count | Checksum coverage | Signed |
|---|---|---|---|---|
| Go binaries | `node-agent-linux-amd64`, `-linux-arm64`, `-darwin-amd64`, `-darwin-arm64` | 4 | `SHA256SUMS` | per-file `.cosign.sig` + `.cosign.crt` |
| Python SDK | `sovereign_mohawk-2.2.0-py3-none-any.whl` | 1 | `SHA256SUMS` | `.cosign.sig` + `.cosign.crt` |
| Checksums | `SHA256SUMS`, `SHA512SUMS`, `SHA256SUMS.cosign.sig`, `sha256sums.txt` | 4 | — | one signature, **no certificate** |
| Formal evidence | `formal_validation_report.json`, `formal-verification-bundle.tar.gz`, `bundle_manifest.json`, `sha256sums.txt` | 4 | `sha256sums.txt` (coverage to be read) | none |
| Container images | 4 × `<name>-v2.2.0-rc1.oci.tar` + `<name>-v2.2.0-rc1.digest` | 8 | `.digest` files are manifest digests, not file hashes | image signed via cosign (by digest), archive not signed |
| Image SBOMs | `sbom-{orchestrator,node-agent,fl-aggregator,api-dashboard}.spdx.json` | 4 | not listed in any project checksum file | none |
| Source SBOM | `sbom-source.spdx.json` | 1 | not listed | none |
| Benchmarks/evidence | `fedavg_benchmark_compare.md`, `accelerator_backend_compare.{md,json}`, `release_performance_evidence.md`, `simulator-scale-smoke.json`, `benchmark-results.json` | 7 | not listed | none |
| In-toto | `layout.json`, `material.link`, `build.link`, `verification.link`, `materials.txt`, `products.txt`, `verification.txt` | 7 | none | none |
| Provenance | `slsa-provenance.json` | 1 | none | none |
| Misc | `ops-assistant-1.0.0.tgz`, `sovereign-map-testnet.tar.gz` | 2 | not listed | none |

Note the naming collision: `sha256sums.txt` (lowercase, 349 B) and
`SHA256SUMS` (464 B) are different files with different coverage. `SHA256SUMS`
is generated in the binary build job after exactly five build outputs (four
`node-agent-*` binaries plus the wheel), so its coverage is those five files
plus nothing else. It does not cover the SBOMs, the formal bundle, the OCI
archives, the in-toto files, or the checksum files themselves. `sha256sums.txt`
is a separate, smaller file from the formal staging step; read it to see which
paths it lists rather than assuming.

**Rule for verifiers:** never assume a checksum file covers the release. Run
`awk '{print $2}' <file>` and compare that list to the asset list you actually
received. Coverage is a property of the file, not of the release.

---

## 4. Verify, in order

Time-boxed paths: **§4.1 quick path (~5 min, integrity + signatures)**,
**§4.2 full path (~30–60 min, adds Lean rebuild)**.

### 4.1 Quick path: integrity and signatures

Prerequisites: `git`, `sha256sum` (or `shasum -a 256` on macOS), `curl`/`gh`,
`jq`, `cosign` v2.2.0 or newer (`cosign version`).

```bash
REPO=rwilliamspbg-ops/Sovereign-Mohawk-Proto
TAG=v2.2.0-rc1
mkdir -p verify-$TAG && cd verify-$TAG

# 1. Fetch the release (gh is the least error-prone way to get every asset).
gh release download "$TAG" --repo "$REPO" --dir .

# 2. Record what GitHub stored, per file. This is independent of the
#    project's own checksum files and is your substitution tripwire.
gh api "repos/$REPO/releases/tags/$TAG" \
  --jq '.assets[] | "\(.digest  sub "^sha256:";  "\t" + .name)' > github-digests.tsv
```

**4.1.1 Resolve the tag yourself and record the commit.**

```bash
git ls-remote --tags https://github.com/$REPO.git "$TAG"
# Expect the peeled line refs/tags/$TAG^{} to equal the commit you verify.
# Annotated tag object (not a commit) is what this repo has:
git cat-file -t v2.2.0-rc1        # -> tag   (annotated)
git rev-parse v2.2.0-rc1^{commit} # -> 5cfdef658f2a918f2058aaedb4278a8af98f9427
git verify-tag v2.2.0-rc1         # -> nothing verified: the tag is UNSIGNED
```

An unsigned tag means GitHub's account/repo permissions, not cryptography, are
what protect the tag. Anyone with push rights can retarget it. Confirm the tag
has not moved by re-running `git ls-remote` later and comparing the peeled SHA;
compare it to the commit you used for the Lean build (§4.2.3). If it moved,
stop and treat the release as unreproducible.

**4.1.2 Check every file against GitHub's recorded digest.**

```bash
while IFS=$'\t' read -r digest name; do
  actual=$(sha256sum "$name" | cut -d' ' -f1)
  [ "$actual" = "$digest" ] && echo "OK   $name" || echo "FAIL $name"
done < github-digests.tsv
```

This proves your copy is byte-identical to what GitHub stored for that release.
It does **not** prove GitHub stored what the workflows built (§8).

**4.1.3 Check the project's own checksum file, and read its coverage first.**

```bash
awk '{print $2}' SHA256SUMS          # which files does it actually cover?
sha256sum -c SHA256SUMS              # from the directory containing those files
```

If any listed file is missing, `sha256sum -c` reports it as failed; do not
"fix" that by downloading the file from elsewhere. Then do the same for the
formal bundle's checksum file, again reading its paths first:

```bash
awk '{print $2}' sha256sums.txt
sha256sum -c sha256sums.txt
```

**4.1.4 Verify the binary and wheel signatures.**

Each binary and the wheel ship a certificate next to its signature. Verify the
signature **and** the certificate identity; do not use `.*`.

```bash
for f in node-agent-linux-amd64 node-agent-linux-arm64 \
         node-agent-darwin-amd64 node-agent-darwin-arm64 \
         sovereign_mohawk-2.2.0-py3-none-any.whl; do
  cosign verify-blob \
    --signature "${f}.cosign.sig" \
    --certificate "${f}.cosign.crt" \
    --certificate-identity-regexp '<exact subject from the cert>' \
    --certificate-oidc-issuer 'https://token.actions.githubusercontent.com' \
    "$f" || echo "FAILED: $f"
done
```

Discover the exact identity instead of guessing — the certificate is in your
hand:

```bash
openssl x509 -in node-agent-linux-amd64.cosign.crt -noout -subject -issuer
```

Copy the subject it prints (or a regexp anchored on this repository and this
workflow file) into `--certificate-identity-regexp` and re-run. The
repository's own documentation uses `--certificate-identity-regexp '.*'`,
which only proves that *some* GitHub Actions identity signed the blob. That is
a materially weaker claim and should not be quoted as "the release workflow
signed this".

**4.1.5 The checksum signature is missing its certificate.**

`SHA256SUMS.cosign.sig` is present; there is **no** `SHA256SUMS.cosign.crt`,
unlike the binaries and wheel. The signing step redirects only stdout to the
signature file and does not pass `--output-certificate` for `SHA256SUMS`, and
cosign writes the certificate to stderr, so the certificate was not captured
into the uploaded artifact set. Consequence: you cannot complete an
independent `cosign verify-blob` of `SHA256SUMS` from the release alone.
You can still verify each binary against `SHA256SUMS` (§4.1.3) and verify each
binary's own signature (§4.1.4). Record the gap; do not conclude the checksum
signature is unavailable to everyone — it may be recoverable from the
transparency log by a maintainer, but that is not a third-party path.

**4.1.6 Container images: verify by digest, not by tag.**

```bash
# For each <name>-v2.2.0-rc1.digest, the file contains a manifest digest.
DIGEST=$(cat orchestrator-v2.2.0-rc1.digest)
cosign verify "ghcr.io/rwilliamspbg-ops/sovereign-mohawk-orchestrator@${DIGEST}" \
  --certificate-identity-regexp '<exact subject>' \
  --certificate-oidc-issuer 'https://token.actions.githubusercontent.com'

# Optional: compare the pushed manifest to the uploaded archive's manifest.
docker buildx imagetools inspect "ghcr.io/.../sovereign-mohawk-orchestrator@${DIGEST}"
```

Two separate image path conventions exist in this repo:

* `ghcr.io/<owner>/sovereign-mohawk-<component>:<tag>` — orchestrator,
  node-agent, fl-aggregator, api-dashboard (`release-assets.yml`).
* `ghcr.io/<owner>/<repo>:<tag>` and `:latest` — the aggregator image built from
  the root `Dockerfile` (`slsa-provenance-and-signing.yml`).

There is no release asset recording the aggregator image digest. If you need it,
resolve it from GHCR by tag and treat the result as unrecorded (it can move);
do not present it as a released digest. And remember `:latest` includes release
candidates.

**4.1.7 The OCI archive is not provably the pushed image.**

The release ships `<name>-<tag>.oci.tar` built by a second `docker buildx build`.
The `.digest` file records the digest of the image that was **pushed**. Nothing
in the workflow compares them. To check the archive against the digest, extract
its manifest and compare the manifest digest, or pull by digest and compare
layer digests. A mismatch does not necessarily mean fraud (cache, build
timestamps, different BuildKit invocation), but it does mean the archive is not
demonstrably the released image.

### 4.2 Full path: Lean rebuild and formal bundle

This is the only part of a release that can be independently rebuilt rather
than merely checked. It establishes: the Lean sources at the tag type-check
with the pinned toolchain, and the released formal bundle is internally
consistent and reproducible from the tag. It says nothing about the Go binary.

**4.2.1 Toolchain (pinned in the repo, not by this document).**

```bash
cat proofs/lean-toolchain        # leanprover/lean4:v4.30.0-rc2
grep mathlib proofs/lakefile.lean # mathlib4 @ v4.30.0-rc2
grep -E 'go 1\.' go.mod           # go 1.27.4
```

Use `elan` (the repo's CI does) so the Lean version comes from
`proofs/lean-toolchain`, not from your default install. The Go toolchain is
enforced by `go 1.27.4` in `go.mod` and `scripts/ensure_go_toolchain.sh`;
`GOTOOLCHAIN=go1.27.4+auto` is set in the release workflows.

**4.2.2 Rebuild the formal verification report and check it against the tree.**

```bash
git clone https://github.com/$REPO.git smp && cd smp
git checkout "$TAG"
python3 scripts/ci/generate_formal_validation_report.py --repo-root . --check
```

`--check` regenerates the report in memory and fails if any hash, module count,
theorem count, or toolchain field differs from the committed
`results/proofs/formal_validation_report.json`. A pass means the report is
faithful to the tag's tree. It does not build Lean.

**4.2.3 Build the Lean suites (this is the actual proof check).**

```bash
cd proofs
lake update
lake exe cache get        # prebuilt mathlib oleans for this exact version
lake build LeanFormalization Specification Refinement
```

`lake exe cache get` needs network and a matching cache; on a cache miss it
builds mathlib from source and will take a long time. The build is only
meaningful together with the placeholder scan, because a file that compiles
with `sorry`/`admit` still compiles:

```bash
cd ..
python3 scripts/ci/check_no_unsafe_placeholders.py
python3 scripts/ci/lint_formal_proof_claims.py --repo-root .
```

`check_no_unsafe_placeholders.py` rejects `sorry`/`admit`/unallowlisted
`axiom`. `lint_formal_proof_claims.py` is a separate heuristic for vacuous or
misleading theorem statements — it is not a proof checker.

**4.2.4 Verify the released formal bundle's internal consistency.**

The release ships `formal-verification-bundle.tar.gz`,
`formal_validation_report.json`, and `bundle_manifest.json`. Extract and run
the shipped verifier:

```bash
mkdir -p /tmp/fvbundle && tar -xzf formal-verification-bundle.tar.gz -C /tmp/fvbundle
python3 scripts/ci/verify_formal_verification_bundle.py \
  --bundle-dir /tmp/fvbundle/formal-verification-bundle
```

The verifier recomputes SHA-256 for every file listed in
`bundle_manifest.json`, recomputes the Merkle root over
`sha256(path:digest)` leaves, and cross-checks the report's
`input_merkle_root` against the manifest's `report_input_merkle_root` and every
report input hash. Observed values at `v2.2.0-rc1`: 75 files in the manifest,
Merkle root `93c1ec507f020c70573c30394e15a836b48cdad69b6074a86a33c81833a3bae3`,
report input Merkle root
`6c1b2128bf5d5a35450de8ad048583b7c5ab4c9690059c3e3764e42f3ffa3734`, 71
input files, 835 theorem symbols, Lean `v4.30.0-rc2`, mathlib `v4.30.0-rc2`,
Go `1.27.4`, gnark-crypto
`v0.22.1-0.20261109214502-1b28c4e97311`.

What this proves: the bundle is self-consistent, and the report is bound to the
input file hashes it was generated from. What it does not prove: that the
inputs are the tag's sources (compare the manifest's hashes to a fresh
`build_formal_verification_bundle.py` run at the tag), that the proofs are
sound beyond Lean's kernel and the stated axioms, or anything about the Go
implementation.

**4.2.5 Tie the bundle to the tag.**

```bash
# From a clean checkout of the tag, rebuild the bundle and compare digests.
git checkout "$TAG"
make package-formal-verification-artifacts
python3 scripts/ci/build_formal_verification_bundle.py
sha256sum results/proofs/formal-verification-bundle.tar.gz
sha256sum formal-verification-bundle.tar.gz   # the released copy
```

Equal digests mean the released bundle is exactly what this repo's tooling
produces from that tag. Different digests may still be legitimate (timestamps
inside the tar, file ordering) — in that case compare
`bundle_manifest.json` contents and the Merkle root, which are the semantically
meaningful parts. This is the closest available substitute for an attested
build, and it is still not a signature: you are trusting the tag and the tool
version you ran.

### 4.3 Refinement "runners" — what they are

The repo has two refinement-adjacent checks. Neither is a Lean proof of
refinement and neither executes the Go implementation.

```bash
# (a) Symbol/drift check: required symbols exist in the named Lean and Go files.
python3 scripts/check_refinement.py \
  --lean proofs/Specification/System.lean --go internal/ --json

# (b) Theorem/runtime formula drift: regexes from proofs/theorem_claims.json
#    must still appear in the named runtime files.
python3 scripts/ci/check_theorem_runtime_consistency.py
```

What they actually do: `check_refinement.py` asserts that a fixed list of
declared names appears as substrings (Lean) or regex matches (Go) in specific
files, and that the files exist. It is a drift alarm, not a semantics check —
renaming a proof, reordering it, or changing its statement while keeping the
name passes it. `check_theorem_runtime_consistency.py` does the same for a
separate claims table. They are useful and cheap; they are not evidence that
the Go implementation implements the proven model. That gap is stated in
`docs/CLAIM_BOUNDARY_V1.md` §1–§2 and in the assurance table
(Go↔Lean correspondence: **Partial / empirical**).

The shipped `results/proofs/refinement_check.json` is an output of (a) from a
CI run. It records which symbols were found; it does not record a refinement
proof.

### 4.4 Provenance and in-toto: how to read them without over-trusting them

```bash
jq . slsa-provenance.json
```

Expect a hand-written statement with `predicateType`
`https://slsa.dev/provenance/v1.0`, a `buildDefinition.buildType` naming the
SLSA GitHub generator, and a `runDetails.builder.id` of
`https://github.com/actions`. Note what is **absent**: no `subject` array, no
artifact digests, no `materials` hashes for the binaries, and no signature.
It also embeds a literal `startedOn` value produced by a command substitution
inside a quoted heredoc, i.e. the text `$(date -Iseconds)` rather than a
timestamp — check the file rather than assuming it is populated.

Consequences:

* `slsa-verifier verify-artifact slsa-provenance.json <artifact>` will fail:
  there is no subject to bind to the artifact, and the statement is not signed
  by a builder identity. Treat the file as documentation of intent.
* The real build attestations are buildx attestations attached to the
  container image index (`provenance: true`, `sbom: true` on
  `docker/build-push-action`). They are not the released JSON, they are not
  shipped as standalone files, and no SLSA level is claimed anywhere. Inspect
  them with `docker buildx imagetools inspect --format '{{json .Provenance}}'`
  or the registry attestation API if you need them.
* The in-toto files (`layout.json`, `*.link`) are generated by a separate
  workflow and shipped loose. Nothing in the release signs the set, and the
  release body's instruction to run `sha256sum -c layout.json.sha256` refers to
  a file that is **not** an asset. Verify links only with the in-toto tooling if
  you understand their step model; absence of a successful check is not itself
  evidence of tampering, and presence is not evidence of a tested build.

---

## 5. Explicit non-claims

This repository, and therefore this document, does **not** claim that a release:

1. has a signed or verified git tag (tags are annotated but unsigned);
2. was built by a trusted/attested builder, or meets any SLSA level;
3. has provenance bound to its artifacts (`slsa-provenance.json` has no
   `subject` and no artifact digests);
4. has a complete checksum manifest (no file covers all 51 assets);
5. has its checksum signature verifiable from the release alone
   (`SHA256SUMS.cosign.sig` ships without its certificate);
6. has an SBOM for its Go binaries or wheel, or a signed SBOM for anything;
7. has its OCI archives proven identical to the pushed images;
8. records the aggregator image digest;
9. is reproducible (no two-build comparison; unpinned network build inputs);
10. has been independently reviewed, audited, or approved for production use;
11. is free of vulnerabilities (a clean `govulncheck` run at tag time is a
    point-in-time scan of dependency advisories, not a security assessment);
12. is production-ready, GA, mainnet-ready, or suitable for any use where a
    cryptographic or availability failure is unacceptable.

Claims 1–12 are deliberate. Strengthening any of them requires the artifacts
named in `docs/release_policy_proposal.md`, not a better sentence here.

---

## 6. Failure triage

| Symptom | Most likely meaning | What to do |
|---|---|---|
| `git verify-tag` prints nothing | Tag is unsigned (expected in this repo) | Treat tag integrity as account-controlled; record the peeled commit and compare across two independent fetches. |
| `sha256sum -c SHA256SUMS` fails for one file | Asset was replaced/truncated after upload, or you fetched a different file | Re-download from the release URL; compare against the API `digest`. If it still fails, stop. |
| `cosign verify-blob` fails on identity | You used `.*`? No — you used a tight identity and the signer differed | Inspect the certificate subject; the signer may be a different workflow. Report; do not assume the binary is bad. |
| No `SHA256SUMS.cosign.crt` | Workflow never captured the certificate (known gap) | Verify binaries individually; note the gap in any downstream attestation you write. |
| `verify_formal_verification_bundle.py` fails on a hash | Released bundle and manifest disagree, or you extracted a partial copy | Re-extract the tarball; if it persists, the release asset set is inconsistent — report it. |
| Rebuilt bundle digest ≠ released digest | Tar metadata/ordering, or the release predates the tooling | Compare `bundle_manifest.json` and the Merkle root; record which. |
| `slsa-verifier` says no subject | Expected: the provenance has no artifact binding | Do not treat as a verifier bug. Use §4.2 for the only rebuildable evidence. |
| Lean build fails at the tag | The tag does not compile with the pinned toolchain (real finding) | Report with the exact command and error; this is the most valuable result a verifier can produce. |

---

## 7. What to do with your result

Write down, for any downstream use:

1. the tag and the peeled commit (`git rev-parse <tag>^{commit}`);
2. the date you verified and the tool versions (`cosign version`,
   `lean --version`, `lake --version`);
3. which checks passed (§4.1.2–4.1.6, §4.2.2–4.2.5) and which you skipped;
4. the explicit gaps in §5 that remain, including the unsigned tag and the
   missing checksum certificate;
5. whether you rebuilt from the tag or only downloaded the release.

"Checksums match and signatures verify" is a statement about **integrity and
publisher identity**, not about correctness, security, or fitness. The claim
boundary in `docs/CLAIM_BOUNDARY_V1.md` still governs every substantive claim
about what the software does.

---

## 8. Why this is weaker than a normal supply-chain release

The structural gaps, so a reader can see they are gaps and not omissions in
this document:

* **No artifact-binding provenance.** Provenance is supposed to say "this
  artifact was produced by this build from this input". The released
  provenance has no subject and no artifact digests; the buildx attestations
  exist only on the image. Without that link, a signature over a binary proves
  *a* signer signed *these bytes*, not that the bytes came from the tag.
* **No single signed manifest.** Three workflows publish to one release with
  `--clobber`, each with its own checksum file. There is no root of trust for
  the set.
* **No release gate.** Nothing blocks publication on test, Lean, scan, or
  gate results; `validate-release-bundle` is an existence check, and
  `ga-tag-safety` is not a dependency of any publish job.
* **No release signing identity policy.** All signing is keyless, so there is no
  key to revoke and no key record to publish; conversely there is no documented
  way to attribute a release to a human or a hardware token. See
  `docs/release_policy_proposal.md` §5.
* **Evidence is a point-in-time snapshot.** `v2.2.0-rc1` predates HEAD by 163
  commits; current main is a different artifact set.

---

## Appendix A — one-screen checklist

```
[ ] git rev-parse <tag>^{commit} recorded          (tag is unsigned; account-protected)
[ ] every asset sha256 matches the release API digest
[ ] awk '{print $2}' SHA256SUMS reviewed; sha256sum -c passes
[ ] cosign verify-blob passes for 4 binaries + wheel, with a TIGHT identity
[ ] SHA256SUMS signature: NOT verifiable from release alone (no cert) — recorded
[ ] per-image .digest values checked; cosign verify by digest passes
[ ] OCI archives compared to pushed digests (or explicitly not compared)
[ ] aggregator image digest recorded as UNRECORDED if you resolved it from GHCR
[ ] generate_formal_validation_report.py --check passes at the tag
[ ] lake build LeanFormalization Specification Refinement passes
[ ] check_no_unsafe_placeholders.py + lint_formal_proof_claims.py pass
[ ] verify_formal_verification_bundle.py passes on the extracted bundle
[ ] rebuilt bundle compared to the released bundle (digest or Merkle root)
[ ] slsa-provenance.json read; no-subject / unsigned / no-artifact-digest noted
[ ] in-toto links read; layout.json.sha256 noted as missing
[ ] §5 non-claims carried into any downstream statement
```
