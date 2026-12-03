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

// Package dpmechanism provides the differential-privacy mechanism and
// accountant layer for the Sovereign-Mohawk federated-learning update path.
//
// The ZK circuit is not a DP mechanism: it proves a deterministic relation
// over a seeded, bounded PRF perturbation. This package is the separate
// additive-noise layer that can provide (epsilon, delta)-DP when an integrator
// supplies a valid sensitivity, clipping norm, and privacy budget. The circuit
// still proves no distributional or DP property.
//
// The accountant delegates to internal.RDPAccountant, the fixed-alpha
// accountant whose RDP-to-(epsilon, delta) conversion and composition ledger
// are covered by proofs/LeanFormalization/Theorem2RDP.lean and
// proofs/Refinement/RDPAccountant.lean. Mechanisms in this package evaluate
// their RDP at the accountant's alpha, so composition and conversion cannot
// drift between the mechanism and the ledger.
package dpmechanism
