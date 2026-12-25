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

package tpm

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	fileRetryAttempts = 5

	// xmssMaxSignaturesDefault bounds the one-time signature indices a single
	// hash-sig key may sign. Exceeding it returns ErrXMSSKeyExhausted rather
	// than silently reusing an index.
	xmssMaxSignaturesDefault uint64 = 100000

	// xmssKeyValidForDefault is the default lifetime of a hash-sig key.
	xmssKeyValidForDefault = 30 * 24 * time.Hour

	// xmssKeyMetaSuffix is the durable per-node key metadata file.
	xmssKeyMetaSuffix = ".xmss-keymeta"

	// xmssWatermarkSuffix is the durable per-node replay high-water mark.
	xmssWatermarkSuffix = ".xmss-watermark"
)

type xmssKeyMeta struct {
	KeyID         string    `json:"key_id"`
	CreatedAt     time.Time `json:"created_at"`
	ExpiresAt     time.Time `json:"expires_at"`
	MaxSignatures uint64    `json:"max_signatures"`
}

// xmssKeyLimits reads the configured exhaustion ceiling and key lifetime.
// Invalid values are errors: a misconfigured ceiling must not silently become
// unlimited or zero.
func xmssKeyLimits() (maxSignatures uint64, validFor time.Duration, err error) {
	maxRaw := strings.TrimSpace(os.Getenv("MOHAWK_TPM_XMSS_MAX_SIGNATURES"))
	validRaw := strings.TrimSpace(os.Getenv("MOHAWK_TPM_XMSS_KEY_VALID_FOR"))

	if maxRaw == "" {
		maxSignatures = xmssMaxSignaturesDefault
	} else {
		maxSignatures, err = strconv.ParseUint(maxRaw, 10, 64)
		if err != nil {
			return 0, 0, fmt.Errorf("parse MOHAWK_TPM_XMSS_MAX_SIGNATURES=%q: %w", maxRaw, err)
		}
		if maxSignatures == 0 {
			return 0, 0, fmt.Errorf("MOHAWK_TPM_XMSS_MAX_SIGNATURES must be > 0 (got 0); refusing an unlimited or zero ceiling")
		}
	}

	if validRaw == "" {
		validFor = xmssKeyValidForDefault
	} else {
		validFor, err = time.ParseDuration(validRaw)
		if err != nil {
			return 0, 0, fmt.Errorf("parse MOHAWK_TPM_XMSS_KEY_VALID_FOR=%q: %w", validRaw, err)
		}
		if validFor <= 0 {
			return 0, 0, fmt.Errorf("MOHAWK_TPM_XMSS_KEY_VALID_FOR must be > 0 (got %q)", validRaw)
		}
	}
	return maxSignatures, validFor, nil
}

func xmssKeyMetaPath(nodeID string) string {
	dir := strings.TrimSpace(os.Getenv("MOHAWK_TPM_XMSS_STATE_DIR"))
	if dir == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(nodeID))
	return filepath.Join(dir, hex.EncodeToString(sum[:])+xmssKeyMetaSuffix)
}

// xmssWatermarkPath returns the durable per-node replay high-water mark path.
// The verifier's replay watermark must be separate from the shared issuer/
// enrollment state: the issuer (agent) also keeps a local watermark there, and
// reading that as the verifier's would reject the first quote as a replay.
// MOHAWK_TPM_REPLAY_WATERMARK_DIR overrides the directory for verifiers; when
// unset, the identity state dir is used (backwards compatible).
func xmssWatermarkPath(nodeID string) string {
	dir := strings.TrimSpace(os.Getenv("MOHAWK_TPM_REPLAY_WATERMARK_DIR"))
	if dir == "" {
		dir = strings.TrimSpace(os.Getenv("MOHAWK_TPM_IDENTITY_STATE_DIR"))
	}
	if dir == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(nodeID))
	return filepath.Join(dir, hex.EncodeToString(sum[:])+xmssWatermarkSuffix)
}

// loadOrCreateXMSSKeyMeta returns the durable key metadata for nodeID,
// creating it on first use with the configured lifetime and ceiling. Creation
// is the only time the key epoch can be anchored; callers that need the epoch
// to predate the first quote must pre-provision the metadata file.
// xmssInMemoryMeta holds the key epoch when MOHAWK_TPM_XMSS_STATE_DIR is
// unset. Without a durable directory the issuer cannot anchor a key epoch
// across restarts, but it still enforces the ceiling and lifetime for the
// life of the process (the hash-sig seed is ephemeral in that mode unless a
// seed is configured, so the process start is the correct epoch anchor).
var (
	xmssInMemoryMetaMu sync.Mutex
	xmssInMemoryMeta   = map[string]xmssKeyMeta{}
	processStartTime   = time.Now().UTC()
)

func loadOrCreateXMSSKeyMeta(nodeID string) (xmssKeyMeta, error) {
	path := xmssKeyMetaPath(nodeID)
	if path == "" {
		xmssInMemoryMetaMu.Lock()
		defer xmssInMemoryMetaMu.Unlock()
		if meta, ok := xmssInMemoryMeta[nodeID]; ok {
			return meta, nil
		}
		maxSignatures, validFor, err := xmssKeyLimits()
		if err != nil {
			return xmssKeyMeta{}, err
		}
		now := processStartTime
		idSum := sum256(nodeID)
		meta := xmssKeyMeta{
			KeyID:         hex.EncodeToString(idSum[:8]),
			CreatedAt:     now,
			ExpiresAt:     now.Add(validFor),
			MaxSignatures: maxSignatures,
		}
		xmssInMemoryMeta[nodeID] = meta
		log.Printf("attestation warning xmss key metadata is in-memory only (MOHAWK_TPM_XMSS_STATE_DIR unset): "+
			"node=%s expires_at=%s max_signatures=%d; set the state dir for durable key epochs and replay watermarks",
			nodeID, meta.ExpiresAt.Format(time.RFC3339), meta.MaxSignatures)
		return meta, nil
	}
	maxSignatures, validFor, err := xmssKeyLimits()
	if err != nil {
		return xmssKeyMeta{}, err
	}
	raw, err := os.ReadFile(path)
	if err == nil {
		var meta xmssKeyMeta
		if err := json.Unmarshal(raw, &meta); err != nil {
			return xmssKeyMeta{}, fmt.Errorf("%w: parse %s: %v", ErrXMSSKeyMetadataMissing, path, err)
		}
		if meta.MaxSignatures == 0 || meta.ExpiresAt.IsZero() {
			return xmssKeyMeta{}, fmt.Errorf("%w: %s is incomplete", ErrXMSSKeyMetadataMissing, path)
		}
		return meta, nil
	}
	if !os.IsNotExist(err) {
		return xmssKeyMeta{}, fmt.Errorf("read xmss key metadata %s: %w", path, err)
	}
	now := time.Now().UTC()
	idSum := sum256(nodeID)
	meta := xmssKeyMeta{
		KeyID:         hex.EncodeToString(idSum[:8]),
		CreatedAt:     now,
		ExpiresAt:     now.Add(validFor),
		MaxSignatures: maxSignatures,
	}
	if err := writeXMSSKeyMeta(path, meta); err != nil {
		return xmssKeyMeta{}, err
	}
	log.Printf("attestation xmss key epoch created node=%s path=%s created_at=%s expires_at=%s max_signatures=%d",
		nodeID, path, meta.CreatedAt.Format(time.RFC3339), meta.ExpiresAt.Format(time.RFC3339), meta.MaxSignatures)
	return meta, nil
}

func writeXMSSKeyMeta(path string, meta xmssKeyMeta) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create xmss key metadata dir: %w", err)
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		return fmt.Errorf("marshal xmss key metadata: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".keymeta-*")
	if err != nil {
		return fmt.Errorf("create xmss key metadata temp: %w", err)
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write xmss key metadata: %w", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod xmss key metadata: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close xmss key metadata: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("install xmss key metadata: %w", err)
	}
	return nil
}

// checkIssuanceLimits fails closed when the current index would exhaust the
// key or when the key's validity window has closed. It must run before a
// quote is issued so an exhausted or expired key never produces a quotable
// signature.
func checkIssuanceLimits(nodeID string, nextIndex uint64) (xmssKeyMeta, error) {
	meta, err := loadOrCreateXMSSKeyMeta(nodeID)
	if err != nil {
		return meta, err
	}
	if now := time.Now(); now.After(meta.ExpiresAt) {
		return meta, fmt.Errorf("%w: node=%s key expired at %s (rotate the hash-sig key and bump the epoch)", ErrXMSSKeyExpired, nodeID, meta.ExpiresAt.Format(time.RFC3339))
	}
	if nextIndex >= meta.MaxSignatures {
		return meta, fmt.Errorf("%w: node=%s next index %d >= max %d (rotate the hash-sig key)", ErrXMSSKeyExhausted, nodeID, nextIndex, meta.MaxSignatures)
	}
	return meta, nil
}

// checkVerificationLimits applies the same policy on the verifier side using
// the values carried in the signed quote. The ceiling is policy; the expiry is
// signed by the issuer so it cannot be downgraded by the presenter.
func checkVerificationLimits(nodeID string, envelope QuoteEnvelope) error {
	maxSignatures, _, err := xmssKeyLimits()
	if err != nil {
		return err
	}
	if envelope.SignatureIndex >= maxSignatures {
		return fmt.Errorf("%w: node=%s quote index %d >= max %d", ErrXMSSKeyExhausted, nodeID, envelope.SignatureIndex, maxSignatures)
	}
	if envelope.KeyExpiresAt.IsZero() {
		// Legacy quotes predate key-lifecycle metadata. The quote TTL remains
		// the backstop, but the missing key expiry is reported so operators
		// can see the legacy path in telemetry.
		log.Printf("attestation warning node=%s quote lacks key_expires_at; falling back to quote expires_at %s (legacy format)", nodeID, envelope.ExpiresAt.Format(time.RFC3339))
		if time.Now().After(envelope.ExpiresAt) {
			return fmt.Errorf("%w: node=%s legacy quote expired at %s", ErrQuoteExpired, nodeID, envelope.ExpiresAt.Format(time.RFC3339))
		}
		return nil
	}
	if time.Now().After(envelope.KeyExpiresAt) {
		return fmt.Errorf("%w: node=%s xmss key expired at %s", ErrXMSSKeyExpired, nodeID, envelope.KeyExpiresAt.Format(time.RFC3339))
	}
	return nil
}

// watermarkMu/watermarks keep the in-process high-water mark in memory so
// concurrent verifications do not contend on the durable file per quote. The
// durable file remains the cross-process source of truth and is loaded on a
// cache miss.
var (
	watermarkMu     sync.RWMutex
	watermarks      = map[string]uint64{}
	watermarkLoaded = map[string]bool{}
)

// readWatermark returns the replay high-water mark for nodeID, from memory
// when available and from the durable store otherwise.
func readWatermark(nodeID string) (uint64, bool, error) {
	watermarkMu.RLock()
	cachedValue, ok := watermarks[nodeID]
	loaded := watermarkLoaded[nodeID]
	watermarkMu.RUnlock()
	if loaded {
		return cachedValue, ok, nil
	}

	path := xmssWatermarkPath(nodeID)
	if path == "" {
		watermarkMu.Lock()
		watermarkLoaded[nodeID] = true
		watermarkMu.Unlock()
		return 0, false, nil
	}
	raw, err := retryFileRead(path)
	if err != nil {
		if os.IsNotExist(err) {
			watermarkMu.Lock()
			watermarkLoaded[nodeID] = true
			watermarkMu.Unlock()
			return 0, false, nil
		}
		return 0, false, fmt.Errorf("read xmss replay watermark %s: %w", path, err)
	}
	value, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("parse xmss replay watermark %s: %w", path, err)
	}
	watermarkMu.Lock()
	watermarks[nodeID] = value
	watermarkLoaded[nodeID] = true
	watermarkMu.Unlock()
	return value, true, nil
}

// advanceWatermark durably records a verified signature index. It is called
// only after the quote has fully verified, so a failed verification never
// advances the high-water mark.
func advanceWatermark(nodeID string, index uint64) error {
	path := xmssWatermarkPath(nodeID)
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create replay watermark dir: %w", err)
	}
	// Windows can briefly deny a rename over a file another goroutine has
	// open; retry the whole publish before failing closed.
	var lastErr error
	for attempt := 0; attempt < fileRetryAttempts; attempt++ {
		tmp, err := os.CreateTemp(filepath.Dir(path), ".watermark-*")
		if err != nil {
			return fmt.Errorf("create replay watermark temp: %w", err)
		}
		tmpName := tmp.Name()
		// Store last_index+1 so an empty store (0) means "nothing verified" and
		// the first quote (index 0) is not mistaken for a replay.
		if _, err := tmp.WriteString(strconv.FormatUint(index+1, 10)); err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
			return fmt.Errorf("write replay watermark: %w", err)
		}
		if err := tmp.Close(); err != nil {
			_ = os.Remove(tmpName)
			return fmt.Errorf("close replay watermark: %w", err)
		}
		if err := os.Rename(tmpName, path); err == nil {
			return nil
		} else {
			lastErr = err
		}
		_ = os.Remove(tmpName)
		time.Sleep(time.Duration(attempt+1) * 2 * time.Millisecond)
	}
	return fmt.Errorf("install replay watermark after %d attempts: %w", fileRetryAttempts, lastErr)
}

// retryFileRead retries transient file locks (notably Windows rename/seek
// races) before surfacing an error. A missing file is not retried: it is a
// legitimate "no watermark yet" result.
func retryFileRead(path string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < fileRetryAttempts; attempt++ {
		raw, err := os.ReadFile(path)
		if err == nil {
			return raw, nil
		}
		if os.IsNotExist(err) {
			return nil, err
		}
		lastErr = err
		time.Sleep(time.Duration(attempt+1) * 2 * time.Millisecond)
	}
	return nil, lastErr
}

func sum256(parts ...string) [32]byte {
	h := sha256.New()
	for _, part := range parts {
		_, _ = h.Write([]byte(part))
		_, _ = h.Write([]byte{0})
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}
