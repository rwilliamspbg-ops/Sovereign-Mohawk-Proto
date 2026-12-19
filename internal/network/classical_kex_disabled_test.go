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

//go:build !mohawk_classical_kex

package network

import (
	"errors"
	"strings"
	"testing"
)

// TestClassicalDowngradeRequiresBuildTagAndFlag proves the two-gate rule: the
// runtime flag alone is not enough, and the build tag alone is not enough.
func TestClassicalDowngradeRequiresBuildTagAndFlag(t *testing.T) {
	t.Setenv(classicalKEXAllowEnv, "1")
	if classicalKEXBuildEnabled() {
		t.Fatal("this test binary must be built without mohawk_classical_kex")
	}
	if classicalKEXExplicitlyAllowed() {
		t.Fatal("runtime flag alone must not enable the classical downgrade")
	}
	if err := ensureKEXModeAllowed(KEXModeX25519); !errors.Is(err, ErrClassicalDowngradeDenied) {
		t.Fatalf("ensureKEXModeAllowed(x25519) = %v, want ErrClassicalDowngradeDenied", err)
	} else if !strings.Contains(err.Error(), classicalKEXBuildTag) {
		t.Errorf("error = %q, want it to name the build tag %s", err, classicalKEXBuildTag)
	}
}

// TestClassicalConfigRejectedAtValidation proves the gate applies to profile
// validation and normalisation, not just to the wire sender.
func TestClassicalConfigRejectedAtValidation(t *testing.T) {
	t.Setenv(classicalKEXAllowEnv, "1")
	cfg := DefaultConfig(0)
	cfg.KEXMode = KEXModeX25519
	if err := cfg.Validate(); !errors.Is(err, ErrClassicalDowngradeDenied) {
		t.Fatalf("Validate() with classical KEX = %v, want ErrClassicalDowngradeDenied", err)
	}
	if _, err := cfg.Normalized(); !errors.Is(err, ErrClassicalDowngradeDenied) {
		t.Fatalf("Normalized() with classical KEX = %v, want ErrClassicalDowngradeDenied", err)
	}
}

// TestRegisterGradientHandlerClassicalPanics proves a classical-only handler is
// not installed in a default build: failing closed at registration beats
// accepting a downgraded connection later.
func TestRegisterGradientHandlerClassicalPanics(t *testing.T) {
	t.Setenv(classicalKEXAllowEnv, "1")
	defer func() {
		if recover() == nil {
			t.Fatal("RegisterGradientHandlerWithKEX(classical) must panic in a build without mohawk_classical_kex")
		}
	}()
	h := newNetworkTestHost(t)
	defer func() { _ = h.Close() }()
	RegisterGradientHandlerWithKEX(h, KEXModeX25519, func(*GradientMessage) *GradientAck { return nil })
}
