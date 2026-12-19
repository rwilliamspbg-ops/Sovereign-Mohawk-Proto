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

package network

import (
	"fmt"
	"os"
	"strings"
)

const (
	// classicalKEXAllowEnv is the explicit runtime opt-in for the classical-only
	// X25519 mode. It is not the default and it is not sufficient alone: the
	// mohawk_classical_kex build tag must also be set.
	classicalKEXAllowEnv = "MOHAWK_ALLOW_CLASSICAL_KEX"

	// classicalKEXBuildTag is documented in every error and in the operator
	// runbook so the requirement is not a mystery at decode time.
	classicalKEXBuildTag = "mohawk_classical_kex"
)

// classicalKEXExplicitlyAllowed reports whether both the build tag and the
// runtime opt-in are present. Either one alone leaves the downgrade denied.
func classicalKEXExplicitlyAllowed() bool {
	if !classicalKEXBuildEnabled() {
		return false
	}
	raw := strings.ToLower(strings.TrimSpace(os.Getenv(classicalKEXAllowEnv)))
	switch raw {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// ensureKEXModeAllowed rejects the classical-only mode unless the process has
// opted in twice over: build tag plus runtime flag. Hybrid is always allowed.
// The error is typed so callers and tests can branch on
// errors.Is(err, ErrClassicalDowngradeDenied) instead of string matching.
func ensureKEXModeAllowed(mode KEXMode) error {
	if mode != KEXModeX25519 {
		return nil
	}
	if classicalKEXExplicitlyAllowed() {
		return nil
	}
	return fmt.Errorf("%w: mode %q requires build tag %s and %s=1; refusing to fall back to classical-only key exchange",
		ErrClassicalDowngradeDenied, mode, classicalKEXBuildTag, classicalKEXAllowEnv)
}
