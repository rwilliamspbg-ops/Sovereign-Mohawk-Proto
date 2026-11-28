// Copyright 2026 Sovereign-Mohawk Core Team
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package internal

import "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/zkprovenance"

// Verifier names used in provenance status output and metrics labels.
const (
	WeightVerifierName         = "weight-update-circuit"
	DataCommitmentVerifierName = "data-commitment-circuit"
	GenesisVKVerifierName      = "genesisVK"
)

// These functions only RECORD the provenance of keys that already exist.
// They do not build, cache, or initialise a key: both real circuit keys are
// still created lazily on first use behind their sync.Once guards
// (weightOnce in zkweight_circuit.go, dataCommitmentOnce in
// zksnark_circuit_verifier.go). No eager setup init() is introduced here.

// WeightSetupProvenance is the honest classification of the WeightUpdateCircuit
// VK. mpcSetupBN254 chains its "contributors" inside one process, so no
// independent party ever holds a share of the toxic waste. It is a simulated
// in-process setup, not a distributed ceremony.
func WeightSetupProvenance() zkprovenance.Provenance {
	return zkprovenance.SinglePartyDev
}

// DataCommitmentSetupProvenance is the honest classification of the
// DataCommitmentCircuit VK, for the same reason as WeightSetupProvenance.
func DataCommitmentSetupProvenance() zkprovenance.Provenance {
	return zkprovenance.SinglePartyDev
}

// WeightVerifierStatus reports the circuit-bound per-update verifier.
func WeightVerifierStatus() zkprovenance.Status {
	return zkprovenance.NewStatus(
		WeightVerifierName, "WeightUpdateCircuit", WeightSetupProvenance(), false)
}

// DataCommitmentVerifierStatus reports the circuit-bound single-scalar
// data-commitment verifier.
func DataCommitmentVerifierStatus() zkprovenance.Status {
	return zkprovenance.NewStatus(
		DataCommitmentVerifierName, "DataCommitmentCircuit", DataCommitmentSetupProvenance(), false)
}

// GenesisVKVerifierStatus reports the legacy fixed-identity verifier. It is a
// PLACEHOLDER: there is no circuit and no setup behind genesisVK, so its
// conservative provenance classification is single_party_dev (it is certainly
// not mpc_phase2 or universal_srs), with Placeholder carrying the stronger
// fact that no key generation happened at all.
func GenesisVKVerifierStatus() zkprovenance.Status {
	return zkprovenance.NewStatus(
		GenesisVKVerifierName, "", zkprovenance.SinglePartyDev, true)
}

// ZKVerifierStatuses is the full status inventory for the verifier status
// output and per-round metrics.
func ZKVerifierStatuses() []zkprovenance.Status {
	return []zkprovenance.Status{
		WeightVerifierStatus(),
		DataCommitmentVerifierStatus(),
		GenesisVKVerifierStatus(),
	}
}
