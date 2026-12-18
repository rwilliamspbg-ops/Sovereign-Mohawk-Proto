// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0
//
// HTTP transport for signed epoch beacons. This is the production-shaped beacon
// provider: it fetches a timestamp-bound, Ed25519-signed beacon over the
// configured URL and fails closed on transport, encoding, freshness, signer, or
// signature errors. StaticBeaconProvider remains an operator/test-only provider.

package hbft

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultHTTPTimeout = 5 * time.Second
	defaultHTTPMaxAge  = 5 * time.Minute
	defaultHTTPMaxSkew = time.Minute
	maxHTTPBodyBytes   = 64 * 1024
)

// HTTPBeaconConfig configures an HTTPBeaconProvider. BaseURL must be an HTTPS
// endpoint, or an HTTP loopback endpoint for local tests; Trusted maps signer
// IDs to Ed25519 public keys. MaxAge bounds how old a beacon may be; MaxSkew
// allows small clock disagreement for future timestamps.
type HTTPBeaconConfig struct {
	BaseURL string
	Trusted map[string]ed25519.PublicKey
	MaxAge  time.Duration
	MaxSkew time.Duration
	Client  *http.Client
	Now     func() time.Time
}

// HTTPBeaconProvider fetches one epoch beacon from a signed beacon service.
type HTTPBeaconProvider struct {
	baseURL string
	trusted map[string]ed25519.PublicKey
	maxAge  time.Duration
	maxSkew time.Duration
	client  *http.Client
	now     func() time.Time
}

type httpBeaconResponse struct {
	EpochID       uint64 `json:"epoch_id"`
	RandomnessHex string `json:"randomness_hex"`
	SignerID      string `json:"signer_id"`
	SignatureHex  string `json:"signature_hex"`
	IssuedAtUnix  int64  `json:"issued_at_unix"`
}

// NewHTTPBeaconProvider validates configuration and returns a fail-closed
// provider. A nil client gets a 5s timeout; a nil Now gets time.Now.
func NewHTTPBeaconProvider(cfg HTTPBeaconConfig) (*HTTPBeaconProvider, error) {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return nil, fmt.Errorf("HTTP beacon: BaseURL is required")
	}
	u, err := url.Parse(cfg.BaseURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("HTTP beacon: BaseURL is not a valid URL: %w", err)
	}
	loopback := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
	if u.Scheme != "https" && (u.Scheme != "http" || !loopback) {
		return nil, fmt.Errorf("HTTP beacon: BaseURL must use HTTPS (loopback HTTP only for local tests)")
	}
	if len(cfg.Trusted) == 0 {
		return nil, fmt.Errorf("HTTP beacon: at least one trusted signer is required")
	}
	maxAge := cfg.MaxAge
	if maxAge == 0 {
		maxAge = defaultHTTPMaxAge
	}
	if maxAge <= 0 {
		return nil, fmt.Errorf("HTTP beacon: MaxAge must be positive")
	}
	maxSkew := cfg.MaxSkew
	if maxSkew == 0 {
		maxSkew = defaultHTTPMaxSkew
	}
	if maxSkew < 0 {
		return nil, fmt.Errorf("HTTP beacon: MaxSkew must be nonnegative")
	}
	client := cfg.Client
	if client == nil {
		client = &http.Client{Timeout: defaultHTTPTimeout}
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	trusted := make(map[string]ed25519.PublicKey, len(cfg.Trusted))
	for signerID, pub := range cfg.Trusted {
		if len(pub) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("HTTP beacon: trusted key %q has length %d, want %d", signerID, len(pub), ed25519.PublicKeySize)
		}
		trusted[signerID] = append(ed25519.PublicKey(nil), pub...)
	}
	return &HTTPBeaconProvider{
		baseURL: strings.TrimRight(cfg.BaseURL, "/"),
		trusted: trusted,
		maxAge:  maxAge,
		maxSkew: maxSkew,
		client:  client,
		now:     now,
	}, nil
}

// GetBeacon fetches and verifies epoch epoch. It rejects non-200 responses,
// malformed payloads, wrong epochs, zero randomness, untrusted signers, bad
// signatures, expired beacons, and future timestamps beyond MaxSkew.
func (p *HTTPBeaconProvider) GetBeacon(ctx context.Context, epoch uint64) (EpochBeacon, error) {
	if p == nil {
		return EpochBeacon{}, fmt.Errorf("HTTP beacon: nil provider")
	}
	if ctx == nil {
		return EpochBeacon{}, fmt.Errorf("HTTP beacon: nil context")
	}
	endpoint := fmt.Sprintf("%s/epochs/%d", p.baseURL, epoch)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return EpochBeacon{}, fmt.Errorf("HTTP beacon: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return EpochBeacon{}, fmt.Errorf("HTTP beacon: fetch epoch %d: %w", epoch, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return EpochBeacon{}, fmt.Errorf("HTTP beacon: epoch %d: status %s", epoch, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxHTTPBodyBytes+1))
	if err != nil {
		return EpochBeacon{}, fmt.Errorf("HTTP beacon: read epoch %d response: %w", epoch, err)
	}
	if len(body) > maxHTTPBodyBytes {
		return EpochBeacon{}, fmt.Errorf("HTTP beacon: epoch %d response exceeds %d bytes", epoch, maxHTTPBodyBytes)
	}
	var payload httpBeaconResponse
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&payload); err != nil {
		return EpochBeacon{}, fmt.Errorf("HTTP beacon: decode epoch %d response: %w", epoch, err)
	}
	if payload.EpochID != epoch {
		return EpochBeacon{}, fmt.Errorf("HTTP beacon: epoch %d != response epoch %d", epoch, payload.EpochID)
	}
	randomness, err := hex.DecodeString(payload.RandomnessHex)
	if err != nil || len(randomness) != 32 {
		return EpochBeacon{}, fmt.Errorf("HTTP beacon: epoch %d has invalid randomness encoding", epoch)
	}
	signature, err := hex.DecodeString(payload.SignatureHex)
	if err != nil || len(signature) != ed25519.SignatureSize {
		return EpochBeacon{}, fmt.Errorf("HTTP beacon: epoch %d has invalid signature encoding", epoch)
	}
	if payload.IssuedAtUnix <= 0 {
		return EpochBeacon{}, fmt.Errorf("HTTP beacon: epoch %d has no issuance time", epoch)
	}
	beacon := EpochBeacon{
		EpochID:      payload.EpochID,
		Randomness:   [32]byte(randomness),
		Signature:    signature,
		SignerID:     payload.SignerID,
		IssuedAtUnix: payload.IssuedAtUnix,
	}
	if err := verifySignedBeacon(beacon, p.trusted); err != nil {
		return EpochBeacon{}, fmt.Errorf("HTTP beacon: epoch %d: %w", epoch, err)
	}
	now := p.now()
	issued := time.Unix(beacon.IssuedAtUnix, 0).UTC()
	if issued.After(now.Add(p.maxSkew)) {
		return EpochBeacon{}, fmt.Errorf("HTTP beacon: epoch %d beacon is too far in the future", epoch)
	}
	if age := now.Sub(issued); age > p.maxAge {
		return EpochBeacon{}, fmt.Errorf("HTTP beacon: epoch %d beacon is stale by %s (max %s)", epoch, age, p.maxAge)
	}
	return beacon, nil
}

// VerifyBeacon checks the epoch, signer, randomness, and signature. Freshness
// is intentionally not checked here because VerifyBeacon has no clock/max-age
// policy; HTTPBeaconProvider.GetBeacon applies that before returning a beacon.
func (p *HTTPBeaconProvider) VerifyBeacon(beacon EpochBeacon) error {
	if p == nil {
		return fmt.Errorf("HTTP beacon: nil provider")
	}
	return verifySignedBeacon(beacon, p.trusted)
}
