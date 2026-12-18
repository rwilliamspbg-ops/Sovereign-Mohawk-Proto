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

//go:build windows

package procstats

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

type processMemoryCounters struct {
	CB                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

var psapi = windows.NewLazySystemDLL("psapi.dll")
var getProcessMemoryInfo = psapi.NewProc("GetProcessMemoryInfo")

// peakRSSBytes uses psapi.GetProcessMemoryInfo's peak working-set field.
// psapi is not guaranteed to be present on every Windows runtime, so the
// LazySystemDLL indirection keeps the probe fail-closed rather than failing
// the whole build.
func peakRSSBytes() (uint64, error) {
	var counters processMemoryCounters
	handle, err := windows.GetCurrentProcess()
	if err != nil {
		return 0, fmt.Errorf("procstats: GetCurrentProcess: %w", err)
	}
	if err := getProcessMemoryInfo.Find(); err != nil {
		return 0, fmt.Errorf("procstats: GetProcessMemoryInfo: %w", err)
	}
	r, _, callErr := getProcessMemoryInfo.Call(
		uintptr(handle),
		uintptr(unsafe.Pointer(&counters)),
		uintptr(unsafe.Sizeof(counters)),
	)
	if r == 0 {
		if callErr != nil {
			return 0, fmt.Errorf("procstats: GetProcessMemoryInfo: %w", callErr)
		}
		return 0, fmt.Errorf("procstats: GetProcessMemoryInfo failed")
	}
	return uint64(counters.PeakWorkingSetSize), nil
}
