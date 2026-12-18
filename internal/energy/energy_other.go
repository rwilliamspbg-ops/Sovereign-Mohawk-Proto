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

//go:build !linux

package energy

import "errors"

// Open returns an unavailable meter on platforms without a portable RAPL
// interface. The BFT benchmark reports this explicitly instead of inventing
// joules.
func Open() Meter {
	return &unavailableMeter{source: "unavailable", err: errors.New("energy meter not supported on this platform")}
}
