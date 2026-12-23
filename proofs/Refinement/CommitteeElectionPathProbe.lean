import Refinement.CommitteeElectionPath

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
