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

import "math/big"

// VerifyDataCommitmentRequest is the fail-closed entry point for a
// commitment-bound proof with round/tier context. It requires both a
// commitment and the round/tier context; missing values return typed
// errors (ErrProofCommitmentRequired / ErrProofContextRequired) instead of
// falling back to the retired genesis identity or a zero context. The pyapi
// and non-cgo tests use this so the enforcement is not cgo-only.
func VerifyDataCommitmentRequest(proofBytes []byte, commitment *big.Int, round, tier *uint64) (bool, error) {
	if commitment == nil {
		return false, ErrProofCommitmentRequired
	}
	if round == nil || tier == nil {
		return false, ErrProofContextRequired
	}
	return VerifyDataCommitmentProofContext(proofBytes, commitment, new(big.Int).SetUint64(*round), new(big.Int).SetUint64(*tier))
}
