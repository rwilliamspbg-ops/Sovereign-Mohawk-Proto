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
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"time"

	corehost "github.com/libp2p/go-libp2p/core/host"
	corenetwork "github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
	ma "github.com/multiformats/go-multiaddr"
)

const (
	// GradientProtocol is the encrypted, KEX-negotiated gradient stream.
	GradientProtocol protocol.ID = "/mohawk/gradient/2.0.0"
	// GradientProtocolV1 is the previous plaintext envelope. It is registered
	// only to reject peers that have not upgraded: accepting it would reopen
	// the unauthenticated cleartext channel.
	GradientProtocolV1 protocol.ID = "/mohawk/gradient/1.0.0"
)

const (
	wireHello              = "hello"
	wireKem                = "kem"
	wireData               = "data"
	wireAck                = "ack"
	wireError              = "error"
	dirClientToServer byte = 0x01
	dirServerToClient byte = 0x02
)

// GradientMessage carries a gradient update from an edge node to the aggregator.
type GradientMessage struct {
	NodeID      string    `json:"node_id"`
	TaskID      string    `json:"task_id"`
	Round       int       `json:"round"`
	Gradients   []float64 `json:"gradients"`
	TimestampMS int64     `json:"timestamp_ms"`
}

// GradientAck is the aggregator's response to a gradient submission.
type GradientAck struct {
	Accepted        bool   `json:"accepted"`
	Reason          string `json:"reason,omitempty"`
	NegotiatedKEX   string `json:"negotiated_kex,omitempty"`
	KEXPublicKeyLen int    `json:"kex_public_key_len,omitempty"`
	BatchAccepted   int    `json:"batch_accepted,omitempty"`
	BatchRejected   int    `json:"batch_rejected,omitempty"`
}

// gradientPayload is the application payload carried inside the encrypted
// gradient record. It replaces the old plaintext envelope: the KEX mode and
// public key travel in the handshake, not in the same cleartext object as the
// gradient data.
type gradientPayload struct {
	Message  GradientMessage   `json:"message"`
	Messages []GradientMessage `json:"messages,omitempty"`
}

// gradientWire is one newline-delimited message on the gradient 2.0.0 stream.
type gradientWire struct {
	Type       string   `json:"type"`
	Version    int      `json:"v"`
	Mode       string   `json:"mode"`
	Nonce      [32]byte `json:"nonce"`
	PublicKey  []byte   `json:"public_key,omitempty"`
	Ciphertext []byte   `json:"ciphertext,omitempty"`
	Seq        uint64   `json:"seq"`
	Payload    []byte   `json:"payload,omitempty"`
}

func randomNonce() ([32]byte, error) {
	var nonce [32]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nonce, fmt.Errorf("network: generate handshake nonce: %w", err)
	}
	return nonce, nil
}

func writeWire(w io.Writer, v gradientWire) error {
	if err := json.NewEncoder(w).Encode(&v); err != nil {
		return fmt.Errorf("network: encode gradient wire message: %w", err)
	}
	return nil
}

func readWire(r *bufio.Reader) (gradientWire, error) {
	var v gradientWire
	line, err := r.ReadBytes('\n')
	if err != nil {
		return v, fmt.Errorf("network: read gradient wire message: %w", err)
	}
	if err := json.Unmarshal(line, &v); err != nil {
		return v, fmt.Errorf("network: decode gradient wire message: %w", err)
	}
	return v, nil
}

// readHandshakeLine reads the first stream message and rejects the pre-v2
// plaintext envelope explicitly instead of parsing it as an empty handshake.
func readHandshakeLine(br *bufio.Reader) (gradientWire, error) {
	line, err := br.ReadBytes('\n')
	if err != nil {
		return gradientWire{}, fmt.Errorf("network: read gradient handshake: %w", err)
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(line, &probe); err == nil {
		if _, legacy := probe["kex_mode"]; legacy {
			return gradientWire{}, fmt.Errorf("%w: %w", ErrGradientHandshakeFailed, ErrGradientProtocolUpgradeRequired)
		}
	}
	var v gradientWire
	if err := json.Unmarshal(line, &v); err != nil {
		return gradientWire{}, fmt.Errorf("network: decode gradient handshake: %w", err)
	}
	return v, nil
}

// RegisterGradientHandler installs the encrypted gradient 2.0.0 stream handler
// with hybrid KEX as the default. The v1 protocol is registered to reject
// plaintext peers explicitly; there is no silent cleartext fallback.
func RegisterGradientHandler(h corehost.Host, onGradient func(*GradientMessage) *GradientAck) {
	RegisterGradientHandlerWithKEX(h, KEXModeHybridX25519MLKEM768, onGradient)
}

// RegisterGradientHandlerWithKEX installs the gradient 2.0.0 stream handler
// with an explicit expected KEX mode. Classical X25519 is refused unless the
// process has opted in with the mohawk_classical_kex build tag and
// MOHAWK_ALLOW_CLASSICAL_KEX=1; a mismatch or downgrade is a hard error, not
// a negotiation.
func RegisterGradientHandlerWithKEX(h corehost.Host, expectedMode KEXMode, onGradient func(*GradientMessage) *GradientAck) {
	if expectedMode == "" {
		expectedMode = KEXModeHybridX25519MLKEM768
	}
	if err := ensureKEXModeAllowed(expectedMode); err != nil {
		// Fail closed at registration: do not install a handler that will
		// reject every peer with a confusing runtime error.
		panic(err)
	}
	h.SetStreamHandler(GradientProtocol, func(s corenetwork.Stream) {
		defer s.Close()
		if err := serveGradient(s, expectedMode, onGradient); err != nil {
			// Log and close. The refusal is already written to the stream as
			// a typed error wire; resetting would discard it and leave the
			// peer with a bare transport error.
			logGradientHandshakeError("server", expectedMode, err)
		}
	})
	h.SetStreamHandler(GradientProtocolV1, func(s corenetwork.Stream) {
		defer s.Close()
		log.Printf("gradient: rejected plaintext v1 stream from %s; peer must upgrade to %s",
			s.Conn().RemotePeer(), GradientProtocol)
		_ = s.Reset()
	})
}

func logGradientHandshakeError(side string, expected KEXMode, err error) {
	log.Printf("gradient: %s handshake failed expected_mode=%s err=%q", side, expected, err)
}

// serveGradient runs the server side of the 2.0.0 handshake:
// client hello -> server hello -> client encapsulation -> encrypted data -> encrypted ack.
func serveGradient(s corenetwork.Stream, expectedMode KEXMode, onGradient func(*GradientMessage) *GradientAck) (err error) {
	br := bufio.NewReaderSize(s, 256*1024)
	clientMode := KEXMode("")
	// Best-effort typed error so the peer learns why the handshake was
	// refused instead of seeing a bare stream reset.
	defer func() {
		if err != nil {
			_ = writeWire(s, gradientWire{Type: wireError, Mode: string(clientMode), Payload: []byte(err.Error())})
		}
	}()
	first, err := readHandshakeLine(br)
	if err != nil {
		return err
	}
	if first.Type != wireHello {
		return fmt.Errorf("network: expected client hello, got %q", first.Type)
	}
	clientMode = ParseKEXMode(first.Mode)
	if clientMode == "" {
		return fmt.Errorf("network: unsupported client KEX mode %q", first.Mode)
	}
	if err := ensureKEXModeAllowed(clientMode); err != nil {
		return err
	}
	if expectedMode != "" && clientMode != expectedMode {
		return fmt.Errorf("network: kex mismatch expected=%s got=%s", expectedMode, clientMode)
	}
	serverKP, err := generateKEXKeypair(clientMode)
	if err != nil {
		return fmt.Errorf("network: generate server KEX keypair: %w", err)
	}
	serverNonce, err := randomNonce()
	if err != nil {
		return fmt.Errorf("network: generate server nonce: %w", err)
	}
	if err := writeWire(s, gradientWire{
		Type:      wireHello,
		Version:   2,
		Mode:      string(clientMode),
		Nonce:     serverNonce,
		PublicKey: serverKP.publicKey(),
	}); err != nil {
		return fmt.Errorf("network: send server hello: %w", err)
	}

	kemWire, err := readWire(br)
	if err != nil {
		return fmt.Errorf("network: read client encapsulation: %w", err)
	}
	if kemWire.Type != wireKem {
		return fmt.Errorf("network: expected client encapsulation, got %q", kemWire.Type)
	}
	if kemWire.Mode != "" && kemWire.Mode != string(clientMode) {
		return fmt.Errorf("network: encapsulation mode %q does not match hello %q", kemWire.Mode, clientMode)
	}
	serverX25519SS, serverMLKEMSS, err := serverKP.decapsulate(first.PublicKey, kemWire.Ciphertext)
	if err != nil {
		return fmt.Errorf("network: decapsulate client encapsulation: %w", err)
	}
	rawSS := combineHybridSecrets(serverX25519SS, serverMLKEMSS)
	transcript := transcriptHash(string(clientMode), first.PublicKey, serverKP.publicKey(), first.Nonce[:], serverNonce[:])
	c2s, s2c, err := sessionKeys(string(clientMode), rawSS, first.PublicKey, serverKP.publicKey(), first.Nonce[:], serverNonce[:])
	if err != nil {
		return fmt.Errorf("network: derive session keys: %w", err)
	}

	data, err := readWire(br)
	if err != nil {
		return fmt.Errorf("network: read gradient data: %w", err)
	}
	if data.Type != wireData {
		return fmt.Errorf("network: expected gradient data, got %q", data.Type)
	}
	if data.Mode != "" && data.Mode != string(clientMode) {
		return fmt.Errorf("network: data mode %q does not match handshake %q", data.Mode, clientMode)
	}
	plaintext, err := aeadOpen(c2s, dirClientToServer, data.Seq, transcript, data.Payload)
	if err != nil {
		return fmt.Errorf("network: gradient data authentication failed: %w", err)
	}
	var payload gradientPayload
	if err := json.Unmarshal(plaintext, &payload); err != nil {
		return fmt.Errorf("network: decode gradient payload: %w", err)
	}
	ack := processGradient(payload, onGradient)
	ack.NegotiatedKEX = string(clientMode)
	ack.KEXPublicKeyLen = len(serverKP.publicKey())
	ackBytes, err := json.Marshal(ack)
	if err != nil {
		return fmt.Errorf("network: encode gradient ack: %w", err)
	}
	sealed, err := aeadSeal(s2c, dirServerToClient, 0, transcript, ackBytes)
	if err != nil {
		return fmt.Errorf("network: seal gradient ack: %w", err)
	}
	if err := writeWire(s, gradientWire{Type: wireAck, Version: 2, Mode: string(clientMode), Seq: 0, Payload: sealed}); err != nil {
		return fmt.Errorf("network: send gradient ack: %w", err)
	}
	return nil
}

// processGradient applies the decrypted payload to the aggregator callback and
// builds the ack, preserving the single-message and batch semantics.
func processGradient(payload gradientPayload, onGradient func(*GradientMessage) *GradientAck) *GradientAck {
	if len(payload.Messages) > 0 {
		batchAck := &GradientAck{Accepted: true}
		for i := range payload.Messages {
			ack := onGradient(&payload.Messages[i])
			if ack == nil {
				batchAck.BatchAccepted++
				continue
			}
			if ack.Accepted {
				batchAck.BatchAccepted++
				continue
			}
			batchAck.BatchRejected++
			batchAck.Accepted = false
			if batchAck.Reason == "" {
				batchAck.Reason = ack.Reason
			}
		}
		return batchAck
	}
	ack := onGradient(&payload.Message)
	if ack == nil {
		ack = &GradientAck{Accepted: true}
	}
	return ack
}

// SendGradient connects to peerID and delivers msg with hybrid KEX by default.
func SendGradient(ctx context.Context, h corehost.Host, peerID peer.ID, peerAddrs []ma.Multiaddr, msg *GradientMessage) (*GradientAck, error) {
	return SendGradientWithKEX(ctx, h, peerID, peerAddrs, msg, KEXModeHybridX25519MLKEM768)
}

// SendGradientWithKEX connects to peerID and delivers msg over the encrypted
// gradient 2.0.0 stream after a real X25519(+ML-KEM-768) handshake. The mode
// is not decorative: the payload is AEAD-encrypted under a key derived from
// the handshake, and a downgrade to classical is refused unless explicitly
// opted in.
func SendGradientWithKEX(ctx context.Context, h corehost.Host, peerID peer.ID, peerAddrs []ma.Multiaddr, msg *GradientMessage, mode KEXMode) (*GradientAck, error) {
	if mode == "" {
		mode = KEXModeHybridX25519MLKEM768
	}
	if err := ensureKEXModeAllowed(mode); err != nil {
		return nil, err
	}
	if msg == nil {
		return nil, fmt.Errorf("network: nil gradient message")
	}
	if msg.TimestampMS == 0 {
		msg.TimestampMS = time.Now().UnixMilli()
	}
	if len(peerAddrs) > 0 {
		if err := h.Connect(ctx, peer.AddrInfo{ID: peerID, Addrs: peerAddrs}); err != nil {
			return nil, fmt.Errorf("gradient: connect to %s: %w", peerID, err)
		}
	}
	return exchangeGradient(ctx, h, peerID, mode, gradientPayload{Message: *msg})
}

// SendGradientBatch sends multiple gradient updates over a single handshake
// and a single encrypted record.
func SendGradientBatch(ctx context.Context, h corehost.Host, peerID peer.ID, peerAddrs []ma.Multiaddr, msgs []GradientMessage) (*GradientAck, error) {
	return SendGradientBatchWithKEX(ctx, h, peerID, peerAddrs, msgs, KEXModeHybridX25519MLKEM768)
}

// SendGradientBatchWithKEX is the batched counterpart of
// SendGradientWithKEX with an explicit KEX mode.
func SendGradientBatchWithKEX(ctx context.Context, h corehost.Host, peerID peer.ID, peerAddrs []ma.Multiaddr, msgs []GradientMessage, mode KEXMode) (*GradientAck, error) {
	if mode == "" {
		mode = KEXModeHybridX25519MLKEM768
	}
	if err := ensureKEXModeAllowed(mode); err != nil {
		return nil, err
	}
	if len(msgs) == 0 {
		return &GradientAck{Accepted: true, NegotiatedKEX: string(mode), KEXPublicKeyLen: mode.ExpectedPublicKeyBytes()}, nil
	}
	if len(peerAddrs) > 0 {
		if err := h.Connect(ctx, peer.AddrInfo{ID: peerID, Addrs: peerAddrs}); err != nil {
			return nil, fmt.Errorf("gradient: connect to %s: %w", peerID, err)
		}
	}
	now := time.Now().UnixMilli()
	for i := range msgs {
		if msgs[i].TimestampMS == 0 {
			msgs[i].TimestampMS = now
		}
	}
	payload := gradientPayload{Messages: append([]GradientMessage(nil), msgs...)}
	return exchangeGradient(ctx, h, peerID, mode, payload)
}

// exchangeGradient performs the full 2.0.0 handshake and one encrypted
// request/response record.
func exchangeGradient(ctx context.Context, h corehost.Host, peerID peer.ID, mode KEXMode, payload gradientPayload) (*GradientAck, error) {
	clientKP, err := generateKEXKeypair(mode)
	if err != nil {
		return nil, err
	}
	clientPK := clientKP.publicKey()
	clientNonce, err := randomNonce()
	if err != nil {
		return nil, err
	}
	s, err := h.NewStream(ctx, peerID, GradientProtocol)
	if err != nil {
		return nil, fmt.Errorf("gradient: open stream to %s: %w", peerID, err)
	}
	defer s.Close()
	br := bufio.NewReaderSize(s, 256*1024)

	if err := writeWire(s, gradientWire{Type: wireHello, Version: 2, Mode: string(mode), Nonce: clientNonce, PublicKey: clientPK}); err != nil {
		return nil, fmt.Errorf("gradient: send client hello: %w", err)
	}
	serverHello, err := readWire(br)
	if err != nil {
		return nil, fmt.Errorf("gradient: read server hello: %w", err)
	}
	if serverHello.Type != wireHello {
		if serverHello.Type == wireError {
			return nil, fmt.Errorf("gradient: server rejected handshake: %s", string(serverHello.Payload))
		}
		return nil, fmt.Errorf("gradient: expected server hello, got %q", serverHello.Type)
	}
	if ParseKEXMode(serverHello.Mode) != mode {
		return nil, fmt.Errorf("gradient: server negotiated mode %q, want %q", serverHello.Mode, mode)
	}
	if len(serverHello.PublicKey) != clientKP.publicKeySize() {
		return nil, fmt.Errorf("gradient: server public key is %d bytes, want %d", len(serverHello.PublicKey), clientKP.publicKeySize())
	}
	ct, clientX25519SS, clientMLKEMSS, err := clientKP.encapsulate(serverHello.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("gradient: encapsulate to server: %w", err)
	}
	rawSS := combineHybridSecrets(clientX25519SS, clientMLKEMSS)
	if err := writeWire(s, gradientWire{Type: wireKem, Version: 2, Mode: string(mode), Ciphertext: ct}); err != nil {
		return nil, fmt.Errorf("gradient: send encapsulation: %w", err)
	}
	transcript := transcriptHash(string(mode), clientPK, serverHello.PublicKey, clientNonce[:], serverHello.Nonce[:])
	c2s, s2c, err := sessionKeys(string(mode), rawSS, clientPK, serverHello.PublicKey, clientNonce[:], serverHello.Nonce[:])
	if err != nil {
		return nil, fmt.Errorf("gradient: derive session keys: %w", err)
	}
	plaintext, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("gradient: encode payload: %w", err)
	}
	sealed, err := aeadSeal(c2s, dirClientToServer, 0, transcript, plaintext)
	if err != nil {
		return nil, fmt.Errorf("gradient: seal gradient data: %w", err)
	}
	if err := writeWire(s, gradientWire{Type: wireData, Version: 2, Mode: string(mode), Seq: 0, Payload: sealed}); err != nil {
		return nil, fmt.Errorf("gradient: send gradient data: %w", err)
	}
	ackWire, err := readWire(br)
	if err != nil {
		return nil, fmt.Errorf("gradient: read ack: %w", err)
	}
	if ackWire.Type != wireAck {
		return nil, fmt.Errorf("gradient: expected ack, got %q", ackWire.Type)
	}
	ackPlaintext, err := aeadOpen(s2c, dirServerToClient, 0, transcript, ackWire.Payload)
	if err != nil {
		return nil, fmt.Errorf("gradient: ack authentication failed: %w", err)
	}
	var ack GradientAck
	if err := json.Unmarshal(ackPlaintext, &ack); err != nil {
		return nil, fmt.Errorf("gradient: decode ack: %w", err)
	}
	if ack.NegotiatedKEX == "" {
		ack.NegotiatedKEX = string(mode)
	}
	if ack.KEXPublicKeyLen == 0 {
		ack.KEXPublicKeyLen = len(serverHello.PublicKey)
	}
	return &ack, nil
}
