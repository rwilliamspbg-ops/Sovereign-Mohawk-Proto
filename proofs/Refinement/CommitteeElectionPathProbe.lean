import Refinement.CommitteeElectionPath

open Refinement.CommitteeElectionPath

/-!
# Axiom probe for `Refinement.CommitteeElectionPath`

Prints the axioms relied on by the key declarations of the
VRF-to-Go path module. The gate `scripts/check_committee_path.py` requires:

* no `sorryAx` in the output, and
* every reported dependency to be one of the standard foundation axioms
  (`propext`, `Classical.choice`, `Quot.sound`).

This is a kernel-trust probe: it does not replace the proofs, it checks that
no declaration smuggles in an axiom, a `sorry`, or `native_decide`.
-/

#print axioms Refinement.CommitteeElectionPath.beBytes_inj
#print axioms Refinement.CommitteeElectionPath.be64_inj
#print axioms Refinement.CommitteeElectionPath.be32_inj
#print axioms Refinement.CommitteeElectionPath.lp_inj
#print axioms Refinement.CommitteeElectionPath.flatMap_lp_inj
#print axioms Refinement.CommitteeElectionPath.rootPreimage_prefix
#print axioms Refinement.CommitteeElectionPath.rootPreimage_suffix
#print axioms Refinement.CommitteeElectionPath.rootPreimage_inj
#print axioms Refinement.CommitteeElectionPath.rootPreimage_append
#print axioms Refinement.CommitteeElectionPath.rootPreimageWithTag_ignored_tag
#print axioms Refinement.CommitteeElectionPath.alpha_inj_of_hash32
#print axioms Refinement.CommitteeElectionPath.alpha_tag_ne
#print axioms Refinement.CommitteeElectionPath.scoreKeys_eq_32
#print axioms Refinement.CommitteeElectionPath.goSelected_eq_oracle_of_32
#print axioms Refinement.CommitteeElectionPath.selectCommittee_perm_eq
#print axioms Refinement.CommitteeElectionPath.goElectPath_invalidTarget
#print axioms Refinement.CommitteeElectionPath.goElectPath_underQuorum
#print axioms Refinement.CommitteeElectionPath.goElectPath_ok
#print axioms Refinement.CommitteeElectionPath.goElectPath_ok_32
#print axioms Refinement.CommitteeElectionPath.goElectPath_perm_eq
#print axioms Refinement.CommitteeElectionPath.goPath_correspondence
#print axioms Refinement.CommitteeElectionPath.beaconPreimage_split
#print axioms Refinement.CommitteeElectionPath.beaconPreimage_prefix
#print axioms Refinement.CommitteeElectionPath.beaconPreimage_incl_ne

/-! ## Fixed-vector preimage byte harness (runtime gate) -/

/-- The fixed vector used by both the Lean probe and
`TestElectCommittee_PathBytes`: epoch 0x0102030405060708, randomness 0..31,
signer "node-signer", issued-at 42, beacon hash SHA-256 of the beacon
preimage, domain "sovereign-mohawk/v1", selected ["alpha","beta","gamma"],
and a candidate with beta `5,16,...` and node ID "candidate-1". -/
def vecEpoch : Nat := 0x0102030405060708
def vecRandomness : Bytes := (List.range 32).map (fun i => i % 256)
def vecSigner : Bytes := [110, 111, 100, 101, 45, 115, 105, 103, 110, 101, 114]
def vecIssuedAt : Bytes := be64 42
def vecBeaconHash : Bytes :=
  [192, 108, 155, 238, 148, 19, 234, 191, 108, 227, 155, 219, 70, 38, 137, 170,
   59, 59, 220, 204, 36, 129, 58, 211, 62, 55, 43, 234, 109, 102, 205, 149]
def vecDomain : Bytes :=
  [115, 111, 118, 101, 114, 101, 105, 103, 110, 45, 109, 111, 104, 97, 119, 107,
   47, 118, 49]
def vecSelected : List Bytes :=
  [ [97, 108, 112, 104, 97], [98, 101, 116, 97], [103, 97, 109, 109, 97] ]
def vecBeta : Bytes :=
  (List.range 32).map (fun i => (i * 11 + 5) % 256)
def vecNodeId : Bytes := [99, 97, 110, 100, 105, 100, 97, 116, 101, 45, 49]
def vecCandidate : VettedCandidate :=
  { nodeId := vecNodeId, beta := vecBeta }

def joinComma (xs : List String) : String :=
  match xs with
  | [] => ""
  | x :: rest =>
      match rest with
      | [] => x
      | _ => x ++ "," ++ joinComma rest

def bytesCsv (b : Bytes) : String :=
  joinComma (b.map (fun x => toString x))

#eval IO.println ("BYTES beacon_preinclude " ++ bytesCsv (beaconPreimage vecEpoch vecRandomness vecSigner vecIssuedAt true))
#eval IO.println ("BYTES beacon_exinclude " ++ bytesCsv (beaconPreimage vecEpoch vecRandomness vecSigner vecIssuedAt false))
#eval IO.println ("BYTES beacon_hash " ++ bytesCsv vecBeaconHash)
#eval IO.println ("BYTES alpha " ++ bytesCsv (alpha vecEpoch vecBeaconHash vecDomain))
#eval IO.println ("BYTES root " ++ bytesCsv (rootPreimage vecEpoch vecBeaconHash vecSelected))
#eval IO.println ("BYTES score " ++ bytesCsv (scorePreimage vecCandidate))
