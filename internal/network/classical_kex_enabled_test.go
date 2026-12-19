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

//go:build mohawk_classical_kex

package network

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestClassicalRoundTripWithExplicitOptIn verifies the non-default path works
// only when both the build tag and the runtime flag are present. Classical
// mode is still unencrypted against quantum-capable adversaries; it exists for
// lab migrations, not as a default.
func TestClassicalRoundTripWithExplicitOptIn(t *testing.T) {
	t.Setenv(classicalKEXAllowEnv, "1")
	if !classicalKEXExplicitlyAllowed() {
		t.Fatal("classical mode must be allowed with the build tag and runtime flag")
	}
	classicalServer := newNetworkTestHost(t)
	defer func() { _ = classicalServer.Close() }()
	classicalRecv := make(chan GradientMessage, 8)
	RegisterGradientHandlerWithKEX(classicalServer, KEXModeX25519, func(m *GradientMessage) *GradientAck {
		classicalRecv <- *m
		return nil
	})
	client := newNetworkTestHost(t)
	defer func() { _ = client.Close() }()
	ctx := context.Background()
	connectTestHosts(t, ctx, client, classicalServer)

	ack, err := SendGradientWithKEX(ctx, client, classicalServer.ID(), classicalServer.Addrs(), &GradientMessage{NodeID: "n", Round: 1}, KEXModeX25519)
	if err != nil {
		t.Fatalf("SendGradientWithKEX(classical): %v", err)
	}
	if ack.NegotiatedKEX != string(KEXModeX25519) {
		t.Errorf("NegotiatedKEX = %q, want x25519", ack.NegotiatedKEX)
	}
	if ack.KEXPublicKeyLen != 32 {
		t.Errorf("KEXPublicKeyLen = %d, want 32", ack.KEXPublicKeyLen)
	}
	select {
	case got := <-classicalRecv:
		if got.NodeID != "n" {
			t.Errorf("handler saw node %q, want n", got.NodeID)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("classical handler was not invoked")
	}

	// A hybrid-only server must refuse the classical client with a typed
	// downgrade error rather than silently negotiating.
	hybridServer, _ := newHybridServer(t, nil)
	hybridClient := newNetworkTestHost(t)
	defer func() { _ = hybridClient.Close() }()
	connectTestHosts(t, ctx, hybridClient, hybridServer)
	_, err = SendGradientWithKEX(ctx, hybridClient, hybridServer.ID(), hybridServer.Addrs(), &GradientMessage{NodeID: "x"}, KEXModeX25519)
	if err == nil {
		t.Fatal("expected a hybrid-only server to refuse a classical client")
	}
	if !strings.Contains(err.Error(), "kex mismatch") {
		t.Errorf("error = %v, want a kex mismatch rejection", err)
	}
}
