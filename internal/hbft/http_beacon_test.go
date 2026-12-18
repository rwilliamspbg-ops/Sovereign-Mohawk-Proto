// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0

package hbft

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func makeTimedTestBeacon(t *testing.T, epoch uint64, randomness [32]byte, signer ed25519.PrivateKey, signerID string, issuedAt time.Time) EpochBeacon {
	t.Helper()
	beacon := EpochBeacon{
		EpochID:      epoch,
		Randomness:   randomness,
		SignerID:     signerID,
		IssuedAtUnix: issuedAt.Unix(),
	}
	beacon.Signature = ed25519.Sign(signer, beaconMessageWithTime(beacon))
	return beacon
}

func TestHTTPBeaconProviderValidAndFailClosed(t *testing.T) {
	signer := ed25519TestKey(0x5a)
	other := ed25519TestKey(0x5b)
	signerID := "test-beacon-signing-key"
	epoch := uint64(7)
	randomness := testRandomness("http-beacon")
	now := time.Now().UTC()
	valid := makeTimedTestBeacon(t, epoch, randomness, signer, signerID, now)

	tests := []struct {
		name    string
		beacon  EpochBeacon
		status  int
		maxAge  time.Duration
		maxSkew time.Duration
		wantErr bool
	}{
		{
			name:    "valid",
			beacon:  valid,
			status:  http.StatusOK,
			maxAge:  5 * time.Minute,
			maxSkew: time.Minute,
		},
		{
			name:    "stale",
			beacon:  makeTimedTestBeacon(t, epoch, randomness, signer, signerID, now.Add(-10*time.Minute)),
			status:  http.StatusOK,
			maxAge:  5 * time.Minute,
			maxSkew: time.Minute,
			wantErr: true,
		},
		{
			name:    "future",
			beacon:  makeTimedTestBeacon(t, epoch, randomness, signer, signerID, now.Add(10*time.Minute)),
			status:  http.StatusOK,
			maxAge:  5 * time.Minute,
			maxSkew: time.Minute,
			wantErr: true,
		},
		{
			name:    "wrong epoch",
			beacon:  makeTimedTestBeacon(t, epoch+1, randomness, signer, signerID, now),
			status:  http.StatusOK,
			maxAge:  5 * time.Minute,
			maxSkew: time.Minute,
			wantErr: true,
		},
		{
			name: "bad signature",
			beacon: func() EpochBeacon {
				b := valid
				b.Signature = append([]byte(nil), b.Signature...)
				b.Signature[len(b.Signature)-1] ^= 1
				return b
			}(),
			status:  http.StatusOK,
			maxAge:  5 * time.Minute,
			maxSkew: time.Minute,
			wantErr: true,
		},
		{
			name: "untrusted signer",
			beacon: func() EpochBeacon {
				b := makeTimedTestBeacon(t, epoch, randomness, other, "other-key", now)
				return b
			}(),
			status:  http.StatusOK,
			maxAge:  5 * time.Minute,
			maxSkew: time.Minute,
			wantErr: true,
		},
		{
			name: "zero randomness",
			beacon: func() EpochBeacon {
				b := valid
				b.Randomness = [32]byte{}
				return b
			}(),
			status:  http.StatusOK,
			maxAge:  5 * time.Minute,
			maxSkew: time.Minute,
			wantErr: true,
		},
		{
			name:    "wrong status",
			beacon:  valid,
			status:  http.StatusNotFound,
			maxAge:  5 * time.Minute,
			maxSkew: time.Minute,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			beacon := tt.beacon
			payload := httpBeaconResponse{
				EpochID:       beacon.EpochID,
				RandomnessHex: hex.EncodeToString(beacon.Randomness[:]),
				SignerID:      beacon.SignerID,
				SignatureHex:  hex.EncodeToString(beacon.Signature),
				IssuedAtUnix:  beacon.IssuedAtUnix,
			}
			body, err := json.Marshal(payload)
			if err != nil {
				t.Fatalf("marshal payload: %v", err)
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != fmt.Sprintf("/epochs/%d", epoch) {
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				_, _ = w.Write(body)
			}))
			defer srv.Close()

			trusted := map[string]ed25519.PublicKey{signerID: signer.Public().(ed25519.PublicKey)}
			provider, err := NewHTTPBeaconProvider(HTTPBeaconConfig{
				BaseURL: srv.URL,
				Trusted: trusted,
				MaxAge:  tt.maxAge,
				MaxSkew: tt.maxSkew,
				Now:     func() time.Time { return now },
			})
			if err != nil {
				t.Fatalf("new provider: %v", err)
			}
			if tt.name == "valid" {
				if err := verifySignedBeacon(beacon, provider.trusted); err != nil {
					t.Fatalf("provider trusted direct verify: %v", err)
				}
			}
			got, err := provider.GetBeacon(t.Context(), epoch)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("GetBeacon succeeded, want error; got %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("GetBeacon: %v", err)
			}
			if got.EpochID != epoch || got.SignerID != signerID || got.IssuedAtUnix != beacon.IssuedAtUnix {
				t.Fatalf("got unexpected beacon: %+v", got)
			}
			if got.Randomness != randomness {
				t.Fatalf("randomness mismatch")
			}
		})
	}
}

func TestHTTPBeaconDirectVerify(t *testing.T) {
	signer := ed25519TestKey(0x5a)
	signerID := "test-beacon-signing-key"
	now := time.Now().UTC()
	beacon := makeTimedTestBeacon(t, 7, testRandomness("direct-verify"), signer, signerID, now)
	trusted := map[string]ed25519.PublicKey{signerID: signer.Public().(ed25519.PublicKey)}
	if err := verifySignedBeacon(beacon, trusted); err != nil {
		t.Fatalf("direct verify: %v (msglen=%d issued=%d)", err, len(beaconMessageWithTime(beacon)), beacon.IssuedAtUnix)
	}
}

func TestHTTPBeaconProviderVerifyBeaconRejectsTamperedTimestamp(t *testing.T) {
	signer := ed25519TestKey(0x5a)
	signerID := "test-beacon-signing-key"
	now := time.Now().UTC()
	beacon := makeTimedTestBeacon(t, 7, testRandomness("tamper-time"), signer, signerID, now)
	beacon.IssuedAtUnix++

	provider, err := NewHTTPBeaconProvider(HTTPBeaconConfig{
		BaseURL: "https://beacon.example.com",
		Trusted: map[string]ed25519.PublicKey{signerID: signer.Public().(ed25519.PublicKey)},
	})
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}
	if err := provider.VerifyBeacon(beacon); err == nil {
		t.Fatal("VerifyBeacon accepted a timestamp-tampered beacon")
	}
}
