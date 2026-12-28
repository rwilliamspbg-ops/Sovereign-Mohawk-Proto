package federation

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

var testTime = time.Unix(1700000000, 0).UTC()

// testBindingConfig builds an ON configuration from deterministic keys.
func testBindingConfig(t *testing.T) (*AggregateBindingConfig, ed25519.PublicKey) {
	t.Helper()
	priv := ed25519.NewKeyFromSeed(bytesRepeat(0x5a, 32))
	pub, ok := priv.Public().(ed25519.PublicKey)
	if !ok {
		t.Fatal("ed25519 public key")
	}
	return &AggregateBindingConfig{SigningKey: priv, VerifierKey: append(ed25519.PublicKey(nil), pub...)}, pub
}

// testHandler builds an RPC handler with an explicit binding config (nil =
// flag off) without listening on a socket.
func testHandler(t *testing.T, cfg *AggregateBindingConfig) *RPCHandler {
	t.Helper()
	// Keep the ambient environment from turning the flag on in tests that
	// exercise the default path; the explicit field is what matters.
	t.Setenv(EnvAggregateOutputBinding, "false")
	h, err := newRPCHandler(TierConfig{
		TierID:                 "test-tier",
		MinQuorumSize:          6,
		ByzantineToleranceFrac: 0.33,
		MaxBufferedGradients:   1000,
	}, "127.0.0.1:0", nil, nil, nil, 0, nil)
	if err != nil {
		t.Fatalf("newRPCHandler: %v", err)
	}
	h.bindingConfig = cfg
	return h
}

// testInputs returns n deterministic input gradients for one round.
func testInputs(n, dim int) []*GradientMessage {
	inputs := make([]*GradientMessage, 0, n)
	for i := 0; i < n; i++ {
		vector := make([]float64, dim)
		for j := range vector {
			vector[j] = float64(i*dim+j) / 7.0
		}
		inputs = append(inputs, &GradientMessage{
			GradientID:       string(rune('a' + i)),
			SourceNodeID:     "child-" + string(rune('a'+i)),
			SourceTierNodeID: "test-tier",
			AggregationRound: 7,
			DimensionCount:   dim,
			GradientData:     vector,
			Timestamp:        testTime,
		})
	}
	return inputs
}

// flushOnce buffers inputs and runs one synchronous aggregation, returning the
// aggregate delivered to the callback (nil if the round was skipped).
func flushOnce(t *testing.T, h *RPCHandler, inputs []*GradientMessage) *GradientMessage {
	t.Helper()
	var mu sync.Mutex
	var got *GradientMessage
	h.SetAggregationCallback(func(a *GradientMessage) {
		mu.Lock()
		got = a
		mu.Unlock()
	})
	for _, g := range inputs {
		// bufferGradient appends to the round buffer and cannot fail; the
		// aggregation itself is what the callback observes.
		h.bufferGradient(g)
	}
	h.flushPendingAggregations(t.Context())
	mu.Lock()
	defer mu.Unlock()
	return got
}

// TestAggregateBindingOffIsBitIdentical verifies the default-off invariant:
// no binding is attached, the Multi-Krum math and n_used are unchanged, and
// the wire encoding is the legacy one (no binding bytes).
func TestAggregateBindingOffIsBitIdentical(t *testing.T) {
	inputs := testInputs(6, 8)

	t.Run("unset flag leaves aggregates unbound", func(t *testing.T) {
		t.Setenv(EnvAggregateOutputBinding, "")
		h := testHandler(t, nil)
		agg := flushOnce(t, h, inputs)
		if agg == nil {
			t.Fatal("expected an aggregate with the flag off")
		}
		if agg.OutputBinding != nil {
			t.Fatal("flag off produced an aggregate with an AG-05 binding")
		}

		// Independent Multi-Krum reference with the same f and m.
		updates := make([][]float64, len(inputs))
		for i, g := range inputs {
			updates[i] = g.GradientData
		}
		mean, _, _, err := internal.MultiKrumAggregate(updates, 1, 0)
		if err != nil {
			t.Fatalf("reference Multi-Krum: %v", err)
		}
		if !reflect.DeepEqual(mean, agg.GradientData) {
			t.Fatalf("aggregate changed with the flag off:\n got %v\nwant %v", agg.GradientData, mean)
		}

		// The legacy wire encoding for an unbound aggregate must equal the
		// encoding of the same fields built without any AG-05 support.
		legacy := &GradientMessage{
			GradientID:     agg.GradientID,
			Timestamp:      agg.Timestamp,
			DimensionCount: agg.DimensionCount,
			GradientData:   agg.GradientData,
			Norm:           agg.Norm,
		}
		if got, want := encodeGradient(agg), encodeGradient(legacy); string(got) != string(want) {
			t.Fatal("unbound aggregate wire encoding differs from the legacy field set")
		}
		if got := encodeGradient(agg)[0]; got != gradientWireVersionLegacy && got != gradientWireVersionSigned {
			t.Fatalf("unbound aggregate uses wire version %d, want 1/2", got)
		}
	})

	t.Run("explicit false flag leaves aggregates unbound", func(t *testing.T) {
		t.Setenv(EnvAggregateOutputBinding, "false")
		h := testHandler(t, nil)
		agg := flushOnce(t, h, inputs)
		if agg == nil || agg.OutputBinding != nil {
			t.Fatal("explicit false flag produced a binding")
		}
	})
}

// TestAggregateBindingOnSignVerifyRoundTrip checks that an ON aggregation
// produces a binding that verifies against the exact inputs and output.
func TestAggregateBindingOnSignVerifyRoundTrip(t *testing.T) {
	cfg, pub := testBindingConfig(t)
	h := testHandler(t, cfg)
	inputs := testInputs(6, 8)

	agg := flushOnce(t, h, inputs)
	if agg == nil {
		t.Fatal("expected an aggregate with the flag on")
	}
	if agg.OutputBinding == nil {
		t.Fatal("flag on produced an aggregate with no AG-05 binding")
	}
	if err := VerifyAggregate(agg, pub, inputs); err != nil {
		t.Fatalf("bound aggregate failed verification against its inputs: %v", err)
	}
	// The signature must be over the round and both digests.
	if err := VerifyBinding(agg.OutputBinding, pub, agg.AggregationRound,
		mustInputDigest(t, inputs), mustOutputDigest(t, agg)); err != nil {
		t.Fatalf("VerifyBinding failed: %v", err)
	}
	// Inbound verification (as a receiving tier would do) accepts the same
	// aggregate when it carries the binding.
	h2 := testHandler(t, cfg)
	if err := h2.verifyInboundBinding(agg); err != nil {
		t.Fatalf("inbound verification rejected a valid bound aggregate: %v", err)
	}
}

// TestAggregateBindingRejectsTampering verifies fail-closed behavior: a
// tampered output digest, a tampered input digest, a tampered vector, and a
// tampered signature are all rejected.
func TestAggregateBindingRejectsTampering(t *testing.T) {
	cfg, pub := testBindingConfig(t)
	h := testHandler(t, cfg)
	inputs := testInputs(6, 8)
	agg := flushOnce(t, h, inputs)
	if agg == nil || agg.OutputBinding == nil {
		t.Fatal("expected a bound aggregate")
	}
	goodInput := mustInputDigest(t, inputs)
	goodOutput := mustOutputDigest(t, agg)

	t.Run("tampered output digest", func(t *testing.T) {
		tampered := *agg.OutputBinding
		tampered.OutputDigest = flipHex(goodOutput)
		copy := *agg
		copy.OutputBinding = &tampered
		if err := VerifyAggregate(&copy, pub, inputs); err == nil {
			t.Fatal("tampered output digest verified")
		}
	})

	t.Run("tampered input digest", func(t *testing.T) {
		tampered := *agg.OutputBinding
		tampered.InputDigest = flipHex(goodInput)
		copy := *agg
		copy.OutputBinding = &tampered
		if err := VerifyAggregate(&copy, pub, inputs); err == nil {
			t.Fatal("tampered input digest verified")
		}
	})

	t.Run("tampered aggregate vector", func(t *testing.T) {
		tampered := *agg
		tampered.GradientData = append([]float64(nil), agg.GradientData...)
		tampered.GradientData[0] += 1.0
		if err := VerifyAggregate(&tampered, pub, inputs); err == nil {
			t.Fatal("tampered aggregate vector verified")
		}
	})

	t.Run("tampered signature", func(t *testing.T) {
		tampered := *agg.OutputBinding
		tampered.Signature = append([]byte(nil), agg.OutputBinding.Signature...)
		tampered.Signature[0] ^= 0xff
		copy := *agg
		copy.OutputBinding = &tampered
		if err := VerifyAggregate(&copy, pub, inputs); err == nil {
			t.Fatal("tampered signature verified")
		}
	})

	t.Run("wrong round", func(t *testing.T) {
		if err := VerifyBinding(agg.OutputBinding, pub, agg.AggregationRound+1, goodInput, goodOutput); err == nil {
			t.Fatal("binding verified for the wrong round")
		}
	})
}

// TestAggregateBindingConsumerFailsClosed simulates a client that applies an
// aggregate only after verifying it. A forged/tampered aggregate must not be
// applied; the verified one must be.
func TestAggregateBindingConsumerFailsClosed(t *testing.T) {
	cfg, pub := testBindingConfig(t)
	h := testHandler(t, cfg)
	inputs := testInputs(6, 8)
	agg := flushOnce(t, h, inputs)
	if agg == nil || agg.OutputBinding == nil {
		t.Fatal("expected a bound aggregate")
	}

	type consumer struct {
		applied [][]float64
	}
	apply := func(c *consumer, a *GradientMessage) error {
		if err := VerifyAggregate(a, pub, inputs); err != nil {
			return err // fail closed: never apply an unverified aggregate
		}
		c.applied = append(c.applied, append([]float64(nil), a.GradientData...))
		return nil
	}

	ok := &consumer{}
	if err := apply(ok, agg); err != nil {
		t.Fatalf("verified aggregate was rejected by the consumer: %v", err)
	}
	if len(ok.applied) != 1 {
		t.Fatalf("consumer applied %d times, want 1", len(ok.applied))
	}

	tampered := *agg
	tampered.GradientData[3] += 100.0
	rejected := &consumer{}
	if err := apply(rejected, &tampered); err == nil {
		t.Fatal("consumer applied a tampered aggregate")
	}
	if len(rejected.applied) != 0 {
		t.Fatal("consumer applied a rejected aggregate")
	}

	unbound := *agg
	unbound.OutputBinding = nil
	if err := apply(&consumer{}, &unbound); err == nil {
		t.Fatal("consumer applied an unbound aggregate with the flag on")
	}
}

// TestAggregateBindingMissingOrInvalidKeyFailsClosed verifies that an enabled
// flag with a missing/invalid key (or an unknown flag value) is a hard
// configuration error, and that constructing a handler fails closed.
func TestAggregateBindingMissingOrInvalidKeyFailsClosed(t *testing.T) {
	t.Run("missing key file", func(t *testing.T) {
		t.Setenv(EnvAggregateOutputBinding, "1")
		t.Setenv(EnvAggregateBindingKeyFile, "")
		if _, err := LoadAggregateBindingConfig(); err == nil {
			t.Fatal("enabled flag without a key file did not fail closed")
		}
	})

	t.Run("invalid key file", func(t *testing.T) {
		dir := t.TempDir()
		bad := filepath.Join(dir, "bad.key")
		if err := os.WriteFile(bad, []byte("not-a-key"), 0o600); err != nil {
			t.Fatalf("write key: %v", err)
		}
		t.Setenv(EnvAggregateOutputBinding, "1")
		t.Setenv(EnvAggregateBindingKeyFile, bad)
		if _, err := LoadAggregateBindingConfig(); err == nil {
			t.Fatal("enabled flag with an invalid key did not fail closed")
		}
	})

	t.Run("short key material", func(t *testing.T) {
		dir := t.TempDir()
		bad := filepath.Join(dir, "short.key")
		if err := os.WriteFile(bad, []byte("00112233"), 0o600); err != nil {
			t.Fatalf("write key: %v", err)
		}
		t.Setenv(EnvAggregateOutputBinding, "1")
		t.Setenv(EnvAggregateBindingKeyFile, bad)
		if _, err := LoadAggregateBindingConfig(); err == nil {
			t.Fatal("enabled flag with a 2-byte key did not fail closed")
		}
	})

	t.Run("unknown flag value", func(t *testing.T) {
		t.Setenv(EnvAggregateOutputBinding, "yes")
		if _, err := LoadAggregateBindingConfig(); err == nil {
			t.Fatal("unknown flag value did not fail closed")
		}
	})

	t.Run("handler construction fails closed", func(t *testing.T) {
		t.Setenv(EnvAggregateOutputBinding, "1")
		t.Setenv(EnvAggregateBindingKeyFile, "")
		if _, err := newRPCHandler(TierConfig{TierID: "x", MinQuorumSize: 3}, "127.0.0.1:0", nil, nil, nil, 0, nil); err == nil {
			t.Fatal("handler construction succeeded with an enabled but unconfigured binding")
		}
	})
}

// TestAggregateBindingRuntimeMismatchSkipsRound verifies fail-closed behavior
// when the configured signer and verifier disagree: the round must be skipped
// and no aggregate delivered.
func TestAggregateBindingRuntimeMismatchSkipsRound(t *testing.T) {
	signer := ed25519.NewKeyFromSeed(bytesRepeat(0x11, 32))
	other := ed25519.NewKeyFromSeed(bytesRepeat(0x22, 32))
	cfg := &AggregateBindingConfig{
		SigningKey:  signer,
		VerifierKey: other.Public().(ed25519.PublicKey),
	}
	h := testHandler(t, cfg)
	var delivered int
	h.SetAggregationCallback(func(*GradientMessage) { delivered++ })
	for _, g := range testInputs(6, 8) {
		h.bufferGradient(g)
	}
	h.flushPendingAggregations(t.Context())
	if delivered != 0 {
		t.Fatalf("delivered %d aggregates with a signer/verifier mismatch, want 0", delivered)
	}
	if got := h.Stats()["gradients_aggregated"]; got != int64(0) {
		t.Fatalf("gradients_aggregated = %v, want 0 after a fail-closed skip", got)
	}
}

// TestAggregateBindingDigestsAreOrderIndependentAndSensitive checks the
// digest contract: order must not matter, but adding/removing an input must.
func TestAggregateBindingDigestsAreOrderIndependentAndSensitive(t *testing.T) {
	inputs := testInputs(6, 8)
	first, err := ComputeInputDigest(inputs)
	if err != nil {
		t.Fatalf("input digest: %v", err)
	}
	reversed := append([]*GradientMessage(nil), inputs...)
	for i, j := 0, len(reversed)-1; i < j; i, j = i+1, j-1 {
		reversed[i], reversed[j] = reversed[j], reversed[i]
	}
	second, err := ComputeInputDigest(reversed)
	if err != nil {
		t.Fatalf("reversed input digest: %v", err)
	}
	if first != second {
		t.Fatal("input digest depends on gradient order")
	}

	dropped := append([]*GradientMessage(nil), inputs[1:]...)
	third, err := ComputeInputDigest(dropped)
	if err != nil {
		t.Fatalf("dropped input digest: %v", err)
	}
	if third == first {
		t.Fatal("input digest did not change when an input was dropped")
	}

	added := append(append([]*GradientMessage(nil), inputs...), inputs[0])
	fourth, err := ComputeInputDigest(added)
	if err != nil {
		t.Fatalf("added input digest: %v", err)
	}
	if fourth == first {
		t.Fatal("input digest did not change when an input was duplicated")
	}

	// Empty input sets must not produce a usable binding.
	if _, err := ComputeInputDigest(nil); err == nil {
		t.Fatal("nil input set produced a digest instead of an error")
	}
}

// TestAggregateBindingEmptyDigestsRejected checks that a binding can never be
// created or verified over empty/invalid digests.
func TestAggregateBindingEmptyDigestsRejected(t *testing.T) {
	priv := ed25519.NewKeyFromSeed(bytesRepeat(0x33, 32))
	good := makeHexDigest(t, []byte("input-set"))
	if _, err := SignBinding(priv, 1, "", good); err == nil {
		t.Fatal("signed an empty input digest")
	}
	if _, err := SignBinding(priv, 1, good, ""); err == nil {
		t.Fatal("signed an empty output digest")
	}
	if _, err := SignBinding(priv, 1, strings.Repeat("a", 63), good); err == nil {
		t.Fatal("signed a malformed input digest")
	}
	if _, err := SignBinding(priv, 1, good, strings.Repeat("z", 64)); err == nil {
		t.Fatal("signed a non-hex output digest")
	}
	b, err := SignBinding(priv, 1, good, good)
	if err != nil {
		t.Fatalf("sign valid binding: %v", err)
	}
	pub := priv.Public().(ed25519.PublicKey)
	if err := VerifyBinding(b, pub, 1, "", good); err == nil {
		t.Fatal("verified a binding with an empty input digest")
	}
	if err := VerifyBinding(b, nil, 1, good, good); err == nil {
		t.Fatal("verified a binding with a nil verifier key")
	}
	if err := VerifyBinding(nil, pub, 1, good, good); err == nil {
		t.Fatal("verified a nil binding")
	}
}

// TestAggregateBindingWireRoundTrip verifies the binding survives the
// tier-to-tier wire (versions 3/4) and that an unbound aggregate still uses
// versions 1/2.
func TestAggregateBindingWireRoundTrip(t *testing.T) {
	cfg, _ := testBindingConfig(t)
	h := testHandler(t, cfg)
	inputs := testInputs(6, 8)
	agg := flushOnce(t, h, inputs)
	if agg == nil || agg.OutputBinding == nil {
		t.Fatal("expected a bound aggregate")
	}
	pub := cfg.VerifierKey

	encoded := encodeGradient(agg)
	if encoded[0] != gradientWireVersionBinding && encoded[0] != gradientWireVersionBindingSigned {
		t.Fatalf("bound aggregate used wire version %d, want 3/4", encoded[0])
	}
	decoded, err := decodeGradient(bytes.NewReader(encoded))
	if err != nil {
		t.Fatalf("decode bound aggregate: %v", err)
	}
	if decoded.OutputBinding == nil {
		t.Fatal("binding did not survive the wire round trip")
	}
	if decoded.OutputBinding.InputDigest != agg.OutputBinding.InputDigest ||
		decoded.OutputBinding.OutputDigest != agg.OutputBinding.OutputDigest ||
		!bytes.Equal(decoded.OutputBinding.Signature, agg.OutputBinding.Signature) {
		t.Fatal("binding fields changed on the wire")
	}
	if err := VerifyAggregate(decoded, pub, inputs); err != nil {
		t.Fatalf("decoded bound aggregate failed verification: %v", err)
	}

	// An unbound aggregate must still encode/decode as version 1/2.
	unbound := *agg
	unbound.OutputBinding = nil
	legacy := encodeGradient(&unbound)
	if legacy[0] != gradientWireVersionLegacy && legacy[0] != gradientWireVersionSigned {
		t.Fatalf("unbound aggregate used wire version %d, want 1/2", legacy[0])
	}
	if _, err := decodeGradient(bytes.NewReader(legacy)); err != nil {
		t.Fatalf("decode unbound aggregate: %v", err)
	}
}

// TestAggregateBindingKeyFileFormats checks hex, base64, raw 32-byte seed and
// raw 64-byte private key loading, and rejects wrong lengths.
func TestAggregateBindingKeyFileFormats(t *testing.T) {
	seed := make([]byte, 32)
	for i := range seed {
		seed[i] = []byte{0x00, 0xff}[i%2]
	}
	priv := ed25519.NewKeyFromSeed(seed)
	dir := t.TempDir()
	cases := map[string]string{
		"hex32":  hex.EncodeToString(seed),
		"base64": base64.StdEncoding.EncodeToString(seed),
		"raw32":  string(seed),
		"raw64":  string(priv),
	}
	for name, contents := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(dir, name+".key")
			if err := os.WriteFile(path, []byte(contents+"\n"), 0o600); err != nil {
				t.Fatalf("write key: %v", err)
			}
			got, err := LoadEd25519PrivateKeyFile(path)
			if err != nil {
				t.Fatalf("load %s key: %v", name, err)
			}
			if !got.Equal(priv) {
				t.Fatalf("%s key did not round-trip", name)
			}
		})
	}

	t.Run("wrong length rejected", func(t *testing.T) {
		path := filepath.Join(dir, "short.key")
		if err := os.WriteFile(path, []byte("00112233445566778899aabbccddeeff"), 0o600); err != nil {
			t.Fatalf("write key: %v", err)
		}
		if _, err := LoadEd25519PrivateKeyFile(path); err == nil {
			t.Fatal("loaded a 16-byte key as a valid Ed25519 key")
		}
	})

	t.Run("public key file", func(t *testing.T) {
		pub := priv.Public().(ed25519.PublicKey)
		path := filepath.Join(dir, "pub.key")
		if err := os.WriteFile(path, []byte(hex.EncodeToString(pub)), 0o600); err != nil {
			t.Fatalf("write pubkey: %v", err)
		}
		got, err := LoadEd25519PublicKeyFile(path)
		if err != nil {
			t.Fatalf("load public key: %v", err)
		}
		if !got.Equal(pub) {
			t.Fatal("public key did not round-trip")
		}
	})
}

// TestAggregateBindingInboundRejectsTamperedAggregate checks that a handler
// with the flag on rejects a bound aggregate whose vector was altered after
// signing, while accepting an intact one.
func TestAggregateBindingInboundRejectsTamperedAggregate(t *testing.T) {
	cfg, _ := testBindingConfig(t)
	producer := testHandler(t, cfg)
	inputs := testInputs(6, 8)
	agg := flushOnce(t, producer, inputs)
	if agg == nil || agg.OutputBinding == nil {
		t.Fatal("expected a bound aggregate")
	}

	consumer := testHandler(t, cfg)
	if err := consumer.receiveGradient(agg); err != nil {
		t.Fatalf("consumer rejected a valid bound aggregate: %v", err)
	}

	tampered := *agg
	tampered.GradientData[2] += 5.0
	if err := consumer.receiveGradient(&tampered); err == nil {
		t.Fatal("consumer accepted an aggregate with a tampered vector")
	}
}

// helpers

func mustInputDigest(t *testing.T, inputs []*GradientMessage) string {
	t.Helper()
	d, err := ComputeInputDigest(inputs)
	if err != nil {
		t.Fatalf("input digest: %v", err)
	}
	return d
}

func mustOutputDigest(t *testing.T, agg *GradientMessage) string {
	t.Helper()
	d, err := ComputeOutputDigest(agg)
	if err != nil {
		t.Fatalf("output digest: %v", err)
	}
	return d
}

func flipHex(digest string) string {
	b, err := hex.DecodeString(digest)
	if err != nil {
		panic(err)
	}
	b[0] ^= 0x01
	return hex.EncodeToString(b)
}

func makeHexDigest(t *testing.T, seed []byte) string {
	t.Helper()
	sum := sha256.Sum256(seed)
	return hex.EncodeToString(sum[:])
}
