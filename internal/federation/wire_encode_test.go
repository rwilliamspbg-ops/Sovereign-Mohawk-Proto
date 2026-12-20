package federation

import (
	"bytes"
	"crypto/ed25519"
	"testing"
	"time"
)

// The optimized encoder must produce byte-identical output to the original
// field-by-field loop; only the internal buffering changes.
func TestEncodeGradientIsByteIdenticalToReference(t *testing.T) {
	g := &GradientMessage{
		GradientID:       "grad-1",
		SourceNodeID:     "node-a",
		SourceTierNodeID: "tier-b",
		AggregationRound: 7,
		DimensionCount:   4,
		GradientData:     []float64{1.5, -2.25, 0, 1e300},
		Norm:             3.75,
		Timestamp:        time.Unix(1700000000, 123456789),
		PathHops:         []string{"hop-a", "hop-b"},
		Proof:            []byte{0xde, 0xad, 0xbe, 0xef},
	}

	got := encodeGradient(g)

	// Reference implementation: the original unsized-buffer, per-element loop.
	ref := new(bytes.Buffer)
	// New payloads carry a 1-byte wire version; unsigned gradients are version 1.
	ref.WriteByte(gradientWireVersionLegacy)
	writeString(ref, g.GradientID)
	writeString(ref, g.SourceNodeID)
	writeString(ref, g.SourceTierNodeID)
	writeUint64(ref, g.AggregationRound)
	writeUint32(ref, uint32(len(g.GradientData)))
	for _, v := range g.GradientData {
		writeFloat64(ref, v)
	}
	writeFloat64(ref, g.Norm)
	writeUint64(ref, uint64(g.Timestamp.UnixNano()))
	writeUint32(ref, uint32(len(g.PathHops)))
	for _, hop := range g.PathHops {
		writeString(ref, hop)
	}
	writeByteSlice(ref, g.Proof)

	if !bytes.Equal(got, ref.Bytes()) {
		t.Fatalf("encodeGradient diverged from reference\ngot:  %x\nwant: %x", got, ref.Bytes())
	}

	// Round-trip must still decode to an equivalent message.
	decoded, err := decodeGradient(bytes.NewReader(got))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded.GradientID != g.GradientID ||
		decoded.SourceNodeID != g.SourceNodeID ||
		decoded.SourceTierNodeID != g.SourceTierNodeID ||
		decoded.AggregationRound != g.AggregationRound ||
		decoded.DimensionCount != g.DimensionCount ||
		len(decoded.GradientData) != len(g.GradientData) ||
		decoded.Norm != g.Norm ||
		len(decoded.PathHops) != len(g.PathHops) ||
		!bytes.Equal(decoded.Proof, g.Proof) {
		t.Fatalf("round-trip mismatch: %+v", decoded)
	}
	for i := range g.GradientData {
		if decoded.GradientData[i] != g.GradientData[i] {
			t.Fatalf("GradientData[%d] = %v, want %v", i, decoded.GradientData[i], g.GradientData[i])
		}
	}
	if !decoded.Timestamp.Equal(g.Timestamp) {
		t.Fatalf("Timestamp = %v, want %v", decoded.Timestamp, g.Timestamp)
	}
}

// An empty gradient must still encode cleanly.
func TestEncodeGradientEmptyFields(t *testing.T) {
	g := &GradientMessage{}
	got := encodeGradient(g)
	if len(got) == 0 {
		t.Fatal("encoded payload is empty")
	}
	decoded, err := decodeGradient(bytes.NewReader(got))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded.DimensionCount != 0 || len(decoded.PathHops) != 0 {
		t.Fatalf("unexpected decode: %+v", decoded)
	}
}

// A signed gradient round-trips through the wire format and still verifies
// against the pinned key; tampering with the vector must break verification.
func TestEncodeDecodeSignedGradientRoundTrip(t *testing.T) {
	priv := ed25519.NewKeyFromSeed(bytesRepeat(0x61, 32))
	pub, ok := priv.Public().(ed25519.PublicKey)
	if !ok {
		t.Fatal("ed25519 public key")
	}
	g := &GradientMessage{
		GradientID:       "grad-signed",
		SourceNodeID:     "node-a",
		AggregationRound: 9,
		DimensionCount:   3,
		GradientData:     []float64{1.5, -2.25, 0},
		Timestamp:        time.Unix(1700000000, 0),
	}
	for _, v := range g.GradientData {
		g.Norm += v * v
	}
	g.NodeSignature = ed25519.Sign(priv, gradientSigningMessage(g))

	decoded, err := decodeGradient(bytes.NewReader(encodeGradient(g)))
	if err != nil {
		t.Fatalf("decode signed gradient: %v", err)
	}
	if !bytes.Equal(decoded.NodeSignature, g.NodeSignature) {
		t.Fatal("signature did not round-trip")
	}
	registry, err := NewNodeKeyRegistry(map[string]ed25519.PublicKey{"node-a": pub})
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	if err := registry.VerifyGradient(decoded); err != nil {
		t.Fatalf("verified gradient failed verification: %v", err)
	}

	tampered := *decoded
	tampered.GradientData[0]++
	if err := registry.VerifyGradient(&tampered); err == nil {
		t.Fatal("tampered gradient verified against the pinned key")
	}

	// An unsigned gradient is version 1 and must not verify.
	unsigned := *decoded
	unsigned.NodeSignature = nil
	if decoded2, err := decodeGradient(bytes.NewReader(encodeGradient(&unsigned))); err != nil {
		t.Fatalf("decode unsigned gradient: %v", err)
	} else if registry.VerifyGradient(decoded2) == nil {
		t.Fatal("unsigned gradient verified against the pinned key")
	}
}
