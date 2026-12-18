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

package energy

import "testing"

func TestMeterStopWithoutStartFailsClosed(t *testing.T) {
	m := Open()
	if _, _, err := m.Stop(); err == nil {
		t.Fatal("Stop before Start returned nil error; energy must not be fabricated")
	}
}

func TestMeterStopAfterStartReportsMeasuredOrUnavailable(t *testing.T) {
	m := Open()
	m.Start()
	joules, source, err := m.Stop()
	if err != nil {
		if source == "rapl" {
			t.Fatalf("RAPL meter failed after start: %v", err)
		}
		// No usable platform counter is an explicit unavailable result, not
		// a zero-energy measurement.
		return
	}
	if joules < 0 {
		t.Fatalf("negative joules: %v", joules)
	}
	if source != "rapl" {
		t.Fatalf("energy source = %q, want rapl", source)
	}
}
