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

//go:build linux

package energy

import (
	"errors"
	"os"
	"strconv"
	"strings"
)

const defaultRAPLPath = "/sys/class/powercap/intel-rapl:0/energy_uj"

// Open returns a RAPL package-energy meter on Linux. If the sysfs counter is
// unavailable, it returns a meter whose Stop reports a clear error; callers
// must not treat that as zero joules.
func Open() Meter {
	if _, err := os.Stat(defaultRAPLPath); err != nil {
		return &unavailableMeter{source: "unavailable", err: errors.New("no RAPL energy_uj counter")}
	}
	return &raplMeter{path: defaultRAPLPath}
}

type raplMeter struct {
	path    string
	start   int64
	started bool
}

func (m *raplMeter) Start() {
	v, err := readUJ(m.path)
	if err != nil {
		m.start, m.started = 0, false
		return
	}
	m.start, m.started = v, true
}

func (m *raplMeter) Stop() (float64, string, error) {
	if !m.started {
		return 0, "unavailable", errors.New("RAPL meter was not started")
	}
	v, err := readUJ(m.path)
	if err != nil {
		return 0, "unavailable", err
	}
	delta := v - m.start
	if delta < 0 {
		// RAPL energy counters wrap. Treat the unsigned 64-bit delta as
		// the wrapped distance; this is conservative for the small
		// intervals used by benchmarks.
		delta = (1<<63 - 1) - m.start + v
	}
	return float64(delta) / 1e6, "rapl", nil
}

func readUJ(path string) (int64, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	text := strings.TrimSpace(string(raw))
	text = strings.TrimSuffix(text, " uJ")
	v, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, err
	}
	return v, nil
}
