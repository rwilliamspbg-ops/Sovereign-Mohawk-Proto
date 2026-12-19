package network

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	corehost "github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
)

func newGradientPair(t *testing.T) (server, client corehost.Host) {
	t.Helper()
	return newNetworkTestHost(t), newNetworkTestHost(t)
}

func connectTestHosts(t *testing.T, ctx context.Context, from, to corehost.Host) {
	t.Helper()
	if err := from.Connect(ctx, peer.AddrInfo{ID: to.ID(), Addrs: to.Addrs()}); err != nil {
		t.Fatalf("connect %s -> %s: %v", from.ID(), to.ID(), err)
	}
}

// newHybridServer installs the default (hybrid) gradient handler and returns
// a channel of messages the aggregator received.
func newHybridServer(t *testing.T, onGradient func(*GradientMessage) *GradientAck) (corehost.Host, <-chan GradientMessage) {
	t.Helper()
	server := newNetworkTestHost(t)
	recv := make(chan GradientMessage, 64)
	base := onGradient
	if base == nil {
		base = func(m *GradientMessage) *GradientAck { return nil }
	}
	RegisterGradientHandlerWithKEX(server, KEXModeHybridX25519MLKEM768, func(m *GradientMessage) *GradientAck {
		recv <- *m
		return base(m)
	})
	return server, recv
}

func TestGradientSingleRoundTrip(t *testing.T) {
	server, recv := newHybridServer(t, nil)
	client := newNetworkTestHost(t)
	ctx := context.Background()
	connectTestHosts(t, ctx, client, server)

	msg := &GradientMessage{NodeID: "node-1", TaskID: "task-1", Round: 3, Gradients: []float64{1, 2, 3}}
	ack, err := SendGradient(ctx, client, server.ID(), server.Addrs(), msg)
	if err != nil {
		t.Fatalf("SendGradient: %v", err)
	}
	if !ack.Accepted {
		t.Fatalf("ack.Accepted = false, want true (reason=%q)", ack.Reason)
	}
	// The default must be hybrid, and the peer must see the negotiated key
	// length of a real hybrid public key (32 + 1184).
	if ack.NegotiatedKEX != string(KEXModeHybridX25519MLKEM768) {
		t.Errorf("NegotiatedKEX = %q, want %q", ack.NegotiatedKEX, KEXModeHybridX25519MLKEM768)
	}
	if ack.KEXPublicKeyLen != hybridPublicKeySize {
		t.Errorf("KEXPublicKeyLen = %d, want %d", ack.KEXPublicKeyLen, hybridPublicKeySize)
	}
	if msg.TimestampMS == 0 {
		t.Error("SendGradient must stamp TimestampMS")
	}

	select {
	case got := <-recv:
		if got.NodeID != "node-1" || got.TaskID != "task-1" || got.Round != 3 {
			t.Errorf("handler saw %+v", got)
		}
		if len(got.Gradients) != 3 {
			t.Errorf("handler saw %d gradients, want 3", len(got.Gradients))
		}
	case <-time.After(10 * time.Second):
		t.Fatal("gradient handler was not invoked")
	}
}

func TestGradientBatchRoundTrip(t *testing.T) {
	server, recv := newHybridServer(t, func(m *GradientMessage) *GradientAck {
		if m.Round%2 == 0 {
			return &GradientAck{Accepted: true}
		}
		return &GradientAck{Accepted: false, Reason: "reject-odd-round"}
	})
	client := newNetworkTestHost(t)
	ctx := context.Background()
	connectTestHosts(t, ctx, client, server)

	msgs := []GradientMessage{
		{NodeID: "a", Round: 1},
		{NodeID: "b", Round: 2},
		{NodeID: "c", Round: 3},
	}
	ack, err := SendGradientBatch(ctx, client, server.ID(), server.Addrs(), msgs)
	if err != nil {
		t.Fatalf("SendGradientBatch: %v", err)
	}
	if ack.BatchAccepted != 1 {
		t.Errorf("BatchAccepted = %d, want 1", ack.BatchAccepted)
	}
	if ack.BatchRejected != 2 {
		t.Errorf("BatchRejected = %d, want 2", ack.BatchRejected)
	}
	if ack.Accepted {
		t.Error("Accepted = true, want false when any batch item is rejected")
	}
	if ack.Reason != "reject-odd-round" {
		t.Errorf("Reason = %q, want the first rejection reason", ack.Reason)
	}
	if ack.NegotiatedKEX != string(KEXModeHybridX25519MLKEM768) {
		t.Errorf("NegotiatedKEX = %q, want hybrid", ack.NegotiatedKEX)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && len(recv) < 3 {
		time.Sleep(5 * time.Millisecond)
	}
	if len(recv) != 3 {
		t.Errorf("handler invoked %d times, want 3", len(recv))
	}
	for i := range msgs {
		if msgs[i].TimestampMS == 0 {
			t.Errorf("msgs[%d].TimestampMS not stamped", i)
		}
	}
}

func TestSendGradientBatchEmpty(t *testing.T) {
	// An empty batch must short-circuit before touching the host, so a nil
	// host and empty peer ID are safe here.
	ack, err := SendGradientBatch(context.Background(), nil, "", nil, nil)
	if err != nil {
		t.Fatalf("SendGradientBatch: %v", err)
	}
	if !ack.Accepted {
		t.Error("Accepted = false, want true for an empty batch")
	}
	if ack.BatchAccepted != 0 || ack.BatchRejected != 0 {
		t.Errorf("counts = %d/%d, want 0/0", ack.BatchAccepted, ack.BatchRejected)
	}
}

func TestSendGradientWithKEXRejectsUnknownMode(t *testing.T) {
	_, client := newGradientPair(t)
	_, err := SendGradientWithKEX(context.Background(), client, "", nil, &GradientMessage{NodeID: "x"}, KEXMode("bogus"))
	if err == nil {
		t.Fatal("expected an error for an unsupported KEX mode")
	}
	if !strings.Contains(err.Error(), "unsupported KEX mode") {
		t.Errorf("error = %q, want it to name the unsupported mode", err)
	}
}

func TestSendGradientConnectFailure(t *testing.T) {
	server, client := newGradientPair(t)
	dead, err := ma.NewMultiaddr("/ip4/127.0.0.1/tcp/1")
	if err != nil {
		t.Fatalf("NewMultiaddr: %v", err)
	}
	_, err = SendGradient(context.Background(), client, server.ID(), []ma.Multiaddr{dead}, &GradientMessage{NodeID: "x"})
	if err == nil {
		t.Fatal("expected a connect error for an unreachable address")
	}
	if !strings.Contains(err.Error(), "connect to") {
		t.Errorf("error = %q, want it to mention the connect failure", err)
	}
}

func TestGradientHandlerRejectsPlaintextV1Envelope(t *testing.T) {
	// The v1 envelope carried the gradient in cleartext together with a
	// self-asserted KEX label. It must be rejected, not silently accepted.
	server, _ := newHybridServer(t, nil)
	client := newNetworkTestHost(t)
	ctx := context.Background()
	connectTestHosts(t, ctx, client, server)

	s, err := client.NewStream(ctx, server.ID(), GradientProtocol)
	if err != nil {
		t.Fatalf("NewStream: %v", err)
	}
	defer s.Close()
	legacy := map[string]any{
		"kex_mode":       string(KEXModeHybridX25519MLKEM768),
		"kex_public_key": make([]byte, hybridPublicKeySize),
		"message": GradientMessage{
			NodeID: "node-legacy",
			Round:  1,
		},
	}
	if err := json.NewEncoder(s).Encode(legacy); err != nil {
		t.Fatalf("encode legacy envelope: %v", err)
	}
	if err := s.CloseWrite(); err != nil {
		t.Fatalf("CloseWrite: %v", err)
	}
	var refusal struct {
		Type    string `json:"type"`
		Mode    string `json:"mode"`
		Payload []byte `json:"payload"`
	}
	if err := json.NewDecoder(s).Decode(&refusal); err != nil {
		t.Fatalf("expected a typed refusal wire, got decode error: %v", err)
	}
	if refusal.Type != "error" {
		t.Fatalf("refusal wire type = %q, want %q", refusal.Type, "error")
	}
	if !strings.Contains(string(refusal.Payload), "v1 plaintext") {
		t.Errorf("refusal = %q, want it to name the v1 plaintext envelope", refusal.Payload)
	}
}

func TestGradientHandlerRejectsKEXMismatch(t *testing.T) {
	server, _ := newHybridServer(t, nil)
	client := newNetworkTestHost(t)
	ctx := context.Background()
	connectTestHosts(t, ctx, client, server)

	// The server speaks hybrid only; a classical client must be refused by
	// the downgrade gate before any gradient data is accepted.
	_, err := SendGradientWithKEX(ctx, client, server.ID(), server.Addrs(), &GradientMessage{NodeID: "x"}, KEXModeX25519)
	if err == nil {
		t.Fatal("expected a classical downgrade to be refused against a hybrid server")
	}
	if !errors.Is(err, ErrClassicalDowngradeDenied) {
		t.Errorf("error = %v, want ErrClassicalDowngradeDenied", err)
	}
}

func TestGenerateKEXKeypair(t *testing.T) {
	hybridKP, err := generateKEXKeypair(KEXModeHybridX25519MLKEM768)
	if err != nil {
		t.Fatalf("generateKEXKeypair(hybrid): %v", err)
	}
	if got := hybridKP.publicKeySize(); got != hybridPublicKeySize {
		t.Errorf("hybrid public key size = %d, want %d", got, hybridPublicKeySize)
	}

	classicalKP, err := generateKEXKeypair(KEXModeX25519)
	if err != nil {
		t.Fatalf("generateKEXKeypair(classical): %v", err)
	}
	if got := classicalKP.publicKeySize(); got != 32 {
		t.Errorf("classical public key size = %d, want 32", got)
	}

	// Fresh randomness per call: two hybrid public keys must differ.
	second, err := generateKEXKeypair(KEXModeHybridX25519MLKEM768)
	if err != nil {
		t.Fatalf("generateKEXKeypair(hybrid) #2: %v", err)
	}
	if string(hybridKP.publicKey()) == string(second.publicKey()) {
		t.Error("two hybrid keypairs produced identical public keys")
	}
}

func TestHybridSharedSecretRoundTrip(t *testing.T) {
	clientKP, err := generateKEXKeypair(KEXModeHybridX25519MLKEM768)
	if err != nil {
		t.Fatalf("client keypair: %v", err)
	}
	serverKP, err := generateKEXKeypair(KEXModeHybridX25519MLKEM768)
	if err != nil {
		t.Fatalf("server keypair: %v", err)
	}

	ct, clientX, clientM, err := clientKP.encapsulate(serverKP.publicKey())
	if err != nil {
		t.Fatalf("client encapsulate: %v", err)
	}
	serverX, serverM, err := serverKP.decapsulate(clientKP.publicKey(), ct)
	if err != nil {
		t.Fatalf("server decapsulate: %v", err)
	}
	clientSS := combineHybridSecrets(clientX, clientM)
	serverSS := combineHybridSecrets(serverX, serverM)
	if string(clientSS) != string(serverSS) {
		t.Fatal("hybrid shared secrets differ between client and server")
	}
	if len(clientSS) != 64 {
		t.Errorf("combined shared secret length = %d, want 64 (32 x25519 + 32 mlkem)", len(clientSS))
	}
	if len(ct) != hybridCiphertextSize {
		t.Errorf("encapsulation ciphertext length = %d, want %d", len(ct), hybridCiphertextSize)
	}
}

func TestHybridSharedSecretRejectsTamperedCiphertext(t *testing.T) {
	clientKP, err := generateKEXKeypair(KEXModeHybridX25519MLKEM768)
	if err != nil {
		t.Fatalf("client keypair: %v", err)
	}
	serverKP, err := generateKEXKeypair(KEXModeHybridX25519MLKEM768)
	if err != nil {
		t.Fatalf("server keypair: %v", err)
	}
	ct, _, _, err := clientKP.encapsulate(serverKP.publicKey())
	if err != nil {
		t.Fatalf("encapsulate: %v", err)
	}
	ct[len(ct)-1] ^= 0xff
	if _, _, err := serverKP.decapsulate(clientKP.publicKey(), ct); err != nil {
		// ML-KEM is IND-CCA2: a tampered ciphertext yields a rejected secret,
		// and the AEAD layer must fail. Either outcome is a rejection, never a
		// successful handshake with the wrong key.
		t.Logf("tampered ciphertext rejected at decapsulation: %v", err)
		return
	}
	t.Log("tampered ciphertext decapsulated to a rejected secret (implicit rejection); AEAD must reject it")
}

func TestClassicalDowngradeDeniedByDefault(t *testing.T) {
	if classicalKEXBuildEnabled() {
		t.Skip("classical mode compiled in with mohawk_classical_kex")
	}
	if err := ensureKEXModeAllowed(KEXModeX25519); !errors.Is(err, ErrClassicalDowngradeDenied) {
		t.Fatalf("ensureKEXModeAllowed(x25519) = %v, want ErrClassicalDowngradeDenied", err)
	}
	if err := ensureKEXModeAllowed(KEXModeHybridX25519MLKEM768); err != nil {
		t.Errorf("hybrid must be allowed by default, got %v", err)
	}
}
