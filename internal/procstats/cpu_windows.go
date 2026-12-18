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
	"golang.org/x/sys/windows"
)

func processCPUTime() (float64, error) {
	var creation, exit, kernel, user windows.Filetime
	handle, err := windows.GetCurrentProcess()
	if err != nil {
		return 0, err
	}
	if err := windows.GetProcessTimes(handle, &creation, &exit, &kernel, &user); err != nil {
		return 0, err
	}
	return float64(filetimeTicks(&kernel)+filetimeTicks(&user)) / 1e7, nil
}

func filetimeTicks(f *windows.Filetime) int64 {
	return (int64(f.HighDateTime) << 32) | int64(f.LowDateTime)
}
