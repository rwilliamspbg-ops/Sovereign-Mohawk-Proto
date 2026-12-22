import Mathlib.Data.List.Lex
import Mathlib.Data.List.Sort

/-! # Committee election: executable Lean oracle for the pure selection core

This file is the Lean side of the Go ↔ Lean differential slice for issue #700.
It models **only** the deterministic selection core of `ElectCommittee` in
`internal/hbft/committee_election.go`: after every candidate has been verified
(VRF proof valid, correct epoch, unique non-empty node ID), Go ranks the
candidates by their 32-byte score (the SHA-256 of `beta || nodeID`) using
`bytes.Compare` on the score followed by the node ID, takes the lowest
`targetSize` scores, and returns those IDs re-sorted lexicographically.

Everything the VRF, the beacon, the signature checks and the epoch logic do is
**out of scope** here: those are verification steps that happen before selection
and are not modelled (this is a selection-core oracle, not an election
refinement). The slice is therefore:

* in scope: pure `(score, nodeID) → selected IDs` on finite input, including
  ties (equal scores broken by node ID), under-quorum rejection, and the
  `targetSize ≤ 0` rejection that `ElectCommittee` performs before it ever
  touches a candidate;
* out of scope: VRF/Ed25519/SHA-256 computation, beacon verification, network,
  adaptive/Sybil corruption, and any aggregation (see the PR description).

Scores are modelled as 32-byte big-endian encodings of a `Nat` and node IDs as
their UTF-8 byte sequences, so the Lean order on the flat key
`scoreBytes ++ idBytes` is exactly Go's `bytes.Compare(score) then nodeID`
order: with a fixed 32-byte score prefix a flat lexicographic comparison decides
on the score first and only then on the ID.

The oracle is total, kernel-checked, and uses no `sorry`, `axiom`, or
`native_decide`. It is run in two modes:

* with **empty stdin** prints the checked-in conformance corpus
  (`proofs/committee_election_vectors.txt`) plus the oracle's result for every
  case, in the exact input grammar consumed by the Go harness;
* `--eval <file>` reads a case file in the same grammar and prints one
  `RESULT` line per case, which is how the Go differential test queries Lean
  for arbitrary (fuzzed) cases.

No `sorry`, no `axiom`, no `native_decide`.
-/

namespace CommitteeElectionOracle

/-- Length of the SHA-256 score prefix. -/
def scoreLen : Nat := 32

/-- A candidate as a flat byte key: the 32-byte score followed by the node ID's
UTF-8 bytes. Order on this type is the Lean `List Nat` lexicographic order,
which with a fixed 32-byte score prefix equals Go's
`(bytes.Compare(score), nodeID)` comparator. -/
abbrev EKey := List Nat

/-- UTF-8 bytes of a string as `Nat`s (each in `0..255`). -/
def idBytes (s : String) : List Nat :=
  (s.toUTF8).toList.map (fun b => b.toNat)

/-- Big-endian, zero-padded 32-byte encoding of a score `< 2^256`. -/
def be32 (n : Nat) : List Nat :=
  (List.range scoreLen).map (fun i =>
    let shift := scoreLen - 1 - i
    (n / 256 ^ shift) % 256)

/-- The flat key for a candidate with the given score and node ID. -/
def keyOf (score : Nat) (id : String) : EKey := be32 score ++ idBytes id

/-- Keys sorted by the Lean lexicographic order (score first, then node ID). -/
def sortedKeys (keys : List EKey) : List EKey :=
  keys.insertionSort (r := (· ≤ ·))

/-- The selected node IDs: the ID suffixes of the `target` lowest keys, then
re-sorted lexicographically (the runtime's final `sort.Strings`). -/
def selectedIDs (target : Nat) (valid : List EKey) : List (List Nat) :=
  (((sortedKeys valid).take target).map (fun k => k.drop scoreLen)).insertionSort (r := (· ≤ ·))

/-- Fail-closed selection outcomes. The error tags mirror the Go sentinel
errors of the slice (`invalidTarget`, `underQuorum`); no cryptographic or
liveness claim is attached to them. -/
inductive OracleError where
  | invalidTarget
  | underQuorum (valid target : Nat)
  deriving DecidableEq, Repr

/-- Pure selection control flow: reject a zero target (as `ElectCommittee`
does before looking at candidates) and reject an under-quorum candidate set;
otherwise return the selected IDs. -/
def selectCommittee (target : Nat) (valid : List EKey) : Except OracleError (List (List Nat)) :=
  if target = 0 then .error .invalidTarget
  else if valid.length < target then .error (.underQuorum valid.length target)
  else .ok (selectedIDs target valid)

/-! ### Vector corpus -/

/-- A conformance case: an ID, a target size, the verified candidates, and the
oracle's own result (never hand-copied). -/
structure Case where
  id : String
  target : Nat
  keys : List EKey
  expected : Except OracleError (List (List Nat))
  deriving Repr

/-- Build a case from `(score, nodeID)` pairs; the expected result is computed
by the oracle, so the checked-in corpus cannot drift from the model. -/
def mkCase (id : String) (target : Nat) (entries : List (Nat × String)) : Case :=
  let keys := entries.map (fun e => keyOf e.1 e.2)
  { id := id, target := target, keys := keys, expected := selectCommittee target keys }

/-- Honest majority: 5 candidates, target 3, all scores distinct. -/
def caseHonestMajority : Case :=
  mkCase "honest_majority_n5_t3" 3
    [(11, "n01"), (7, "n02"), (40, "n03"), (3, "n04"), (25, "n05")]

/-- Score tie: the two lowest scores are equal, so the node ID break decides
(`n02` before `n09`). -/
def caseScoreTie : Case :=
  mkCase "score_tie_n4_t3" 3 [(5, "n09"), (5, "n02"), (9, "n05"), (1, "n07")]

/-- Full tie: all scores equal, so the result is purely the lexicographic ID
order of the first `target` IDs. -/
def caseFullTie : Case :=
  mkCase "full_tie_n4_t2" 2 [(8, "n03"), (8, "n01"), (8, "n02"), (8, "n04")]

/-- Under-quorum: fewer valid candidates than the target. -/
def caseUnderQuorum : Case :=
  mkCase "under_quorum_n3_t4" 4 [(2, "a"), (1, "b"), (3, "c")]

/-- Empty candidate set. -/
def caseEmpty : Case :=
  mkCase "empty_n0_t1" 1 []

/-- Single candidate, target 1. -/
def caseSingle : Case :=
  mkCase "single_n1_t1" 1 [(42, "only")]

/-- Target equal to the valid count (exact fit). -/
def caseExactFit : Case :=
  mkCase "exact_fit_n3_t3" 3 [(1, "c"), (2, "a"), (3, "b")]

/-- Non-positive target is rejected before candidates are considered, even
when candidates exist. -/
def caseZeroTarget : Case :=
  mkCase "zero_target" 0 [(1, "a"), (2, "b")]

/-- Boundary shape for Theorem 1's profile: 9 candidates with 5 Byzantine
scores. Selection is purely score-based and does **not** enforce the `5/9`
guard — that guard is a separate liveness/safety assumption (Theorem 1), not a
property of this core; this case only pins the ordering behaviour on a
`f/n = 5/9` composition. -/
def caseBoundary5of9 : Case :=
  mkCase "boundary_5of9_n9_t4" 4
    [(100, "b01"), (101, "b02"), (102, "b03"), (103, "b04"), (104, "b05"),
     (1, "h01"), (2, "h02"), (3, "h03"), (4, "h04")]

/-- Duplicate IDs are not representable here: `ElectCommittee` rejects them
before selection, so the oracle's input domain is unique IDs (the Go harness
only feeds verified candidates). -/
def cases : List Case :=
  [ caseHonestMajority, caseScoreTie, caseFullTie, caseUnderQuorum, caseEmpty,
    caseSingle, caseExactFit, caseZeroTarget, caseBoundary5of9 ]

/-! ### Text grammar -/

/-- Space-separated decimal bytes, e.g. `[97, 98]` → `"97 98"`. -/
def bytesStr (bs : List Nat) : String :=
  String.intercalate " " (bs.map toString)

/-- One candidate line: `<idLen> <idBytes...> <32 scoreBytes...>`. -/
def renderKey (k : EKey) : String :=
  let id := k.drop scoreLen
  s!"{id.length} {bytesStr id} {bytesStr (k.take scoreLen)}"

/-- One result line: `RESULT <id> OK <k> <idLen> <idBytes...>...` or
`RESULT <id> ERR <tag> [<valid> <target>]`. -/
def renderResult (c : Case) : String :=
  match c.expected with
  | .ok ids =>
    let body := ids.map (fun id : List Nat => s!"{id.length} {bytesStr id}") |> String.intercalate " "
    s!"RESULT {c.id} OK {ids.length} {body}"
  | .error .invalidTarget => s!"RESULT {c.id} ERR invalidTarget"
  | .error (.underQuorum valid target) => s!"RESULT {c.id} ERR underQuorum {valid} {target}"

/-- The checked-in corpus: a header, one `CASE` block per case, and the
oracle's result line for it. -/
def renderVectors : String :=
  let header := "# committee_election_vectors v1"
    ++ "\n# generated by: cd proofs && lake env lean --run LeanFormalization/CommitteeElectionOracle.lean < /dev/null"
    ++ "\n# grammar: CASE <id> <target> <n> | <idLen> <idBytes...> <32 scoreBytes...> | RESULT ..."
    ++ "\n# cases are generated by Lean from CommitteeElectionOracle.cases; do not edit by hand."
  let body := cases.flatMap (fun c =>
    ["CASE " ++ c.id ++ " " ++ toString c.target ++ " " ++ toString c.keys.length]
      ++ c.keys.map renderKey
      ++ [renderResult c])
  header ++ "\n" ++ String.intercalate "\n" body ++ "\n"

/-! ### Parser (for `--eval`) -/

def tokenize (line : String) : List String :=
  (((line.split ' ').map (fun s => s.toString)).filter (fun s => !s.isEmpty)).toList

def nonEmptyLines (s : String) : List String :=
  ((((s.replace "" "").split '
').map (fun s => s.toString)).filter (fun s => !s.isEmpty)).toList

def parseNat? (s : String) : Option Nat := s.toNat?

def parseNatD (s : String) : Nat := (s.toNat?).getD 0

/-- Parse a list of decimal tokens into `Nat`s, failing if any is not a
non-negative integer. -/
def parseNats (tokens : List String) : Option (List Nat) :=
  match tokens with
  | [] => some []
  | t :: rest =>
    match parseNat? t with
    | none => none
    | some n =>
      match parseNats rest with
      | none => none
      | some ns => some (n :: ns)

/-- Parse `<idLen> <idBytes...> <32 scoreBytes...>` into a flat key. -/
def parseKey (tokens : List String) : Option EKey :=
  match tokens with
  | idLenTok :: rest =>
    let idLen := parseNatD idLenTok
    let idTokens := rest.take idLen
    let scoreTokens := rest.drop idLen
    if scoreTokens.length != scoreLen then none
    else
      match parseNats idTokens, parseNats scoreTokens with
      | some id, some score =>
        if id.all (fun n => n ≤ 255) && score.all (fun n => n ≤ 255) then some (score ++ id)
        else none
      | _, _ => none
  | [] => none

/-- A parsed case: `CASE <id> <target> <n>` followed by `n` key lines. -/
structure ParsedCase where
  id : String
  target : Nat
  keys : List EKey
  deriving Repr

/-- Flush a pending case. -/
def flushCase : Option (String × Nat × List EKey) → List ParsedCase
  | some (i, t, ks) => [{ id := i, target := t, keys := ks }]
  | none => []

/-- Parse a whole case file (comments and blank lines ignored; `RESULT` lines
are ignored so the same file can carry expected results). -/
def parseCases (input : String) : List ParsedCase :=
  let rec loop (ls : List String) (acc : List ParsedCase) (cur : Option (String × Nat × List EKey)) :
      List ParsedCase :=
    match ls with
    | [] => acc ++ flushCase cur
    | line :: rest =>
      let toks := tokenize line
      match toks with
      | "CASE" :: id :: target :: _ =>
        loop rest (acc ++ flushCase cur) (some (id, parseNatD target, []))
      | _ =>
        match cur, parseKey toks with
        | some (i, t, ks), some k => loop rest acc (some (i, t, ks ++ [k]))
        | _, _ => loop rest acc cur
  loop (nonEmptyLines input) [] none

/-! ### Entry point -/

/-- Run one parsed case and render its result line. -/
def evalCase (c : ParsedCase) : String :=
  match selectCommittee c.target c.keys with
  | .ok ids =>
    let body := ids.map (fun id : List Nat => s!"{id.length} {bytesStr id}") |> String.intercalate " "
    s!"RESULT {c.id} OK {ids.length} {body}"
  | .error .invalidTarget => s!"RESULT {c.id} ERR invalidTarget"
  | .error (.underQuorum valid target) => s!"RESULT {c.id} ERR underQuorum {valid} {target}"

/-- Run the oracle: read a case file from stdin and print one result line per
case. With **empty stdin** it prints the checked-in corpus instead (the
regeneration entry point), so the same binary serves both corpus output and
`--eval` without command-line arguments. The Go harness pipes cases in, which
are never empty.

No `sorry`, no `axiom`, no `native_decide`.
-/
def runStdin : IO Unit := do
  let stdin ← IO.getStdin
  let input ← stdin.readToEnd
  if input.isEmpty then
    IO.println renderVectors
  else
    for c in parseCases input do
      IO.println (evalCase c)

def main : IO Unit := runStdin

end CommitteeElectionOracle

/-- Top-level entry point: Lean's `--run` looks for a root `main`. -/
def main : IO Unit := CommitteeElectionOracle.runStdin