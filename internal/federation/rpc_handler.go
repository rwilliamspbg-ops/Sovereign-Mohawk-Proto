// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0
// Federation RPC Handler: Childward gradient aggregation

package federation

import (
	"context"
	"crypto/ed25519"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
	hbft "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/hbft"
)

// RPCHandler manages incoming gradient streams from child tier nodes
type RPCHandler struct {
	config              TierConfig
	listener            net.Listener
	gradientsReceived   int64
	gradientsAggregated int64

	// Child tier management
	childHealthMu   sync.RWMutex
	childHealth     map[string]FederationHealth // childNodeID -> health
	childBuffers    map[string][]*GradientMessage
	bufferMu        sync.Mutex
	maxBufferSize   int
	asyncMode       bool
	stalenessWindow int
	currentRound    uint64

	// Aggregation
	aggregationChan    chan *GradientMessage
	aggregationTimeout time.Duration
	done               chan struct{}
	// Active connections tracking for graceful shutdown
	connMu sync.Mutex
	conns  map[net.Conn]struct{}
	connWg sync.WaitGroup

	// aggregationCallback, when set, receives each completed aggregate so a
	// coordinator can forward it to its parent tier.
	aggregationCallback func(*GradientMessage)

	// Optional committee election. When set, aggregation is fail-closed: the
	// round is aggregated only from the elected committee, and an election,
	// candidate-source, or quorum failure skips the round instead of falling
	// back to an unelected set.
	committeeElection   *CommitteeElection
	committeeCandidates func(context.Context, uint64) ([]hbft.CandidateProof, error)
	committeeTargetSize int
	committeeEpoch      func() uint64

	// identity pins each node's signing key. It is required whenever
	// committeeElection is set: without it a SourceNodeID is an
	// unauthenticated claim and the round cannot be bounded.
	identity *NodeKeyRegistry

	// AG-05 output binding. When the flag is on, every produced aggregate is
	// signed over its input and output digests and verified before it is
	// handed to the aggregationCallback; a failure skips the round instead
	// of publishing an unverified aggregate. Nil means the flag is off and
	// the pre-AG-05 path is used unchanged.
	bindingConfig *AggregateBindingConfig

	// evidenceMu/evidence guard the structured round record exposed by
	// Stats and emitted as a JSON log line per round.
	evidenceMu            sync.Mutex
	lastCommitteeEvidence CommitteeEvidence
	committeeSkips        map[string]int64
}

// CommitteeEvidence is the structured record emitted for every
// committee-bounded round, whether it aggregated or was skipped. It is the
// audit artifact for "who was elected, who was authenticated, what was
// aggregated, and why a round was skipped".
type CommitteeEvidence struct {
	TierID         string            `json:"tier"`
	Round          string            `json:"round"`
	Epoch          uint64            `json:"epoch"`
	BeaconHash     string            `json:"beacon_hash,omitempty"`
	CommitteeRoot  string            `json:"committee_root,omitempty"`
	Selected       []string          `json:"selected,omitempty"`
	VerifiedCount  int               `json:"verified_count,omitempty"`
	Participating  []string          `json:"participating,omitempty"`
	Excluded       map[string]string `json:"excluded,omitempty"`
	DuplicateCount int               `json:"duplicate_count"`
	InputCount     int               `json:"input_count"`
	Quorum         int               `json:"quorum"`
	// LocalF is the effective Multi-Krum tolerance used for the aggregation
	// attempt. On a rejected round it records the reduced diagnostic value,
	// not a tolerance that was used; Skipped/SkipReason distinguish the case.
	LocalF     int    `json:"local_f"`
	Method     string `json:"method,omitempty"`
	Skipped    bool   `json:"skipped"`
	SkipReason string `json:"skip_reason,omitempty"`
}

// emitCommitteeEvidence records the round in the handler's last-evidence slot,
// increments the skip counter for skipped rounds, and logs the record as a
// single JSON line so it can be shipped to an audit sink.
func (h *RPCHandler) emitCommitteeEvidence(ev CommitteeEvidence, skipped bool, skipReason string) {
	ev.TierID = h.config.TierID
	if ev.Skipped != skipped {
		ev.Skipped = skipped
	}
	if skipped && skipReason != "" {
		ev.SkipReason = skipReason
	}
	if b, err := json.Marshal(ev); err == nil {
		log.Printf("committee_evidence %s", string(b))
	}
	h.evidenceMu.Lock()
	defer h.evidenceMu.Unlock()
	if h.committeeSkips == nil {
		h.committeeSkips = make(map[string]int64)
	}
	if skipped {
		h.committeeSkips[ev.SkipReason]++
	}
	h.lastCommitteeEvidence = ev
}

// LastCommitteeEvidence returns a copy of the most recent committee-bounded
// round record (aggregation or skip), or the zero value if none yet.
func (h *RPCHandler) LastCommitteeEvidence() CommitteeEvidence {
	h.evidenceMu.Lock()
	defer h.evidenceMu.Unlock()
	return h.lastCommitteeEvidence
}

// SetAggregationCallback installs a sink for completed aggregates. It is safe
// to call before Start; the callback runs on the aggregation loop goroutine.
func (h *RPCHandler) SetAggregationCallback(fn func(*GradientMessage)) {
	h.aggregationCallback = fn
}

// NewRPCHandler creates a handler for child tier gradient streams without a
// committee election. It preserves the previous unelected aggregation path.
func NewRPCHandler(config TierConfig, listenAddr string) (*RPCHandler, error) {
	return newRPCHandler(config, listenAddr, nil, nil, nil, 0, nil)
}

// NewRPCHandlerWithCommittee creates a handler whose aggregation path is
// fail-closed on a verifiable committee election. identity must pin the
// signing key of every node that may submit; without it the constructor
// fails closed because a SourceNodeID would be an unauthenticated claim.
// candidates must return the candidate proofs for an epoch; epochFunc supplies
// the current epoch. A nil election, identity, candidate source, epoch source,
// or non-positive target size is rejected. The election is fetched and
// verified on every flush; failures skip the round rather than aggregating an
// unelected set.
func NewRPCHandlerWithCommittee(
	config TierConfig,
	listenAddr string,
	election *CommitteeElection,
	identity *NodeKeyRegistry,
	candidates func(context.Context, uint64) ([]hbft.CandidateProof, error),
	targetSize int,
	epochFunc func() uint64,
) (*RPCHandler, error) {
	return newRPCHandler(config, listenAddr, election, identity, candidates, targetSize, epochFunc)
}

func newRPCHandler(
	config TierConfig,
	listenAddr string,
	election *CommitteeElection,
	identity *NodeKeyRegistry,
	candidates func(context.Context, uint64) ([]hbft.CandidateProof, error),
	targetSize int,
	epochFunc func() uint64,
) (*RPCHandler, error) {
	if election != nil {
		if identity == nil {
			return nil, errors.New("committee-bounded aggregation requires a per-node identity registry (NodeKeyRegistry); refusing to aggregate unauthenticated gradients")
		}
		if candidates == nil {
			return nil, fmt.Errorf("committee election requires a candidate source")
		}
		if epochFunc == nil {
			return nil, fmt.Errorf("committee election requires an epoch source")
		}
		if targetSize <= 0 {
			return nil, fmt.Errorf("committee election target size must be positive")
		}
	}
	handler := &RPCHandler{
		config:              config,
		childHealth:         make(map[string]FederationHealth),
		childBuffers:        make(map[string][]*GradientMessage),
		aggregationChan:     make(chan *GradientMessage, 10000),
		aggregationTimeout:  5 * time.Second,
		maxBufferSize:       config.MaxBufferedGradients,
		asyncMode:           config.AsyncMode,
		stalenessWindow:     config.StalenessWindow,
		done:                make(chan struct{}),
		conns:               make(map[net.Conn]struct{}),
		committeeElection:   election,
		committeeCandidates: candidates,
		committeeTargetSize: targetSize,
		committeeEpoch:      epochFunc,
		identity:            identity,
		committeeSkips:      make(map[string]int64),
	}

	// AG-05: resolve the optional output binding. An enabled flag with a
	// missing/invalid key (or an unknown flag value) is a configuration
	// error and fails closed at construction rather than silently running
	// without the guard.
	bindingConfig, err := LoadAggregateBindingConfig()
	if err != nil {
		return nil, err
	}
	handler.bindingConfig = bindingConfig
	if bindingConfig != nil {
		log.Printf("[%s rpc-handler] AG-05 aggregate output binding enabled (signer key_id=%s verifier key_id=%s)",
			config.TierID, keyID(bindingConfig.SigningKey.Public().(ed25519.PublicKey)), keyID(bindingConfig.VerifierKey))
	}

	// Initialize child health tracking
	for _, childID := range config.ChildNodeIDs {
		handler.childHealth[childID] = FederationHealth{
			ParentNodeID:    config.TierID,
			LastHealthCheck: time.Now(),
		}
	}

	return handler, nil
}

// receiveGradient processes an incoming gradient from gRPC or other transport
func (h *RPCHandler) receiveGradient(gradient *GradientMessage) error {
	if gradient == nil || len(gradient.GradientData) == 0 {
		return fmt.Errorf("invalid gradient: nil or empty data")
	}
	// AG-05: when the flag is on, an inbound aggregate that carries a binding
	// must verify against its output before it is accepted into a round. Raw
	// child gradients carry no binding by design and pass through.
	if err := h.verifyInboundBinding(gradient); err != nil {
		return err
	}

	// Add to aggregation channel (non-blocking with buffer fallback)
	select {
	case h.aggregationChan <- gradient:
		h.recordGradientReceived(gradient.SourceNodeID)
		return nil
	default:
		// Channel is full, buffer the gradient
		h.bufferMu.Lock()
		defer h.bufferMu.Unlock()

		// Check if we're at capacity
		totalBuffered := 0
		for _, buf := range h.childBuffers {
			totalBuffered += len(buf)
		}
		if totalBuffered >= h.maxBufferSize {
			return fmt.Errorf("aggregation buffer full, dropping gradient")
		}

		// Buffer the gradient
		key := fmt.Sprintf("round-%d", gradient.AggregationRound)
		h.childBuffers[key] = append(h.childBuffers[key], gradient)
		h.recordGradientReceived(gradient.SourceNodeID)

		return nil
	}
}

// bindAggregate attaches an AG-05 binding to a freshly produced aggregate and
// self-checks it before the aggregate is published. It returns an error if
// the digests cannot be computed or the signature does not verify; callers
// must then skip the round (fail closed) rather than forward an unverified
// aggregate. When the flag is off it is a no-op and leaves the aggregate
// untouched.
func (h *RPCHandler) bindAggregate(aggregate *GradientMessage, inputs []*GradientMessage) error {
	if h.bindingConfig == nil {
		return nil
	}
	if aggregate == nil {
		return errors.New("nil aggregate")
	}
	inputDigest, err := ComputeInputDigest(inputs)
	if err != nil {
		return fmt.Errorf("compute input digest: %w", err)
	}
	outputDigest, err := ComputeOutputDigest(aggregate)
	if err != nil {
		return fmt.Errorf("compute output digest: %w", err)
	}
	binding, err := SignBinding(h.bindingConfig.SigningKey, aggregate.AggregationRound, inputDigest, outputDigest)
	if err != nil {
		return fmt.Errorf("sign aggregate binding: %w", err)
	}
	// Never publish a binding this process did not verify.
	if err := VerifyBinding(binding, h.bindingConfig.VerifierKey, aggregate.AggregationRound, inputDigest, outputDigest); err != nil {
		return fmt.Errorf("self-check aggregate binding: %w", err)
	}
	aggregate.OutputBinding = binding
	log.Printf("[%s rpc-handler] AG-05 bound aggregate round=%d input_digest=%s output_digest=%s key_id=%s",
		h.config.TierID, aggregate.AggregationRound, shortDigest(inputDigest), shortDigest(outputDigest), binding.KeyID)
	return nil
}

// verifyInboundBinding rejects an inbound aggregate whose binding is missing
// or invalid when the binding flag is on. Raw child gradients carry no
// binding by design; only gradients that carry one are checked. With the
// flag off this is a no-op and any legacy behavior is preserved.
func (h *RPCHandler) verifyInboundBinding(gradient *GradientMessage) error {
	if h.bindingConfig == nil || gradient == nil || gradient.OutputBinding == nil {
		return nil
	}
	if err := VerifyAggregate(gradient, h.bindingConfig.VerifierKey, nil); err != nil {
		return fmt.Errorf("inbound aggregate binding rejected (round=%d): %w", gradient.AggregationRound, err)
	}
	return nil
}

// shortDigest logs a stable prefix of a digest without publishing the full
// commitment on every line.
func shortDigest(digest string) string {
	if len(digest) <= 16 {
		return digest
	}
	return digest[:16] + "..."
}

// Start begins listening for incoming gradients from child nodes
func (h *RPCHandler) Start(listenAddr string) error {
	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", listenAddr, err)
	}
	h.listener = listener
	log.Printf("[%s rpc-handler] listening on %s for %d child nodes",
		h.config.TierID, listenAddr, len(h.config.ChildNodeIDs))

	// Accept connections in background
	go h.acceptLoop()
	return nil
}

// acceptLoop handles incoming connections from child nodes
func (h *RPCHandler) acceptLoop() {
	for {
		select {
		case <-h.done:
			return
		default:
		}

		// Accept with timeout
		h.listener.(*net.TCPListener).SetDeadline(time.Now().Add(1 * time.Second))
		conn, err := h.listener.Accept()
		if err != nil {
			select {
			case <-h.done:
				// Listener was closed as part of shutdown; exit quietly
				// instead of busy-looping on "use of closed network
				// connection" until the top-of-loop check catches up.
				return
			default:
			}
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				continue // Timeout, loop again
			}
			log.Printf("ERROR: accept failed: %v", err)
			continue
		}

		// Track and handle connection in goroutine
		h.connWg.Add(1)
		h.addConn(conn)
		go func(c net.Conn) {
			defer h.connWg.Done()
			defer h.removeConn(c)
			h.handleConnection(c)
		}(conn)
	}
}

// addConn registers an active connection
func (h *RPCHandler) addConn(c net.Conn) {
	h.connMu.Lock()
	defer h.connMu.Unlock()
	h.conns[c] = struct{}{}
}

// removeConn unregisters an active connection
func (h *RPCHandler) removeConn(c net.Conn) {
	h.connMu.Lock()
	defer h.connMu.Unlock()
	delete(h.conns, c)
}

// handleConnection processes incoming messages from a single child node
// using the binary wire protocol (wire.go): a 1-byte message type followed
// by a length-prefixed payload for gradient/batch messages.
func (h *RPCHandler) handleConnection(conn net.Conn) {
	defer conn.Close()

	remoteAddr := conn.RemoteAddr().String()
	log.Printf("[%s rpc-handler] accepted connection from %s", h.config.TierID, remoteAddr)

	msgType := make([]byte, 1)
	for {
		select {
		case <-h.done:
			return
		default:
		}

		_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		if _, err := io.ReadFull(conn, msgType); err != nil {
			if err != io.EOF {
				log.Printf("[%s rpc-handler] connection from %s closed: %v", h.config.TierID, remoteAddr, err)
			}
			return
		}

		switch msgType[0] {
		case msgTypeGradient:
			if err := h.handleGradientFrame(conn, remoteAddr); err != nil {
				log.Printf("WARN: [%s rpc-handler] gradient frame from %s: %v", h.config.TierID, remoteAddr, err)
				return
			}
		case msgTypeBatch:
			if err := h.handleBatchFrame(conn, remoteAddr); err != nil {
				log.Printf("WARN: [%s rpc-handler] batch frame from %s: %v", h.config.TierID, remoteAddr, err)
				return
			}
		case msgTypeHealthCheck:
			if err := h.handleHealthCheckFrame(conn); err != nil {
				log.Printf("WARN: [%s rpc-handler] health check from %s: %v", h.config.TierID, remoteAddr, err)
				return
			}
		default:
			log.Printf("WARN: [%s rpc-handler] unknown message type %d from %s", h.config.TierID, msgType[0], remoteAddr)
			return
		}
	}
}

// handleGradientFrame reads, decodes, and buffers a single-gradient frame,
// then acknowledges it to the sender.
func (h *RPCHandler) handleGradientFrame(conn net.Conn, remoteAddr string) error {
	payloadLen, err := readFrameLen(conn)
	if err != nil {
		return fmt.Errorf("read frame length: %w", err)
	}

	gradient, decodeErr := decodeGradient(limitedPayloadReader(conn, payloadLen))
	if decodeErr != nil {
		_, _ = conn.Write([]byte{ackErr})
		return fmt.Errorf("decode gradient: %w", decodeErr)
	}
	if gradient.SourceNodeID == "" {
		gradient.SourceNodeID = remoteAddr
	}

	if err := h.receiveGradient(gradient); err != nil {
		_, _ = conn.Write([]byte{ackErr})
		return fmt.Errorf("receive gradient: %w", err)
	}

	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if _, err := conn.Write([]byte{ackOK}); err != nil {
		return fmt.Errorf("write ack: %w", err)
	}
	return nil
}

// handleBatchFrame reads and processes a batch-of-gradients frame,
// acknowledging with the number of gradients actually accepted.
func (h *RPCHandler) handleBatchFrame(conn net.Conn, remoteAddr string) error {
	payloadLen, err := readFrameLen(conn)
	if err != nil {
		return fmt.Errorf("read frame length: %w", err)
	}
	body := limitedPayloadReader(conn, payloadLen)

	count, err := readUint32(body)
	if err != nil {
		h.writeBatchAck(conn, ackErr, 0)
		return fmt.Errorf("read batch count: %w", err)
	}
	if count > maxBatchCount {
		h.writeBatchAck(conn, ackErr, 0)
		return fmt.Errorf("batch count too large: %d", count)
	}

	accepted := 0
	for i := uint32(0); i < count; i++ {
		gradLen, err := readFrameLen(body)
		if err != nil {
			h.writeBatchAck(conn, ackErr, accepted)
			return fmt.Errorf("read batch gradient %d length: %w", i, err)
		}
		gradient, decodeErr := decodeGradient(limitedPayloadReader(body, gradLen))
		if decodeErr != nil {
			log.Printf("WARN: [%s rpc-handler] batch gradient %d from %s decode failed: %v",
				h.config.TierID, i, remoteAddr, decodeErr)
			continue
		}
		if gradient.SourceNodeID == "" {
			gradient.SourceNodeID = remoteAddr
		}
		if err := h.receiveGradient(gradient); err != nil {
			log.Printf("WARN: [%s rpc-handler] batch gradient %d from %s rejected: %v",
				h.config.TierID, i, remoteAddr, err)
			continue
		}
		accepted++
	}

	h.writeBatchAck(conn, ackOK, accepted)
	return nil
}

// writeBatchAck sends the 5-byte batch acknowledgement: [status][acceptedCount].
func (h *RPCHandler) writeBatchAck(conn net.Conn, status byte, accepted int) {
	resp := make([]byte, 5)
	resp[0] = status
	binary.BigEndian.PutUint32(resp[1:], uint32(accepted))
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_, _ = conn.Write(resp)
}

// handleHealthCheckFrame replies to a health-check request from a child node.
func (h *RPCHandler) handleHealthCheckFrame(conn net.Conn) error {
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if _, err := conn.Write([]byte{msgTypeHealthReply, 1}); err != nil {
		return fmt.Errorf("write health reply: %w", err)
	}
	return nil
}

// recordGradientReceived updates child health metrics
func (h *RPCHandler) recordGradientReceived(childNodeID string) {
	h.childHealthMu.Lock()
	defer h.childHealthMu.Unlock()

	health := h.childHealth[childNodeID]
	health.GradientsReceived++
	health.LastHealthCheck = time.Now()
	h.childHealth[childNodeID] = health

	atomic.AddInt64(&h.gradientsReceived, 1)
}

// AggregateLoop processes child gradients and matches with parent requests
func (h *RPCHandler) AggregateLoop(ctx context.Context) {
	log.Printf("[%s rpc-handler] aggregate loop started", h.config.TierID)

	ticker := time.NewTicker(h.aggregationTimeout)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Printf("[%s rpc-handler] context cancelled, shutting down", h.config.TierID)
			return

		case <-h.done:
			log.Printf("[%s rpc-handler] shutdown requested", h.config.TierID)
			return

		case gradient, ok := <-h.aggregationChan:
			if !ok {
				log.Printf("[%s rpc-handler] aggregation channel closed, exiting aggregate loop", h.config.TierID)
				return
			}
			if gradient == nil {
				continue
			}
			h.bufferGradient(gradient)

		case <-ticker.C:
			h.flushPendingAggregations(ctx)
		}
	}
}

// bufferGradient buffers an incoming gradient for aggregation
func (h *RPCHandler) bufferGradient(gradient *GradientMessage) {
	h.bufferMu.Lock()
	defer h.bufferMu.Unlock()

	key := fmt.Sprintf("round-%d", gradient.AggregationRound)
	h.childBuffers[key] = append(h.childBuffers[key], gradient)

	// Check if we've exceeded buffer limits
	totalBuffered := 0
	for _, buf := range h.childBuffers {
		totalBuffered += len(buf)
	}
	if totalBuffered > h.maxBufferSize {
		log.Printf("WARN: buffer overflow, dropping oldest gradients")
		// Drop oldest round
		for rk := range h.childBuffers {
			delete(h.childBuffers, rk)
			break
		}
	}
}

// flushPendingAggregations collects child gradients and produces aggregates
func (h *RPCHandler) flushPendingAggregations(ctx context.Context) {
	h.bufferMu.Lock()
	defer h.bufferMu.Unlock()

	if h.asyncMode {
		h.flushAsync(ctx)
		return
	}

	for round, gradients := range h.childBuffers {
		if len(gradients) == 0 {
			continue
		}

		var aggregated *GradientMessage
		var method string
		if h.committeeElection != nil {
			kept, ev, err := h.committeeGradients(ctx, round, gradients)
			if err != nil {
				// Fail closed and skip the round: never aggregate an
				// unelected, unauthenticated, or under-quorum set, and never
				// retry forever (which would stall the tier). The skip is
				// evidenced with the committee root and exclusions.
				reason := "election_failed"
				var skipErr *committeeSkipError
				if errors.As(err, &skipErr) {
					reason = skipErr.Reason()
				}
				ev.Skipped = true
				ev.SkipReason = reason
				h.emitCommitteeEvidence(ev, true, reason)
				log.Printf("ERROR: [%s rpc-handler] skipping round %s (committee-bounded, no fallback): %v", h.config.TierID, round, err)
				delete(h.childBuffers, round)
				continue
			}
			required := h.committeeQuorum()
			if len(kept) < required {
				ev.Skipped = true
				ev.SkipReason = "under_quorum"
				ev.Participating = nodeIDs(kept)
				ev.Quorum = required
				h.emitCommitteeEvidence(ev, true, ev.SkipReason)
				log.Printf("ERROR: [%s rpc-handler] skipping round %s: only %d authenticated committee gradients, quorum %d", h.config.TierID, round, len(kept), required)
				delete(h.childBuffers, round)
				continue
			}
			var localF int
			aggregated, method, localF, err = h.aggregateCommittee(kept)
			if err != nil {
				ev.Method = "rejected"
				ev.LocalF = localF
				ev.Participating = nodeIDs(kept)
				ev.Quorum = required
				ev.Skipped = true
				ev.SkipReason = "aggregation_rejected"
				h.emitCommitteeEvidence(ev, true, ev.SkipReason)
				log.Printf("ERROR: [%s rpc-handler] skipping round %s: local aggregation rejected: %v", h.config.TierID, round, err)
				delete(h.childBuffers, round)
				continue
			}
			// AG-05: a failed binding skips the round; an unverified aggregate
			// is never published or forwarded.
			if err := h.bindAggregate(aggregated, kept); err != nil {
				ev.Method = "rejected"
				ev.LocalF = localF
				ev.Participating = nodeIDs(kept)
				ev.Quorum = required
				ev.Skipped = true
				ev.SkipReason = "aggregation_binding_rejected"
				h.emitCommitteeEvidence(ev, true, ev.SkipReason)
				log.Printf("ERROR: [%s rpc-handler] skipping round %s: AG-05 binding failed: %v", h.config.TierID, round, err)
				delete(h.childBuffers, round)
				continue
			}
			ev.Method = method
			ev.LocalF = localF
			ev.Participating = nodeIDs(kept)
			ev.Quorum = required
			h.emitCommitteeEvidence(ev, false, "")
			log.Printf(
				"[%s rpc-handler] aggregated %d/%d committee gradients (round=%s) method=%s local_f=%d norm=%.4f",
				h.config.TierID,
				len(kept),
				len(gradients),
				round,
				method,
				localF,
				aggregated.Norm,
			)
		} else {
			// Check if we have minimum quorum
			if len(gradients) < h.config.MinQuorumSize {
				continue
			}

			aggregated, method = h.aggregate(gradients)
			if aggregated == nil {
				log.Printf("ERROR: [%s rpc-handler] round %s rejected (non-finite/overflow); not publishing", h.config.TierID, round)
				continue
			}
			// AG-05: skip the round rather than publish an aggregate that
			// cannot be bound and verified when the flag is on.
			if err := h.bindAggregate(aggregated, gradients); err != nil {
				log.Printf("ERROR: [%s rpc-handler] skipping round %s: AG-05 binding failed: %v; not publishing", h.config.TierID, round, err)
				delete(h.childBuffers, round)
				continue
			}
			log.Printf(
				"[%s rpc-handler] aggregated %d gradients from children (round=%s) method=%s norm=%.4f",
				h.config.TierID,
				len(gradients),
				round,
				method,
				aggregated.Norm,
			)
		}

		atomic.AddInt64(&h.gradientsAggregated, 1)
		if h.aggregationCallback != nil {
			h.aggregationCallback(aggregated)
		}
		delete(h.childBuffers, round)
	}
}

// committeeSkipError carries the structured skip reason for a failed
// committee-bounded round so the caller can distinguish an election failure
// from an identity/quorum rejection and report it in evidence.
type committeeSkipError struct {
	reason string
	cause  error
}

func (e *committeeSkipError) Error() string  { return e.reason + ": " + e.cause.Error() }
func (e *committeeSkipError) Unwrap() error  { return e.cause }
func (e *committeeSkipError) Reason() string { return e.reason }

// committeeQuorum returns the minimum number of authenticated gradients a
// committee-bounded round must carry: the elected committee size, raised to
// the tier's configured minimum quorum.
func (h *RPCHandler) committeeQuorum() int {
	quorum := h.committeeTargetSize
	if h.config.MinQuorumSize > quorum {
		quorum = h.config.MinQuorumSize
	}
	return quorum
}

func nodeIDs(gradients []*GradientMessage) []string {
	ids := make([]string, 0, len(gradients))
	for _, g := range gradients {
		if g != nil {
			ids = append(ids, g.SourceNodeID)
		}
	}
	sort.Strings(ids)
	return ids
}

// aggregateCommittee runs the local Multi-Krum step with the configured
// Byzantine tolerance, or rejects the round. The tolerance is NOT capped: if
// the configured f does not satisfy n > 2f+2 the round is rejected with
// reason aggregation_rejected. A weaker f that would satisfy the precondition
// is computed only to report in the error/evidence; it is never used, so the
// round cannot be aggregated with a silently reduced tolerance or a plain
// mean. There is no mean fallback on this path.
func (h *RPCHandler) aggregateCommittee(gradients []*GradientMessage) (*GradientMessage, string, int, error) {
	n := len(gradients)
	derivation := internal.DeriveByzantineF(n, h.config.ByzantineToleranceFrac)
	f := derivation.F
	if derivation.Adjusted {
		return nil, "rejected", f, fmt.Errorf("local multi-krum guard unavailable: configured f=%d cannot satisfy n > 2f+2 with n=%d; refusing to publish an aggregate with a weaker or unfiltered guard", derivation.ConfiguredF, n)
	}
	aggregated, err := h.multiKrumAggregateF(gradients, f)
	if err != nil {
		return nil, "rejected", f, err
	}
	return aggregated, "multi-krum", f, nil
}

// multiKrumAggregateF runs Multi-Krum with an explicit f and enforces the
// n > 2f+2 precondition before ranking. A precondition violation is an error,
// never a fallback to a plain mean.
func (h *RPCHandler) multiKrumAggregateF(gradients []*GradientMessage, f int) (*GradientMessage, error) {
	if f < 0 {
		return nil, fmt.Errorf("multi-krum requires non-negative f (got %d)", f)
	}
	if len(gradients) <= 2*f+2 {
		return nil, fmt.Errorf("multi-krum requires n > 2f+2 (n=%d f=%d)", len(gradients), f)
	}
	updates := make([][]float64, len(gradients))
	for i, g := range gradients {
		updates[i] = g.GradientData
	}
	mean, selected, _, err := internal.MultiKrumAggregate(updates, f, 0)
	if err != nil {
		return nil, err
	}
	result := &GradientMessage{
		GradientID:     fmt.Sprintf("agg-%d", atomic.LoadInt64(&h.gradientsAggregated)),
		Timestamp:      time.Now(),
		DimensionCount: len(mean),
		GradientData:   mean,
	}
	for _, v := range mean {
		result.Norm += v * v
	}
	log.Printf("[%s rpc-handler] multi-krum selected %d/%d children (f=%d)", h.config.TierID, len(selected), len(gradients), f)
	return result, nil
}

// committeeGradients elects the committee for the current epoch, authenticates
// every buffered gradient against the pinned node keys, and returns only the
// gradients from elected NodeIDs (one per NodeID, deterministic order). Any
// election, candidate-source, identity, or quorum failure is returned as a
// committeeSkipError so the caller skips the round without falling back to an
// unelected or unauthenticated set. The evidence records the committee root,
// beacon hash, selected set, exclusions and participation.
func (h *RPCHandler) committeeGradients(ctx context.Context, round string, gradients []*GradientMessage) ([]*GradientMessage, CommitteeEvidence, error) {
	ev := CommitteeEvidence{
		TierID:     h.config.TierID,
		Round:      round,
		InputCount: len(gradients),
		Quorum:     h.committeeQuorum(),
	}
	fail := func(reason string, cause error) ([]*GradientMessage, CommitteeEvidence, error) {
		return nil, ev, &committeeSkipError{reason: reason, cause: cause}
	}
	if h.committeeElection == nil || h.committeeCandidates == nil || h.committeeEpoch == nil || h.identity == nil {
		return fail("election_not_configured", errors.New("committee election, candidate source, epoch source, or identity binding is not configured"))
	}
	epoch := h.committeeEpoch()
	if epoch == 0 {
		return fail("election_failed", errors.New("committee epoch source returned 0"))
	}
	ev.Epoch = epoch
	candidates, err := h.committeeCandidates(ctx, epoch)
	if err != nil {
		return fail("election_failed", fmt.Errorf("candidate source failed for epoch %d: %w", epoch, err))
	}
	if candidates == nil {
		return fail("election_failed", fmt.Errorf("candidate source returned nil for epoch %d", epoch))
	}
	result, err := h.committeeElection.Elect(ctx, epoch, candidates, h.committeeTargetSize)
	if err != nil {
		return fail("election_failed", fmt.Errorf("elect committee for epoch %d (round %s): %w", epoch, round, err))
	}
	ev.BeaconHash = result.BeaconHash
	ev.CommitteeRoot = result.CommitteeRootHash
	ev.Selected = append([]string(nil), result.SelectedNodeIDs...)
	ev.VerifiedCount = result.VerifiedCount

	resolution, err := h.identity.ResolveRound(gradients)
	if err != nil {
		return fail("identity_binding_failed", fmt.Errorf("resolve round %s: %w", round, err))
	}
	ev.Excluded = resolution.Excluded
	ev.DuplicateCount = resolution.DuplicateCount

	selected := make(map[string]struct{}, len(result.SelectedNodeIDs))
	for _, nodeID := range result.SelectedNodeIDs {
		selected[nodeID] = struct{}{}
	}
	kept := make([]*GradientMessage, 0, len(resolution.Participating))
	for _, gradient := range resolution.Participating {
		if _, ok := selected[gradient.SourceNodeID]; ok {
			kept = append(kept, gradient)
		}
	}
	ev.Participating = nodeIDs(kept)
	if len(kept) < h.committeeTargetSize {
		return fail("under_quorum", fmt.Errorf("only %d authenticated gradients from elected committee of %d (excluded=%v)", len(kept), h.committeeTargetSize, resolution.Excluded))
	}
	return kept, ev, nil
}

// flushAsync implements asynchronous consensus: instead of requiring a full
// quorum within a single round, it collects gradients from all rounds within
// the staleness window of the latest observed round and aggregates them
// together (stale-gradient-tolerant aggregation). This allows progress even
// when stragglers miss a round, at the cost of incorporating older updates
// with implicit age decay handled by including them in the aggregate.
func (h *RPCHandler) flushAsync(ctx context.Context) {
	if h.stalenessWindow <= 0 {
		h.stalenessWindow = 3
	}

	// Determine the latest round present in the buffer.
	latest := uint64(0)
	for round := range h.childBuffers {
		// round is "round-N"
		var r uint64
		fmt.Sscanf(round, "round-%d", &r)
		if r > latest {
			latest = r
		}
	}
	if latest == 0 {
		// No round info; fall back to syncing all buffers.
		latest = h.currentRound
	}
	h.currentRound = latest

	// Collect gradients within the staleness window.
	var collected []*GradientMessage
	for round := range h.childBuffers {
		var r uint64
		fmt.Sscanf(round, "round-%d", &r)
		if latest == 0 || r == 0 || latest-r <= uint64(h.stalenessWindow) {
			collected = append(collected, h.childBuffers[round]...)
		}
	}
	if len(collected) == 0 {
		return
	}
	if h.committeeElection != nil {
		kept, ev, err := h.committeeGradients(ctx, "async", collected)
		if err != nil {
			reason := "election_failed"
			var skipErr *committeeSkipError
			if errors.As(err, &skipErr) {
				reason = skipErr.Reason()
			}
			ev.Skipped = true
			ev.SkipReason = reason
			h.emitCommitteeEvidence(ev, true, reason)
			log.Printf("ERROR: [%s rpc-handler] skipping async aggregate (committee-bounded, no fallback): %v", h.config.TierID, err)
			return
		}
		required := h.committeeQuorum()
		if len(kept) < required {
			ev.Skipped = true
			ev.SkipReason = "under_quorum"
			ev.Participating = nodeIDs(kept)
			ev.Quorum = required
			h.emitCommitteeEvidence(ev, true, ev.SkipReason)
			log.Printf("ERROR: [%s rpc-handler] skipping async aggregate: only %d authenticated committee gradients, quorum %d", h.config.TierID, len(kept), required)
			return
		}
		aggregated, method, localF, err := h.aggregateCommittee(kept)
		if err != nil {
			ev.Method = "rejected"
			ev.LocalF = localF
			ev.Participating = nodeIDs(kept)
			ev.Quorum = required
			ev.Skipped = true
			ev.SkipReason = "aggregation_rejected"
			h.emitCommitteeEvidence(ev, true, ev.SkipReason)
			log.Printf("ERROR: [%s rpc-handler] skipping async aggregate (committee-bounded, no fallback): local aggregation rejected: %v", h.config.TierID, err)
			return
		}
		// AG-05: skip rather than publish an aggregate that fails binding.
		if err := h.bindAggregate(aggregated, kept); err != nil {
			ev.Method = "rejected"
			ev.LocalF = localF
			ev.Participating = nodeIDs(kept)
			ev.Quorum = required
			ev.Skipped = true
			ev.SkipReason = "aggregation_binding_rejected"
			h.emitCommitteeEvidence(ev, true, ev.SkipReason)
			log.Printf("ERROR: [%s rpc-handler] skipping async aggregate: AG-05 binding failed: %v", h.config.TierID, err)
			return
		}
		ev.Method = method
		ev.LocalF = localF
		ev.Participating = nodeIDs(kept)
		ev.Quorum = required
		h.emitCommitteeEvidence(ev, false, "")
		log.Printf(
			"[%s rpc-handler] async aggregated %d gradients (window=%d latest=%d) method=%s local_f=%d norm=%.4f",
			h.config.TierID,
			len(kept),
			h.stalenessWindow,
			latest,
			method,
			localF,
			aggregated.Norm,
		)
		atomic.AddInt64(&h.gradientsAggregated, 1)
		if h.aggregationCallback != nil {
			h.aggregationCallback(aggregated)
		}

		// Clear flushed rounds within the window.
		for round := range h.childBuffers {
			var r uint64
			fmt.Sscanf(round, "round-%d", &r)
			if latest == 0 || r == 0 || latest-r <= uint64(h.stalenessWindow) {
				delete(h.childBuffers, round)
			}
		}
		return
	}
	if len(collected) < h.config.MinQuorumSize {
		return
	}

	aggregated, method := h.aggregate(collected)
	if aggregated == nil {
		log.Printf("ERROR: [%s rpc-handler] async aggregate rejected (non-finite/overflow); not publishing", h.config.TierID)
		return
	}
	// AG-05: skip rather than publish an aggregate that fails binding.
	if err := h.bindAggregate(aggregated, collected); err != nil {
		log.Printf("ERROR: [%s rpc-handler] async aggregate skipped: AG-05 binding failed: %v; not publishing", h.config.TierID, err)
		return
	}
	log.Printf(
		"[%s rpc-handler] async aggregated %d gradients (window=%d latest=%d) method=%s norm=%.4f",
		h.config.TierID,
		len(collected),
		h.stalenessWindow,
		latest,
		method,
		aggregated.Norm,
	)
	atomic.AddInt64(&h.gradientsAggregated, 1)
	if h.aggregationCallback != nil {
		h.aggregationCallback(aggregated)
	}

	// Clear flushed rounds within the window.
	for round := range h.childBuffers {
		var r uint64
		fmt.Sscanf(round, "round-%d", &r)
		if latest == 0 || r == 0 || latest-r <= uint64(h.stalenessWindow) {
			delete(h.childBuffers, round)
		}
	}
}

// aggregate combines child gradients using Byzantine-robust Multi-Krum
// selection when there are enough participants. This is the explicit
// unelected/legacy path: it has no committee, so when Multi-Krum's precondition
// cannot be met it degrades to a plain mean. Committee-bounded tiers never
// call this function; they use aggregateCommittee, which rejects instead of
// degrading.
func (h *RPCHandler) aggregate(gradients []*GradientMessage) (result *GradientMessage, method string) {
	aggregated, err := h.multiKrumAggregate(gradients)
	if err != nil {
		// Non-finite data or non-representable magnitudes must not be silently
		// replaced by a plain mean: the fallback reintroduces the contaminated
		// or Inf/NaN result Multi-Krum rejected. Only genuine small-n/quorum
		// errors fall back, and only on this explicit unelected path.
		if internal.IsNonFiniteAggregationError(err) {
			log.Printf("ERROR: [%s rpc-handler] multi-krum rejected non-finite/overflow input (%v); refusing mean fallback", h.config.TierID, err)
			return nil, "rejected"
		}
		log.Printf("WARN: [%s rpc-handler] multi-krum unavailable (%v), falling back to mean aggregation on the explicit UNELECTED path (not Byzantine-robust)", h.config.TierID, err)
		return h.simpleAggregate(gradients), "mean-fallback"
	}
	return aggregated, "multi-krum"
}

// multiKrumAggregate runs Byzantine-robust Multi-Krum selection over the
// buffered child gradients (internal.MultiKrumAggregate) and returns the mean
// of the selected, presumed-honest subset. It enforces n > 2f+2 with the
// largest tolerance that satisfies it and returns an error otherwise; callers
// on the committee path treat any error as a skipped round.
func (h *RPCHandler) multiKrumAggregate(gradients []*GradientMessage) (*GradientMessage, error) {
	n := len(gradients)
	f := int(h.config.ByzantineToleranceFrac * float64(n))
	for f > 0 && n <= 2*f+2 {
		f--
	}
	if n <= 2*f+2 {
		return nil, fmt.Errorf("not enough updates (n=%d) for multi-krum at byzantine tolerance %.2f", n, h.config.ByzantineToleranceFrac)
	}
	return h.multiKrumAggregateF(gradients, f)
}

// simpleAggregate computes mean of child gradients (fallback when there
// aren't enough updates for Multi-Krum's Byzantine-tolerance guarantee).
func (h *RPCHandler) simpleAggregate(gradients []*GradientMessage) *GradientMessage {
	if len(gradients) == 0 {
		return &GradientMessage{}
	}

	updates := make([][]float64, len(gradients))
	for i, g := range gradients {
		updates[i] = g.GradientData
	}
	// The pure core (internal.SimpleAggregateMean) is the same per-addend
	// mean as the inline loop below, factored so the Lean ↔ Lean differential
	// slice can test the exact arithmetic. It returns an error instead of
	// panicking on ragged dimensions; the RPC path then skips the round.
	mean, err := internal.SimpleAggregateMean(updates)
	if err != nil {
		log.Printf("ERROR: [%s rpc-handler] mean aggregation rejected: %v", h.config.TierID, err)
		return nil
	}

	result := &GradientMessage{
		GradientID:     fmt.Sprintf("agg-%d", atomic.LoadInt64(&h.gradientsAggregated)),
		Timestamp:      time.Now(),
		DimensionCount: len(mean),
		GradientData:   mean,
	}

	// Compute norm
	for _, val := range mean {
		result.Norm += val * val
	}

	return result
}

// GetChildHealth returns health of specific child node
func (h *RPCHandler) GetChildHealth(childNodeID string) (FederationHealth, bool) {
	h.childHealthMu.RLock()
	defer h.childHealthMu.RUnlock()
	health, ok := h.childHealth[childNodeID]
	return health, ok
}

// Stats returns handler statistics
func (h *RPCHandler) Stats() map[string]interface{} {
	h.bufferMu.Lock()
	totalBuffered := 0
	for _, buf := range h.childBuffers {
		totalBuffered += len(buf)
	}
	h.bufferMu.Unlock()

	result := map[string]interface{}{
		"tier":                 h.config.TierID,
		"gradients_received":   atomic.LoadInt64(&h.gradientsReceived),
		"gradients_aggregated": atomic.LoadInt64(&h.gradientsAggregated),
		"buffered_gradients":   totalBuffered,
		"child_nodes":          len(h.config.ChildNodeIDs),
		"min_quorum":           h.config.MinQuorumSize,
	}

	// Committee-bounded round evidence: the last election/aggregation record
	// and the skip counter by reason. Absent (nil) when the handler is not
	// committee-bounded.
	h.evidenceMu.Lock()
	skips := make(map[string]int64, len(h.committeeSkips))
	for reason, count := range h.committeeSkips {
		skips[reason] = count
	}
	last := h.lastCommitteeEvidence
	h.evidenceMu.Unlock()
	if h.committeeElection != nil {
		result["committee_skips"] = skips
		result["committee_last_skip_reason"] = last.SkipReason
		result["committee_last_epoch"] = last.Epoch
		result["committee_last_root"] = last.CommitteeRoot
		result["committee_last_participating"] = last.Participating
		result["committee_last_skipped"] = last.Skipped
	}
	return result
}

// Close gracefully shuts down RPC handler
func (h *RPCHandler) Close() error {
	// Signal goroutines to stop first, so acceptLoop's post-Accept-error
	// check sees it immediately instead of logging/spinning on "use of
	// closed network connection" until its next top-of-loop check.
	select {
	case <-h.done:
		// already closed
	default:
		close(h.done)
	}

	// Close the listener to unblock any in-flight Accept
	if h.listener != nil {
		_ = h.listener.Close()
	}

	// Close active connections to unblock any Read/Write
	h.connMu.Lock()
	for c := range h.conns {
		_ = c.Close()
	}
	h.connMu.Unlock()

	// Wait for connection handlers to finish
	h.connWg.Wait()

	// Now safe to close aggregation channel
	close(h.aggregationChan)

	log.Printf("[%s rpc-handler] shutting down (received %d, aggregated %d)",
		h.config.TierID, atomic.LoadInt64(&h.gradientsReceived), atomic.LoadInt64(&h.gradientsAggregated))
	return nil
}
