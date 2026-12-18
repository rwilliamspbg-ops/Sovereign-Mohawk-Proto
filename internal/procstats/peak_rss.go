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

// Package procstats exposes process peak resident-set-size (RSS) probes that
// are comparable across the Linux and Windows baseline hosts. It deliberately
// reports unavailable as an error rather than falling back to a fabricated
// zero.
package procstats

// PeakRSSBytes returns the process's high-water mark of resident set size in
// bytes, or an error when the platform does not expose one. The value is a
// peak, not a snapshot: it is useful for comparing memory behavior across
// workloads and hosts, but it is not a current allocation.
func PeakRSSBytes() (uint64, error) {
	return peakRSSBytes()
}

// ProcessCPUTime returns cumulative user+kernel CPU seconds for the current
// process. It is a separate probe from peak RSS so a host can report both
// without one masking the other.
func ProcessCPUTime() (float64, error) {
	return processCPUTime()
}
