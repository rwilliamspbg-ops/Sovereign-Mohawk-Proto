package test

import (
	"context"
	"testing"
	"time"

	"github.com/rwilliamspbg-ops/sovereign-mohawk-proto/internal/network"
)

func TestDefaultConfigIncludesTCPAndQUIC(t *testing.T) {
	cfg := network.DefaultConfig(0)
	if len(cfg.ListenAddrs) != 2 {
		t.Fatalf("expected two default listen addresses, got %d", len(cfg.ListenAddrs))
	}
	if cfg.KEXMode != network.KEXModeHybridX25519MLKEM768 {
		t.Fatalf("expected default KEX mode %q (hybrid), got %q", network.KEXModeHybridX25519MLKEM768, cfg.KEXMode)
	}
}

func TestTransportConfigValidationRejectsUnknownKEXMode(t *testing.T) {
	cfg := network.DefaultConfig(0)
	cfg.KEXMode = network.KEXMode("unsupported")
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected unsupported KEX mode to fail validation")
	}
}

func TestParseKEXModeAliases(t *testing.T) {
	if got := network.ParseKEXMode("hybrid"); got != network.KEXModeHybridX25519MLKEM768 {
		t.Fatalf("expected hybrid alias to parse into %q, got %q", network.KEXModeHybridX25519MLKEM768, got)
	}
	if got := network.ParseKEXMode("ml-kem-768"); got != network.KEXModeHybridX25519MLKEM768 {
		t.Fatalf("expected ml-kem-768 alias to parse into %q, got %q", network.KEXModeHybridX25519MLKEM768, got)
	}
}

func TestParseKEXModeStrictRejectsUnknown(t *testing.T) {
	if _, err := network.ParseKEXModeStrict("unknown-kex"); err == nil {
		t.Fatal("expected strict parser to reject unknown mode")
	}
}

func TestTransportConfigNormalizedCanonicalizesAliases(t *testing.T) {
	cfg := network.DefaultConfig(0)
	cfg.KEXMode = network.KEXMode("hybrid")
	normalized, err := cfg.Normalized()
	if err != nil {
		t.Fatalf("expected normalization success, got %v", err)
	}
	if normalized.KEXMode != network.KEXModeHybridX25519MLKEM768 {
		t.Fatalf("expected normalized mode %q, got %q", network.KEXModeHybridX25519MLKEM768, normalized.KEXMode)
	}
}

func TestNewHost(t *testing.T) {
	host, err := network.NewHost(context.Background(), network.DefaultConfig(0))
	if err != nil {
		t.Fatalf("expected libp2p host to initialize, got %v", err)
	}
	defer host.Close()
	if host.ID().String() == "" {
		t.Fatal("expected host peer id")
	}
}

// TestGradientProtocol creates two in-process libp2p hosts, registers the gradient
// handler on one, and verifies that the other can dial and deliver a message.
func TestGradientProtocol(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	receiver, err := network.NewHost(ctx, network.DefaultConfig(0))
	if err != nil {
		t.Fatalf("receiver host: %v", err)
	}
	defer receiver.Close()

	received := make(chan *network.GradientMessage, 1)
	network.RegisterGradientHandlerWithKEX(receiver, network.KEXModeHybridX25519MLKEM768, func(msg *network.GradientMessage) *network.GradientAck {
		received <- msg
		return &network.GradientAck{Accepted: true}
	})

	sender, err := network.NewHost(ctx, network.DefaultConfig(0))
	if err != nil {
		t.Fatalf("sender host: %v", err)
	}
	defer sender.Close()

	msg := &network.GradientMessage{
		NodeID:    "test-node",
		TaskID:    "task-1",
		Round:     1,
		Gradients: []float64{0.1, 0.2, 0.3},
	}

	ack, err := network.SendGradientWithKEX(ctx, sender, receiver.ID(), receiver.Addrs(), msg, network.KEXModeHybridX25519MLKEM768)
	if err != nil {
		t.Fatalf("SendGradient: %v", err)
	}
	if !ack.Accepted {
		t.Fatalf("expected ack.Accepted=true, got false: %s", ack.Reason)
	}

	select {
	case got := <-received:
		if got.NodeID != "test-node" || got.Round != 1 || len(got.Gradients) != 3 {
			t.Fatalf("unexpected message: %+v", got)
		}
	case <-ctx.Done():
		t.Fatal("timed out waiting for gradient message")
	}
}

func TestGradientProtocolRejectsKEXMismatch(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	receiverCfg := network.DefaultConfig(0)
	receiverCfg.KEXMode = network.KEXModeHybridX25519MLKEM768
	receiver, err := network.NewHost(ctx, receiverCfg)
	if err != nil {
		t.Fatalf("receiver host: %v", err)
	}
	defer receiver.Close()

	network.RegisterGradientHandlerWithKEX(receiver, network.KEXModeHybridX25519MLKEM768, func(msg *network.GradientMessage) *network.GradientAck {
		return &network.GradientAck{Accepted: true}
	})

	sender, err := network.NewHost(ctx, network.DefaultConfig(0))
	if err != nil {
		t.Fatalf("sender host: %v", err)
	}
	defer sender.Close()

	msg := &network.GradientMessage{NodeID: "node-a", TaskID: "task-a", Round: 1, Gradients: []float64{0.1}}
	// Classical-only is denied by the KEX gate before any mismatch check, so this
	// asserts the downgrade denial rather than a mode mismatch.
	_, err = network.SendGradientWithKEX(ctx, sender, receiver.ID(), receiver.Addrs(), msg, network.KEXModeX25519)
	if err == nil {
		t.Fatalf("expected classical-only KEX to be denied, got success")
	}
}

func TestGradientProtocolBatch(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	receiver, err := network.NewHost(ctx, network.DefaultConfig(0))
	if err != nil {
		t.Fatalf("receiver host: %v", err)
	}
	defer receiver.Close()

	received := make(chan *network.GradientMessage, 4)
	network.RegisterGradientHandlerWithKEX(receiver, network.KEXModeHybridX25519MLKEM768, func(msg *network.GradientMessage) *network.GradientAck {
		received <- msg
		return &network.GradientAck{Accepted: true}
	})

	sender, err := network.NewHost(ctx, network.DefaultConfig(0))
	if err != nil {
		t.Fatalf("sender host: %v", err)
	}
	defer sender.Close()

	batch := []network.GradientMessage{
		{NodeID: "node-1", TaskID: "task-batch", Round: 1, Gradients: []float64{0.1, 0.2}},
		{NodeID: "node-2", TaskID: "task-batch", Round: 1, Gradients: []float64{0.2, 0.3}},
		{NodeID: "node-3", TaskID: "task-batch", Round: 1, Gradients: []float64{0.3, 0.4}},
	}

	ack, err := network.SendGradientBatchWithKEX(ctx, sender, receiver.ID(), receiver.Addrs(), batch, network.KEXModeHybridX25519MLKEM768)
	if err != nil {
		t.Fatalf("SendGradientBatchWithKEX: %v", err)
	}
	if !ack.Accepted {
		t.Fatalf("expected batch accepted, got false: %s", ack.Reason)
	}
	if ack.BatchAccepted != len(batch) {
		t.Fatalf("expected BatchAccepted=%d, got %d", len(batch), ack.BatchAccepted)
	}
	if ack.BatchRejected != 0 {
		t.Fatalf("expected BatchRejected=0, got %d", ack.BatchRejected)
	}

	for i := 0; i < len(batch); i++ {
		select {
		case got := <-received:
			if got.TaskID != "task-batch" || len(got.Gradients) != 2 {
				t.Fatalf("unexpected batch message: %+v", got)
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for batched gradient message")
		}
	}
}
