# zk research tracks

Repo: `github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto`
Branch: `research/optional-zk-modes`
Date: 2026-11-30
Status: design doc + Goal B prototype landed; Goal C documented; Goal D research skeleton only. No change to production circuit files (`internal/zkweight_circuit.go`, `circuits/src/main.nr`).

---

## 1. Constraint-estimation policy

Every size/number in this document is tagged:

- **MEASURED** — read from a committed Go measurement artifact (not hand-waved).
- **ESTIMATE** — a reasoned number that was never benchmarked in this repo; clearly not an observed value.
- **NOT-YET-MEASURED** — no measurement exists; do not report a number even as an estimate.

Rules of the road:

1. Never assert a constraint count, latency, or throughput without a MEASURED tag and an artifact pointer, or an ESTIMATE tag that is explicitly "not measured".
2. Runtime (off-circuit) checks — Go function calls, SHA-256, HMAC, X509/XMSS verification — do **not** add R1CS constraints. Their cost is CPU-time, not constraint-count. Tagging a runtime cost as a constraint is a category error.
3. The default production path is the gnark/Groth16 `WeightUpdateCircuit` in `internal/zkweight_circuit.go`. Nothing in this research track changes that circuit or its wiring.

---

## 2. Goal B — optional Freivalds-style sampled last-layer check

### 2.1 What it is

Goal B adds an **opt-in** sampling-based consistency check on top of the default circuit proof. It is a **Freivalds-style** randomized fingerprint check: instead of a full algebraic identity over all 8 gradient components, the node reveals a handful of probed components and the aggregator re-derives a fingerprint from the broadcast vector, the statement, and the probe, comparing it to the node's round commitment.

- Default circuit: **unchanged** (no change to `internal/zkweight_circuit.go`, no new R1CS).
- Cost: **0 R1CS constraints** (off-circuit crypto). The check is purely a Go function on a separate, opt-in package `internal/optional/sampledcheck`.
- Failure model: one-sided. An honest update (weights within the declared statement) **always passes**. A tampered vector is rejected with probability `>= 1 - (1 - q)^s`, where `q` is the per-sample substitution chance and `s` is the probe count.

### 2.2 Concrete design

- **Goal-B certificate**: the node can emit a Goal-B certificate through `cmd/sampledcheck` (`Make`/`Verify`/`NewRandom`, `DefaultSamples=4`). No node-side environment gate is wired yet — `MOHAWK_GOAL_B=1` is documented intent only and is not read by the runtime.
- **Wire format**:
  ```
  certificate = magic(4) || version(1) || numSamples(2) || commitment(32) ||
                samples(numSamples x sample) || mac(32)
  sample      = index(1) || state(1) || noised(S2) || fingerprint(32)
  mac         = HMAC-SHA256(commitment, full_cert_payload)
  ```
  Default sample count: `DefaultSamples = 4` (the operational pre-filter; capped
  at `WeightCount`, the arity of the weight update). `s` is tunable and recorded
  in the result; the aggregator verifies with `Verify(st, noisedBroadcast, c)`.
- **Functions** (`internal/optional/sampledcheck/sampledcheck.go`):
  - `Make(st Statement, noised []float64, s uint64, seed uint64) (*Certificate, error)` — node-side; builds the round commitment over the full broadcast vector, reveals `s` samples, and MACs the whole thing.
  - `Verify(st Statement, noised []float64, c *Certificate) error` — aggregator-side; recomputes the commitment and checks each probed index against the broadcast vector, then the MAC. Pure Go; no constraint.
  - `NewRandom(s uint64) ([]uint64, error)` — cryptographically random distinct sample indices without replacement (the RNG is reused for the reproducible per-node seed inside `Make`).
- **Statement** (`Statement`) mirrors the gnark public inputs the default circuit binds (`weight-circuit.go`), so this package is self-contained and does not depend on the gnark circuit package.
- **Q-format boundary** (`encodeNoised`): full-precision signed Q63 code for the check; the production circuit uses its own `EncodeFixedPoint` (no shared representation).

### 2.3 Constraint estimates (Goal B)

| Quantity | Value | Tag | Evidence |
|---|---|---|---|
| Legacy compatibility circuit `WeightUpdateCircuit` constraints | 11,165 | MEASURED | `results/zk/weight-proof-latest.json` |
| Optional seeded circuit `WeightUpdateCircuitSeeded` constraints (PR #496) | 18,341 | MEASURED | `results/zk/weight-proof-seeded-latest.json` |
| Goal B added R1CS constraints | 0 | MEASURED (structural: off-circuit) | package is pure Go crypto; verified by `go build` + vet + test pass |
| Goal B round-trip CPU cost (Make + Verify, `s=4`) | 4,110 ns/op (1,808 B/op, 72 allocs/op) | MEASURED | `results/zk/goal_b_benchmark.md` |
| Goal B per-sample CPU cost | ~1.03 µs/sample | MEASURED (derived) | `results/zk/goal_b_benchmark.md` |

The 11,165 and the verifier/prove timings (`verify_mean_ms: 1.703125`, `prove_mean_ms: 55.5`) are read from the committed `results/zk/weight-proof-latest.json` artifact produced by `cmd/zkweightbench`. Goal B's CPU/GD cost is now MEASURED (see `results/zk/goal_b_benchmark.md`).

### 2.4 Files produced

- `internal/optional/sampledcheck/sampledcheck.go` — the opt-in Go function (the prototype). Verified `gofmt -l` clean; `go build ./...` exit 0; `go vet ./internal/optional/...` exit 0.
- `internal/optional/sampledcheck/sampledcheck_test.go` — Goal B verification tests: one-sided honest pass, tampered-broadcast reject, tampered-probe reject, range reject, and the tunable failure-bound property.
- `cmd/sampledcheck/main.go` — dry-run driver for the package (blank-import, not wired into production).
- No production-circuit change.

---

## 3. Goal C — TPM runtime-first attestation

### 3.1 Design principle

TPM attestation is a **runtime** property, not a circuit property. Goal C keeps attestation entirely **outside** R1CS so it adds **zero R1CS cost** to the default weight circuit. The circuit proves the weight update; the TPM layer proves the node's boot/runtime state. The two are independent and must never be fused into one constraint system.

### 3.2 File / function placement

| Concern | File / package | Role |
|---|---|---|
| Attestation core (quote, envelope, X509 leaf cert, XMSS / hash-sig signing & verification) | `internal/tpm/tpm.go` | `GenerateTPMQuote`, `Verify`, `Attestor`, `QuoteEnvelope`, hash-sig schemes |
| TPM PCR policy gate (measured boot state before startup) | `scripts/tpm_pcr_policy_gate.sh` | first step toward "the agent only starts if boot state matches a policy"; checks measured PCRs; does **not** implement remote attestation or binary measurement |
| TEE provider abstraction (SGX/SEV-SNP/TrustZone probe points) | `internal/tee/` | `Available()` probe; fail-closed until full backends; the place where a TEE would be attached at runtime |
| Production default / production-tag gating (fail-closed, development key marked) | `internal/zkprovenance/` | `production_default.go`, `production_tag.go` — production mode fails closed |
| ZK proving/verifying plumbing (gnark Groth16) | `internal/zkprover/`, `internal/zkweight_circuit.go` | untouched by Goal C |

Lookup path (runtime-first): the node-agent / orchestrator reads `internal/tpm` via its provider at request time; no code path depends on the circuit to produce or verify the attestation. `Verify` performs X509 chain validation plus RSA-PSS or XMSS hash-sig checks against the node's stored cert/index; `MOHAWK_TPM_IDENTITY_SIG_MODE` switches RSA-PSS ⇄ XMSS, with persisted XMSS index to prevent replay.

### 3.3 Zero R1CS cost guarantee

- Attestation is produced and verified in plain Go at runtime: X509 chain verification (`crypto/x509`), RSA-PSS or XMSS hash-sig (`crypto/rsa`, `sha256`, HMAC). All of this runs **outside** the Groth16 constraint system.
- The weight circuit (`internal/zkweight_circuit.go`) is neither called nor imported by `internal/tpm`. File-level coupling is zero.
- Moderate expected cost: an X509 path check + XMSS verify is O(256·32 SHA-256) constant work — a runtime constant, not a constraint. Not measured here; it is a runtime constant and is **not** reported as a constraint.

### 3.4 Constraint estimates (Goal C)

| Quantity | Value | Tag | Evidence |
|---|---|---|---|
| R1CS cost of TPM attestation | 0 | MEASURED (structural) | attestation is off-circuit Go; `go build`/vet pass with zero coupling to `internal/zkweight_circuit.go` |
| Runtime verify cost | constant X509 + XMSS verify | ESTIMATE (not measured) | no measurement artifact; runtime figure only |

---

## 4. Goal D — Nova/IVC folding research

### 4.1 Why this track exists

Goal B/C prove that per-update ZK can be lightweight and runtime-attested. Goal D investigates the research alternative: **folding schemes (Nova / IVC)**. If a per-round Groth16 proof (even with the 11,165-constraint `WeightUpdateCircuit`) is still too heavy for the epoch budget, a Nova/IVC folding scheme can batch per-round statements into one recursive proof with dramatically lower per-round prover cost — at the price of a larger single verifier key and a research-grade dependency surface.

### 4.2 Research-package skeleton

A new Go research package under the module:

```
go/nova_ivc/
  go.mod                      (module root; kept out of the production build by design)
  folding.go                  (Nova/IVC folding API: scheme config, Step, Verify, recursiveprove)
  folding_benchmark_test.go   (benchmark placeholder — NOT-YET-MEASURED)
  README.md                   (design notes, dependencies, WIP list)
```

- `folding.go` exposes the research API only (`Scheme`, `Step`, `Prove`, `Verify`) and currently **delegates to an external folding library** (e.g. `github.com/consensys/gnark/frontend/cs/r1cs` folding companions or the `sollya`-family helper, to be chosen) — no production consumer exists.
- The package is isolated: it is outside `internal/`, so `go build ./...` and CI gates never compile it unless explicitly opted in (`go test ./go/nova_ivc/...`).

### 4.3 Benchmark placeholder (honestly labelled NOT-YET-MEASURED)

The benchmark file is a **placeholder only**. It asserts nothing about Nova/IVC speed and the placeholder must not be cited as a number anywhere in the repo. Every row in the placeholder table is marked:

`benchmark status: NOT-YET-MEASURED (no Nova/IVC benchmark exists in this repo)`

The placeholder exists only to (a) show the measurement surface the final artifact must fill, and (b) prevent a future "we never measured it" surprise. Any number previously printed as a Nova/IVC figure would be a fabrication and is prohibited.

### 4.4 Constraint estimates (Goal D)

| Quantity | Value | Tag | Evidence |
|---|---|---|---|
| Nova/IVC per-round prover cost | not measured | NOT-YET-MEASURED | placeholder only; no number permitted |
| Nova/IVC recursive verifier cost | not measured | NOT-YET-MEASURED | placeholder only |
| Nova/IVC R1CS cost vs Groth16 | open research question | ESTIMATE | no artifact; do not cite a number |

**Honest-labelling rule for this track**: if you cannot point at a measured artifact, the tag is `NOT-YET-MEASURED` and you print no number, not even an estimate.

---

## 5. Artifact map

| Track | Artifact | Status |
|---|---|---|
| Goal B | `internal/optional/sampledcheck/` + `cmd/sampledcheck/` | prototype built & verified (`go build ./...` exit 0; vet exit 0) |
| Goal C | `internal/tpm/` placement documented above | documented; runtime-first, 0 R1CS |
|| Goal D | `go/nova_ivc/` | skeleton placeholder + NOT-YET-MEASURED benchmark (NOT-YET-MEASURED) |
| Production circuit | `internal/zkweight_circuit.go` | **untouched** |

## 6. Open items

1. `go/nova_ivc/` skeleton + placeholder benchmark (Goal D) — done; NOT-YET-MEASURED benchmark placeholder.
2. Goal B verification tests (`internal/optional/sampledcheck/sampledcheck_test.go`) — done: one-sided pass, tamper-reject (broadcast/probe/range), and tunable failure-bound property.
3. Publish the measured constraint/timing figure to `results/zk/` with the `go/nova_ivc` placeholder if the Nova/IVC track is ever used.
