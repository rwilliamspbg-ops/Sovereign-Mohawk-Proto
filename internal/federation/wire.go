// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0
// Wire protocol: binary framing and (de)serialization for GradientMessage.
//
// Frame layout on the wire:
//   [1 byte messageType][4 byte big-endian uint32 payloadLen][payloadLen bytes payload]
// messageType: 0 = single gradient, 1 = batch, 2 = health check
//
// A single-gradient payload is the encoded GradientMessage. A batch payload is
// [4 byte uint32 count][per-gradient: 4 byte uint32 len][encoded GradientMessage]...
//
// Gradient payload layout (versioned so unsigned producers keep working on the
// unelected path):
//   [1 byte version][GradientMessage fields ...][if version == 2: 4 byte len][NodeSignature]
// version 1 = legacy unsigned gradient, version 2 = gradient with NodeSignature.
// Committee-bounded tiers only accept version 2 and verify the signature
// against the pinned node key registry.

package federation

import (
	"bytes"
	"crypto/ed25519"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"time"
	"unsafe"
)

const (
	// gradientWireVersionLegacy is the pre-signature gradient payload: the
	// original field order with no trailing signature. Unelected (legacy)
	// tiers still produce and accept it.
	gradientWireVersionLegacy byte = 1
	// gradientWireVersionSigned appends the 4-byte-length-prefixed Ed25519
	// node signature after the proof (wire version 2).
	gradientWireVersionSigned byte = 2
	// gradientWireVersionBinding appends the AG-05 OutputBinding after the
	// signature block (or after the proof when unsigned): version 3 is an
	// unsigned bound aggregate, version 4 a node-signed bound aggregate.
	// Versions 1/2 are unchanged, so a build with the binding flag off
	// produces byte-identical traffic to pre-AG-05.
	gradientWireVersionBinding       byte = 3
	gradientWireVersionBindingSigned byte = 4

	msgTypeGradient    byte = 0
	msgTypeBatch       byte = 1
	msgTypeHealthCheck byte = 2
	msgTypeHealthReply byte = 3

	ackOK  byte = 1
	ackErr byte = 0

	// Bounds on untrusted input so a malformed or hostile length prefix can't
	// trigger an unbounded allocation / OOM.
	maxFrameLen    = 512 * 1024 * 1024 // 512MB hard cap on any single frame
	maxStringLen   = 1 << 20           // 1MB per string field
	maxGradientDim = 50_000_000        // 50M float64s (~400MB) per gradient
	maxPathHops    = 10_000
	maxProofLen    = 1 << 20
	maxBatchCount  = 100_000
)

func writeUint32(buf *bytes.Buffer, v uint32) {
	var tmp [4]byte
	binary.BigEndian.PutUint32(tmp[:], v)
	buf.Write(tmp[:])
}

func writeUint64(buf *bytes.Buffer, v uint64) {
	var tmp [8]byte
	binary.BigEndian.PutUint64(tmp[:], v)
	buf.Write(tmp[:])
}

func writeFloat64(buf *bytes.Buffer, v float64) {
	writeUint64(buf, math.Float64bits(v))
}

func writeString(buf *bytes.Buffer, s string) {
	writeUint32(buf, uint32(len(s)))
	buf.WriteString(s)
}

func writeByteSlice(buf *bytes.Buffer, b []byte) {
	writeUint32(buf, uint32(len(b)))
	buf.Write(b)
}

func readUint32(r io.Reader) (uint32, error) {
	var tmp [4]byte
	if _, err := io.ReadFull(r, tmp[:]); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint32(tmp[:]), nil
}

func readUint64(r io.Reader) (uint64, error) {
	var tmp [8]byte
	if _, err := io.ReadFull(r, tmp[:]); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint64(tmp[:]), nil
}

func readFloat64(r io.Reader) (float64, error) {
	bits, err := readUint64(r)
	if err != nil {
		return 0, err
	}
	return math.Float64frombits(bits), nil
}

func readBoundedString(r io.Reader) (string, error) {
	n, err := readUint32(r)
	if err != nil {
		return "", err
	}
	if n > maxStringLen {
		return "", fmt.Errorf("string field too large: %d bytes", n)
	}
	// Read directly into the string's backing array. The previous form
	// allocated a []byte and then copied it into a string, costing two
	// allocations per string field. buf does not escape this function, so
	// aliasing it as the string's storage is safe.
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", err
	}
	if n == 0 {
		return "", nil
	}
	return unsafe.String(&buf[0], n), nil
}

func readBoundedBytes(r io.Reader, max uint32) ([]byte, error) {
	n, err := readUint32(r)
	if err != nil {
		return nil, err
	}
	if n > max {
		return nil, fmt.Errorf("byte field too large: %d bytes (max %d)", n, max)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

// gradientEncodedSize returns the exact wire size of an encoded gradient so the
// buffer can be allocated once. Every field is length-prefixed, so the total is
// a simple sum.
func gradientEncodedSize(g *GradientMessage) int {
	size := 1                     // payload version
	size += 4 + len(g.GradientID) // GradientID
	size += 4 + len(g.SourceNodeID)
	size += 4 + len(g.SourceTierNodeID)
	size += 8                       // AggregationRound
	size += 4                       // dimension count
	size += 8 * len(g.GradientData) // float64 payload
	size += 8                       // Norm
	size += 8                       // Timestamp
	size += 4                       // path hop count
	for _, hop := range g.PathHops {
		size += 4 + len(hop)
	}
	size += 4 + len(g.Proof)
	if g.NodeSignature != nil {
		size += 4 + len(g.NodeSignature)
	}
	if g.OutputBinding != nil {
		size += 4 + len(g.OutputBinding.Signature) + 4 + len(g.OutputBinding.InputDigest) + 4 + len(g.OutputBinding.OutputDigest) + 8 + 4
	}
	return size
}

// encodeGradient serializes a GradientMessage into its wire payload.
//
// The buffer is allocated once at its exact final size, so the payload costs a
// single allocation and never regrows. The previous form grew an unsized
// bytes.Buffer through len(g.GradientData) individual Write calls, reallocating
// as it doubled. Output is byte-identical (see wire_encode_test.go); only the
// buffering changes.
func encodeGradient(g *GradientMessage) []byte {
	signed := g.NodeSignature != nil
	buf := bytes.NewBuffer(make([]byte, 0, gradientEncodedSize(g)))
	switch {
	case g.OutputBinding != nil && signed:
		buf.WriteByte(gradientWireVersionBindingSigned)
	case g.OutputBinding != nil:
		buf.WriteByte(gradientWireVersionBinding)
	case signed:
		buf.WriteByte(gradientWireVersionSigned)
	default:
		buf.WriteByte(gradientWireVersionLegacy)
	}
	writeString(buf, g.GradientID)
	writeString(buf, g.SourceNodeID)
	writeString(buf, g.SourceTierNodeID)
	writeUint64(buf, g.AggregationRound)

	writeUint32(buf, uint32(len(g.GradientData)))
	writeFloat64Slice(buf, g.GradientData)

	writeFloat64(buf, g.Norm)
	writeUint64(buf, uint64(g.Timestamp.UnixNano()))

	writeUint32(buf, uint32(len(g.PathHops)))
	for _, hop := range g.PathHops {
		writeString(buf, hop)
	}

	writeByteSlice(buf, g.Proof)

	if signed {
		writeByteSlice(buf, g.NodeSignature)
	}

	if g.OutputBinding != nil {
		writeUint64(buf, g.OutputBinding.Round)
		writeString(buf, g.OutputBinding.InputDigest)
		writeString(buf, g.OutputBinding.OutputDigest)
		writeString(buf, g.OutputBinding.KeyID)
		writeByteSlice(buf, g.OutputBinding.Signature)
	}

	return buf.Bytes()
}

// writeFloat64Slice appends big-endian float64s into a buffer that has already
// been sized to hold them, so the writes never trigger growth.
func writeFloat64Slice(buf *bytes.Buffer, values []float64) {
	var tmp [8]byte
	for _, v := range values {
		binary.BigEndian.PutUint64(tmp[:], math.Float64bits(v))
		buf.Write(tmp[:])
	}
}

// decodeGradient reads a GradientMessage payload from r. Callers must have
// already established the payload's own length bound (e.g. via a frame
// length prefix) if they want to prevent decodeGradient from reading past a
// logical message boundary on a shared stream.
func decodeGradient(r io.Reader) (*GradientMessage, error) {
	g := &GradientMessage{}
	version, err := readByte(r)
	if err != nil {
		return nil, fmt.Errorf("gradient wire version: %w", err)
	}
	switch version {
	case gradientWireVersionLegacy:
		// Unsigned legacy payload; NodeSignature stays nil.
	case gradientWireVersionSigned:
		// Node-signed payload without an AG-05 binding.
	case gradientWireVersionBinding:
		// Bound unsigned aggregate: proof, then the AG-05 binding.
	case gradientWireVersionBindingSigned:
		// Bound and node-signed aggregate: signature, then the AG-05 binding.
	default:
		return nil, fmt.Errorf("gradient wire version %d is not supported (want %d legacy unsigned, %d signed, %d bound, or %d bound+signed)", version, gradientWireVersionLegacy, gradientWireVersionSigned, gradientWireVersionBinding, gradientWireVersionBindingSigned)
	}

	if g.GradientID, err = readBoundedString(r); err != nil {
		return nil, fmt.Errorf("gradient id: %w", err)
	}
	if g.SourceNodeID, err = readBoundedString(r); err != nil {
		return nil, fmt.Errorf("source node id: %w", err)
	}
	if g.SourceTierNodeID, err = readBoundedString(r); err != nil {
		return nil, fmt.Errorf("source tier node id: %w", err)
	}
	if g.AggregationRound, err = readUint64(r); err != nil {
		return nil, fmt.Errorf("aggregation round: %w", err)
	}

	dim, err := readUint32(r)
	if err != nil {
		return nil, fmt.Errorf("dimension count: %w", err)
	}
	if dim > maxGradientDim {
		return nil, fmt.Errorf("gradient dimension too large: %d", dim)
	}
	g.DimensionCount = int(dim)
	g.GradientData = make([]float64, dim)
	// Read the whole float64 payload in one call and decode in place. The
	// previous form issued one io.ReadFull per element, so a 1000-dim gradient
	// cost 1000 separate reads through the reader's bounds checks.
	if dim > 0 {
		raw := make([]byte, int(dim)*8)
		if _, err := io.ReadFull(r, raw); err != nil {
			return nil, fmt.Errorf("gradient data: %w", err)
		}
		for i := range g.GradientData {
			g.GradientData[i] = math.Float64frombits(
				binary.BigEndian.Uint64(raw[i*8 : i*8+8]),
			)
		}
	}

	if g.Norm, err = readFloat64(r); err != nil {
		return nil, fmt.Errorf("norm: %w", err)
	}

	nanos, err := readUint64(r)
	if err != nil {
		return nil, fmt.Errorf("timestamp: %w", err)
	}
	g.Timestamp = time.Unix(0, int64(nanos))

	hopCount, err := readUint32(r)
	if err != nil {
		return nil, fmt.Errorf("path hops count: %w", err)
	}
	if hopCount > maxPathHops {
		return nil, fmt.Errorf("too many path hops: %d", hopCount)
	}
	g.PathHops = make([]string, hopCount)
	for i := range g.PathHops {
		if g.PathHops[i], err = readBoundedString(r); err != nil {
			return nil, fmt.Errorf("path hop[%d]: %w", i, err)
		}
	}

	if g.Proof, err = readBoundedBytes(r, maxProofLen); err != nil {
		return nil, fmt.Errorf("proof: %w", err)
	}

	if version == gradientWireVersionSigned || version == gradientWireVersionBindingSigned {
		if g.NodeSignature, err = readBoundedBytes(r, ed25519.SignatureSize); err != nil {
			return nil, fmt.Errorf("node signature: %w", err)
		}
	}

	if version == gradientWireVersionBinding || version == gradientWireVersionBindingSigned {
		if g.OutputBinding, err = decodeAggregateBinding(r); err != nil {
			return nil, err
		}
	}

	return g, nil
}

// decodeAggregateBinding reads the length-prefixed AG-05 attestation. The
// signature is fixed-size ed25519.SignatureSize; the digests and key id are
// bounded strings so a corrupt peer cannot force a large allocation.
func decodeAggregateBinding(r io.Reader) (*AggregateBinding, error) {
	b := &AggregateBinding{}
	var err error
	if b.Round, err = readUint64(r); err != nil {
		return nil, fmt.Errorf("aggregate binding round: %w", err)
	}
	if b.InputDigest, err = readBoundedString(r); err != nil {
		return nil, fmt.Errorf("aggregate binding input digest: %w", err)
	}
	if b.OutputDigest, err = readBoundedString(r); err != nil {
		return nil, fmt.Errorf("aggregate binding output digest: %w", err)
	}
	if b.KeyID, err = readBoundedString(r); err != nil {
		return nil, fmt.Errorf("aggregate binding key id: %w", err)
	}
	if b.Signature, err = readBoundedBytes(r, ed25519.SignatureSize); err != nil {
		return nil, fmt.Errorf("aggregate binding signature: %w", err)
	}
	return b, nil
}

// readByte reads a single byte, used for the gradient wire version prefix.
func readByte(r io.Reader) (byte, error) {
	var b [1]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return 0, err
	}
	return b[0], nil
}

// writeFrame writes a length-prefixed frame: [type][len][payload].
func writeFrame(w io.Writer, msgType byte, payload []byte) error {
	header := make([]byte, 5)
	header[0] = msgType
	binary.BigEndian.PutUint32(header[1:], uint32(len(payload)))
	if _, err := w.Write(header); err != nil {
		return fmt.Errorf("write frame header: %w", err)
	}
	if len(payload) == 0 {
		return nil
	}
	if _, err := w.Write(payload); err != nil {
		return fmt.Errorf("write frame payload: %w", err)
	}
	return nil
}

// readFrameLen reads and bounds-checks a 4-byte payload length prefix.
func readFrameLen(r io.Reader) (uint32, error) {
	n, err := readUint32(r)
	if err != nil {
		return 0, err
	}
	if n > maxFrameLen {
		return 0, fmt.Errorf("frame too large: %d bytes", n)
	}
	return n, nil
}

// limitedPayloadReader returns a reader bounded to exactly n bytes, so a
// decode function can never read past its own payload's frame boundary.
func limitedPayloadReader(r io.Reader, n uint32) io.Reader {
	return io.LimitReader(r, int64(n))
}
