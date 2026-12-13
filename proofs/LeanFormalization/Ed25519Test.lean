import LeanFormalization.Ed25519

/-!
# RFC 8032 verification-vector runner (an assertion-bearing gate)

Run with:

    lake env lean --run LeanFormalization/Ed25519Test.lean

Exits non-zero if any vector fails. Matrix rows 25, 26, 28, 31, 32, 33, 38 and 40
cite this file as runtime evidence for the Ed25519/Schnorr results, so it must be
able to *fail*: the previous revision was five bare `#eval` lines, which print
their result and return success either way, and which no gate executed. This file
is deliberately NOT imported by `LeanFormalization.lean` and so is not part of the
library build -- the same convention `TraceValidator/` uses. `lake build
LeanFormalization` must have warmed the `.olean` cache first.
-/

open LeanFormalization

/-- RFC 8032 section 7.1 vectors, exercised end-to-end through the verified
    field and curve path. -/
def rfc8032Vectors : List (String × Bool) :=
  [ ("Test 1 (empty message)",
     ed25519VerifyBytes
       579488080156766215249739962176400057674288061147964324404111256169078651336588898642120458533972652238312526671324459760923016998024714157205975099201253
       11903303657706407974989296177215005343713679411332034699907763981919547054807
       []),
    ("Test 2 (1-byte message 0x72)",
     ed25519VerifyBytes
       2604543764227551040394978856254376154669993189792485657793258217155510333824551654376330196037411784801398605398066077933707964022684342094385847574674
       5609657767448528674903586191599477543993232845525898641911799861560072421437
       [114]),
    ("Test 3 (2-byte message 0xaf 0x82)",
     ed25519VerifyBytes
       563866240249227550668945488190792054184415513961832309612206561501225240416622504970733201171848882266146757853465142963844761888814415471227434939355490
       16962727616734173323702303146057009569815335830970791807500022961899349823996
       [175, 130]),
    ("SHA(abc) (64-byte message)",
     ed25519VerifyBytes
       243702531882152437155440058895703835813556932690953044918548752528278437938286781445328882339309516833741213469139222076447797227917291721965962864634588
       86791773808797903892920666661147214121107092287241781702733085717919959816172
       [221, 175, 53, 161, 147, 97, 122, 186, 204, 65, 115, 73, 174, 32, 65, 49, 18, 230, 250, 78, 137, 169, 126, 162, 10, 158, 238, 230, 75, 85, 211, 154, 33, 146, 153, 42, 39, 79, 193, 168, 54, 186, 60, 35, 163, 254, 235, 189, 69, 77, 68, 35, 100, 60, 232, 14, 42, 154, 201, 79, 165, 76, 164, 159])]

/-- Negative control: a tampered message must be rejected. Without this, a
    verifier that returns `true` unconditionally would pass the gate. -/
def negativeControls : List (String × Bool) :=
  [ ("Test 2 with the message byte flipped (0x73, not 0x72)",
     ed25519VerifyBytes
       2604543764227551040394978856254376154669993189792485657793258217155510333824551654376330196037411784801398605398066077933707964022684342094385847574674
       5609657767448528674903586191599477543993232845525898641911799861560072421437
       [115])]

def main : IO UInt32 := do
  let mut failures : Array String := #[]
  for (name, got) in rfc8032Vectors do
    if got then
      IO.println s!"  ok   {name}"
    else
      IO.println s!"  FAIL {name}: expected the verifier to accept"
      failures := failures.push name
  for (name, got) in negativeControls do
    if got then
      IO.println s!"  FAIL {name}: expected the verifier to reject"
      failures := failures.push name
    else
      IO.println s!"  ok   {name}"
  let total := rfc8032Vectors.length + negativeControls.length
  if failures.isEmpty then
    IO.println s!"RFC 8032 vectors: {total}/{total} as expected"
    return 0
  else
    IO.eprintln s!"RFC 8032 vectors: {failures.size}/{total} FAILED: {failures.toList}"
    return 1
