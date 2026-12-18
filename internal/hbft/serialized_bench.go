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

package hbft

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"time"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/hva"
)

// SerializedFaultLevel is a wire-level fault injected at one committee round.
// The levels are deliberately separate so a baseline can report loss,
// corruption, duplicate traffic, and node-offline behavior independently.
type SerializedFaultLevel int

const (
	FaultNone SerializedFaultLevel = iota
	FaultLinkLoss
	FaultCorruption
	FaultDuplicate
	FaultNodeOffline
)

func (f SerializedFaultLevel) String() string {
	switch f {
	case FaultNone:
		return "none"
	case FaultLinkLoss:
		return "link_loss"
	case FaultCorruption:
		return "corruption"
	case FaultDuplicate:
		return "duplicate"
	case FaultNodeOffline:
		return "node_offline"
	default:
		return fmt.Sprintf("fault_%d", int(f))
	}
}

// SerializedRoundConfig runs one committee of N nodes through a real TCP
// loopback serialized round. The committee is a slice of gradients, not
// 486 distributed nodes; this isolates wire transport and serialization from
// the compute-only simulator.
type SerializedRoundConfig struct {
	Nodes      int
	Dimension  int
	Rounds     int
	Seed       uint64
	Fault      SerializedFaultLevel
	ListenAddr string
}

type serializedWireMessage struct {
	Round     int         `json:"round"`
	Gradients [][]float64 `json:"gradients"`
}

type wireAck struct {
	OK       bool   `json:"ok"`
	Selected int    `json:"selected"`
	Error    string `json:"error,omitempty"`
}

// SerializedRoundResult is the wire-side companion to bftbench. It records
// actual serialized bytes, modeled bytes, successes/failures, and elapsed time.
type SerializedRoundResult struct {
	Fault                   string  `json:"fault"`
	Rounds                  int     `json:"rounds"`
	SuccessfulRounds        int     `json:"successful_rounds"`
	FailedRounds            int     `json:"failed_rounds"`
	SerializedBytesPerRound uint64  `json:"serialized_bytes_per_round"`
	SerializedBytesTotal    uint64  `json:"serialized_bytes_total"`
	ModeledBytesPerRound    uint64  `json:"modeled_bytes_per_round"`
	ElapsedNS               int64   `json:"elapsed_ns"`
	NSPerRound              float64 `json:"ns_per_round"`
}

// RunSerializedRound performs cfg.Rounds committee rounds over TCP loopback.
// Each round serializes one committee message, sends it through a fresh TCP
// connection, and a receiver deserializes it and runs the production
// internal.MultiKrumSelect. The configured fault is injected at the message
// boundary before the send.
func RunSerializedRound(cfg SerializedRoundConfig) (SerializedRoundResult, error) {
	if cfg.Nodes <= 0 || cfg.Dimension <= 0 || cfg.Rounds <= 0 {
		return SerializedRoundResult{}, fmt.Errorf("bftnetbench: nodes, dimension, and rounds must be positive")
	}
	addr := cfg.ListenAddr
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return SerializedRoundResult{}, fmt.Errorf("bftnetbench: listen: %w", err)
	}
	defer ln.Close()

	go func() {
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			go handleWireConn(conn, cfg.Fault)
		}
	}()

	start := time.Now()
	f := hva.MaximumByzantineNodes(cfg.Nodes)
	if cfg.Nodes <= 2*f+2 {
		ln.Close()
		return SerializedRoundResult{}, fmt.Errorf("bftnetbench: nodes=%d violates MultiKrumSelect n > 2f+2", cfg.Nodes)
	}
	bytesTotal := uint64(0)
	successful := 0
	failed := 0
	modeledPerRound := uint64(cfg.Nodes*(cfg.Dimension*8*2+64) + 128)

	for round := 0; round < cfg.Rounds; round++ {
		rng := rand.New(rand.NewPCG(cfg.Seed, uint64(round)))
		gradients := make([][]float64, cfg.Nodes)
		// Honest cluster with a small spread; Byzantine members are pushed
		// far enough that Multi-Krum has a real selection decision to make.
		// The exact labels are irrelevant to wire timing; they mirror the
		// compute simulator's 10% Byzantine default.
		honest := cfg.Nodes / 10
		if honest == 0 {
			honest = 1
		}
		for i := 0; i < cfg.Nodes; i++ {
			if i < honest {
				gradients[i] = make([]float64, cfg.Dimension)
				for d := range gradients[i] {
					gradients[i][d] = 1.0 + (rng.Float64()-0.5)*0.02
				}
			} else {
				gradients[i] = make([]float64, cfg.Dimension)
				for d := range gradients[i] {
					gradients[i][d] = 100.0 + (rng.Float64()-0.5)*0.01
				}
			}
		}
		msg := serializedWireMessage{Round: round, Gradients: gradients}
		payload, err := json.Marshal(msg)
		if err != nil {
			ln.Close()
			return SerializedRoundResult{}, fmt.Errorf("bftnetbench: marshal round %d: %w", round, err)
		}

		inject := append([]byte(nil), payload...)
		switch cfg.Fault {
		case FaultLinkLoss:
			if len(inject) > 0 {
				inject = inject[:len(inject)-1]
			}
		case FaultCorruption:
			if len(inject) > 0 {
				inject[len(inject)/2] ^= 0xff
			}
		}

		conn, dialErr := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
		if dialErr != nil {
			failed++
			continue
		}
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		bytesTotal += uint64(len(payload))
		if cfg.Fault == FaultNodeOffline {
			// Simulate a node that accepts TCP then vanishes before sending.
			_ = conn.Close()
			failed++
			continue
		}
		if cfg.Fault == FaultDuplicate {
			if err := writeFrame(conn, payload); err != nil {
				failed++
				_ = conn.Close()
				continue
			}
			if err := writeFrame(conn, payload); err != nil {
				failed++
				_ = conn.Close()
				continue
			}
			bytesTotal += uint64(len(payload))
		} else {
			if err := writeFrame(conn, inject); err != nil {
				failed++
				_ = conn.Close()
				continue
			}
		}
		ackBytes, readErr := readFrame(conn)
		_ = conn.Close()
		if readErr != nil {
			failed++
			continue
		}
		var ack wireAck
		if err := json.Unmarshal(ackBytes, &ack); err != nil || !ack.OK {
			failed++
			continue
		}
		successful++
	}

	elapsed := time.Since(start)
	result := SerializedRoundResult{
		Fault:                cfg.Fault.String(),
		Rounds:               cfg.Rounds,
		SuccessfulRounds:     successful,
		FailedRounds:         failed,
		SerializedBytesTotal: bytesTotal,
		ModeledBytesPerRound: modeledPerRound,
		ElapsedNS:            elapsed.Nanoseconds(),
		NSPerRound:           float64(elapsed.Nanoseconds()) / float64(cfg.Rounds),
	}
	if cfg.Rounds > 0 {
		result.SerializedBytesPerRound = bytesTotal / uint64(cfg.Rounds)
	}
	return result, nil
}

// RunSerializedFaultSuite runs every wire fault level once so a baseline can
// compare clean, lossy, corrupting, duplicating, and offline behavior in one
// report. It does not combine faults: each level is independent.
func RunSerializedFaultSuite(cfg SerializedRoundConfig) ([]SerializedRoundResult, error) {
	levels := []SerializedFaultLevel{
		FaultNone,
		FaultLinkLoss,
		FaultCorruption,
		FaultDuplicate,
		FaultNodeOffline,
	}
	results := make([]SerializedRoundResult, 0, len(levels))
	for _, level := range levels {
		cfg.Fault = level
		r, err := RunSerializedRound(cfg)
		if err != nil {
			return nil, fmt.Errorf("bftnetbench: fault %s: %w", level, err)
		}
		results = append(results, r)
	}
	return results, nil
}

func writeFrame(conn net.Conn, payload []byte) error {
	if err := binary.Write(conn, binary.BigEndian, uint32(len(payload))); err != nil {
		return err
	}
	_, err := conn.Write(payload)
	return err
}

func readFrame(conn net.Conn) ([]byte, error) {
	var n uint32
	if err := binary.Read(conn, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(conn, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

func handleWireConn(conn net.Conn, fault SerializedFaultLevel) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	first, err := readFrame(conn)
	if err != nil {
		_ = sendWireAck(conn, wireAck{OK: false, Error: err.Error()})
		return
	}
	if fault == FaultDuplicate {
		// The second copy is intentionally not processed; it measures
		// duplicate wire traffic without changing the selection result.
		if _, err := readFrame(conn); err != nil {
			_ = sendWireAck(conn, wireAck{OK: false, Error: err.Error()})
			return
		}
	}
	var msg serializedWireMessage
	if err := json.Unmarshal(first, &msg); err != nil {
		_ = sendWireAck(conn, wireAck{OK: false, Error: err.Error()})
		return
	}
	f := hva.MaximumByzantineNodes(len(msg.Gradients))
	if len(msg.Gradients) <= 2*f+2 {
		_ = sendWireAck(conn, wireAck{OK: false, Error: "committee too small"})
		return
	}
	selected, _, err := internal.MultiKrumSelect(msg.Gradients, f, 0)
	if err != nil {
		_ = sendWireAck(conn, wireAck{OK: false, Error: err.Error()})
		return
	}
	_ = sendWireAck(conn, wireAck{OK: true, Selected: len(selected)})
}

func sendWireAck(conn net.Conn, ack wireAck) error {
	payload, err := json.Marshal(ack)
	if err != nil {
		return err
	}
	return writeFrame(conn, payload)
}
