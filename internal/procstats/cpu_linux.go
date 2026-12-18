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

package procstats

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// processCPUTime reads utime/stime from /proc/self/stat. The fields are in
// clock ticks; Linux clocks are normally 100 Hz, which is the conventional
// value used here. The probe is intentionally simple and fail-closed.
func processCPUTime() (float64, error) {
	raw, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		return 0, fmt.Errorf("procstats: read /proc/self/stat: %w", err)
	}
	closeParen := strings.LastIndex(string(raw), ")")
	if closeParen < 0 {
		return 0, fmt.Errorf("procstats: malformed /proc/self/stat")
	}
	fields := strings.Fields(string(raw[closeParen+1:]))
	if len(fields) < 13 {
		return 0, fmt.Errorf("procstats: malformed /proc/self/stat fields")
	}
	utime, err := strconv.ParseUint(fields[11], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("procstats: parse utime: %w", err)
	}
	stime, err := strconv.ParseUint(fields[12], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("procstats: parse stime: %w", err)
	}
	return float64(utime+stime) / 100.0, nil
}
