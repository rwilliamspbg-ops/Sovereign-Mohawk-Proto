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

package dpwire

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// lockFile acquires an exclusive handle lock on path and returns a function
// that releases it. The lock file is opened with no sharing mode, so a second
// process cannot open it while the ledger is live. The OS releases the handle
// when the holder exits, including on a crash.
//
// This is a local single-host lock: it does not coordinate multiple hosts.
func lockFile(path string) (func() error, error) {
	np, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(
		np,
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		0, // no sharing: exclusive single-writer lock
		nil,
		windows.OPEN_ALWAYS,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		return nil, fmt.Errorf("create lock file: %w", err)
	}
	return func() error {
		return windows.CloseHandle(h)
	}, nil
}
