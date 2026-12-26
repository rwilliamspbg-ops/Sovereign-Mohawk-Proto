package tpm

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"log"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/hva"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/metrics"
)

type CachedQuote struct {
	Quote     []byte
	ExpiresAt time.Time
}

type QuoteEnvelope struct {
	NodeID        string    `json:"node_id"`
	PCRDigest     []byte    `json:"pcr_digest"`
	IssuedAt      time.Time `json:"issued_at"`
	ExpiresAt     time.Time `json:"expires_at"`
	SignatureAlgo string    `json:"signature_algo,omitempty"`
	HashSigKeyID  string    `json:"hash_sig_key_id,omitempty"`
	// CertFingerprint is the SHA-256 of the leaf certificate DER. It is bound
	// into the signed payload so the certificate that chains to the trusted CA
	// cannot be swapped for another valid certificate for the same nodeID.
	CertFingerprint string `json:"cert_fingerprint"`
	// HashSigPubKeyID is the SHA-256 of the XMSS public key in HashSigPublic.
	// It is bound into the signed payload and must match the enrollment record
	// issued for this node and signature index.
	HashSigPubKeyID string `json:"hash_sig_pubkey_id,omitempty"`
	SignatureIndex  uint64 `json:"signature_index,omitempty"`
	// KeyExpiresAt is the hash-sig key's validity window, signed with the
	// quote. Verify rejects quotes after it even while the quote itself is
	// still within its short lease TTL.
	KeyExpiresAt   time.Time `json:"key_expires_at,omitempty"`
	HashSigPublic  []byte    `json:"hash_sig_public,omitempty"`
	Signature      []byte    `json:"signature"`
	CertificatePEM []byte    `json:"certificate_pem"`
}

type AttestationSignatureMode string

const (
	AttestationSignatureRSA  AttestationSignatureMode = "rsa-pss-sha256"
	AttestationSignatureXMSS AttestationSignatureMode = "xmss"
)

func ParseAttestationSignatureMode(raw string) AttestationSignatureMode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "default", "pqc", string(AttestationSignatureXMSS), "lms", "xmss-lms":
		return AttestationSignatureXMSS
	case string(AttestationSignatureRSA), "rsa", "rsa-pss":
		return AttestationSignatureRSA
	default:
		return AttestationSignatureMode("")
	}
}

func ActiveAttestationSignatureMode() AttestationSignatureMode {
	return ParseAttestationSignatureMode(os.Getenv("MOHAWK_TPM_IDENTITY_SIG_MODE"))
}

type Authority struct {
	cert *x509.Certificate
	key  *rsa.PrivateKey
}

type Attestor struct {
	nodeID    string
	authority *Authority
	certPath  string
	keyPath   string
	tlsCert   tls.Certificate
	leafCert  *x509.Certificate
	key       *rsa.PrivateKey
	pcrDigest []byte
	sigMode   AttestationSignatureMode
	hashSeed  [32]byte
	hashKeyID string
	statePath string
	sigIndex  uint64
	sigMu     sync.Mutex
}

var (
	quoteCache        = make(map[string]CachedQuote)
	cacheMutex        sync.RWMutex
	refreshInFlight   = map[string]bool{}
	refreshMutex      sync.Mutex
	defaultAuthority  *Authority
	defaultAuthorityE error
	authorityMutex    sync.Mutex
	attestors         = map[string]*Attestor{}
	attestorMutex     sync.Mutex
	xmssSeenIndex     = map[string]uint64{}
	xmssSeenQuotes    = map[string]string{}
	xmssSeenMutex     sync.Mutex
)

const (
	defaultAuthorityTTL          = 24 * time.Hour
	defaultAuthorityRotateBefore = 30 * time.Minute
	defaultQuoteLeaseTTL         = 5 * time.Minute
	defaultQuoteRefreshAhead     = 45 * time.Second
)

func GetVerifiedQuote(nodeID string) ([]byte, error) {
	quote, _, _, err := GetVerifiedQuoteLease(nodeID)
	return quote, err
}

// GetVerifiedQuoteLease returns a quote and lease metadata.
//
// If a valid lease is present it is returned immediately. When the lease is
// close to expiry, a non-blocking refresh is triggered in the background.
func GetVerifiedQuoteLease(nodeID string) ([]byte, time.Time, bool, error) {
	mode := ActiveAttestationSignatureMode()
	now := time.Now()
	leaseTTL := quoteLeaseTTL()
	refreshAhead := quoteRefreshAhead(leaseTTL)
	// If a rekey is in flight or has published a new epoch, serve the fenced
	// quote instead of minting a new one (which would burn an extra XMSS
	// index and could overwrite the freshly published epoch with a stale one).
	if fence, ok := rekeyFenceIndex(nodeID); ok {
		if cached, ok := cachedQuote(nodeID); ok {
			if cachedIdx, err := quoteIndex(cached.Quote); err == nil && cachedIdx >= fence {
				return cached.Quote, cached.ExpiresAt, true, nil
			}
		}
	}
	if mode != AttestationSignatureXMSS {
		cacheMutex.RLock()
		entry, found := quoteCache[nodeID]
		cacheMutex.RUnlock()

		if found && now.Before(entry.ExpiresAt) {
			if entry.ExpiresAt.Sub(now) <= refreshAhead {
				triggerQuoteRefresh(nodeID)
			}
			return entry.Quote, entry.ExpiresAt, true, nil
		}
	}

	quote, expiresAt, err := generateAndCacheQuote(nodeID, mode, leaseTTL)
	if err != nil {
		metrics.ObserveQuote(false)
		return nil, time.Time{}, false, err
	}
	metrics.ObserveQuote(true)
	return quote, expiresAt, false, nil
}

func quoteLeaseTTL() time.Duration {
	raw := strings.TrimSpace(os.Getenv("MOHAWK_TPM_QUOTE_LEASE_TTL"))
	if raw == "" {
		return defaultQuoteLeaseTTL
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil || parsed <= 0 {
		return defaultQuoteLeaseTTL
	}
	return parsed
}

func quoteRefreshAhead(ttl time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv("MOHAWK_TPM_QUOTE_REFRESH_AHEAD"))
	if raw == "" {
		if ttl/6 > defaultQuoteRefreshAhead {
			return ttl / 6
		}
		return defaultQuoteRefreshAhead
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil || parsed <= 0 {
		if ttl/6 > defaultQuoteRefreshAhead {
			return ttl / 6
		}
		return defaultQuoteRefreshAhead
	}
	if parsed >= ttl {
		return ttl / 2
	}
	return parsed
}

func triggerQuoteRefresh(nodeID string) {
	refreshMutex.Lock()
	if refreshInFlight[nodeID] {
		refreshMutex.Unlock()
		return
	}
	refreshInFlight[nodeID] = true
	refreshMutex.Unlock()

	go func() {
		defer func() {
			refreshMutex.Lock()
			delete(refreshInFlight, nodeID)
			refreshMutex.Unlock()
		}()
		_, _, err := generateAndCacheQuote(nodeID, ActiveAttestationSignatureMode(), quoteLeaseTTL())
		if err != nil {
			metrics.ObserveQuote(false)
			return
		}
		metrics.ObserveQuote(true)
	}()
}

func generateAndCacheQuote(nodeID string, mode AttestationSignatureMode, ttl time.Duration) ([]byte, time.Time, error) {
	quoteIssuanceMu.Lock()
	defer quoteIssuanceMu.Unlock()
	attestor, err := getAttestor(nodeID)
	if err != nil {
		return nil, time.Time{}, err
	}

	quote, err := attestor.GenerateQuote()
	if err != nil {
		return nil, time.Time{}, err
	}

	var envelope QuoteEnvelope
	expiresAt := time.Now().Add(ttl)
	if err := json.Unmarshal(quote, &envelope); err == nil && !envelope.ExpiresAt.IsZero() {
		expiresAt = envelope.ExpiresAt
	}

	if mode != AttestationSignatureXMSS {
		cacheMutex.Lock()
		quoteCache[nodeID] = CachedQuote{
			Quote:     quote,
			ExpiresAt: expiresAt,
		}
		cacheMutex.Unlock()
	}
	return quote, expiresAt, nil
}

// reconcileAttestorIndex advances the attestor's next index to the verifier's
// durable high-water mark (stored as last_index+1). Without this, a node-agent
// restarted at index 0 presents a replay of an index the verifier has already
// accepted. The watermark is the cross-process source of truth; the attestor's
// own index file is only a fallback.
func reconcileAttestorIndex(attestor *Attestor) error {
	watermark, ok, err := readWatermark(attestor.nodeID)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	attestor.sigMu.Lock()
	// The durable watermark may be last_index or last_index+1 depending on the
	// writer. Always advance past it so a restarted node cannot present an index
	// the verifier has already accepted. On a clean start (watermark 0) the
	// attestor keeps index 0, so the first quote is index 0 and is accepted.
	next := attestor.sigIndex
	if watermark > 0 {
		if watermark > next {
			next = watermark
		}
		next++
	}
	if next != attestor.sigIndex {
		attestor.sigIndex = next
		if attestor.statePath != "" {
			if saveErr := saveXMSSIndex(attestor.statePath, attestor.sigIndex); saveErr != nil {
				attestor.sigMu.Unlock()
				return fmt.Errorf("persist reconciled XMSS index: %w", saveErr)
			}
		}
	}
	attestor.sigMu.Unlock()
	return nil
}

// GenerateFreshVerifiedQuote mints a new XMSS/RSA quote without consulting the
// quote lease or rekey fence. It is used when a supervisor needs a fresh
// attestation after a rejection, so a rejected/fenced quote is never replayed.
func GenerateFreshVerifiedQuote(nodeID string) ([]byte, time.Time, error) {
	mode := ActiveAttestationSignatureMode()
	attestor, err := getAttestor(nodeID)
	if err != nil {
		return nil, time.Time{}, err
	}
	if err := reconcileAttestorIndex(attestor); err != nil {
		return nil, time.Time{}, err
	}
	quote, err := attestor.GenerateQuote()
	if err != nil {
		return nil, time.Time{}, err
	}
	expiresAt := time.Now().Add(quoteLeaseTTL())
	if mode != AttestationSignatureXMSS {
		cacheMutex.Lock()
		quoteCache[nodeID] = CachedQuote{Quote: quote, ExpiresAt: expiresAt}
		cacheMutex.Unlock()
	}
	return quote, expiresAt, nil
}

func Verify(nodeID string, quote []byte) (err error) {
	backend, backendErr := CurrentAttestationBackend()
	if backendErr != nil {
		metrics.ObserveVerification(false)
		return fmt.Errorf("attestation backend unresolved: %w", backendErr)
	}
	defer func() {
		if err != nil {
			metrics.ObserveVerification(false)
			log.Printf("attestation verification failed node=%s backend=%s reason=%s err=%q", nodeID, backend, attestationFailureReason(err), err)
		}
	}()
	if len(bytes.TrimSpace(quote)) == 0 {
		return fmt.Errorf("%w for node %s", ErrQuoteMissing, nodeID)
	}
	var envelope QuoteEnvelope
	if err := json.Unmarshal(quote, &envelope); err != nil {
		metrics.ObserveVerification(false)
		return fmt.Errorf("invalid attestation payload: %w", err)
	}
	if envelope.NodeID != nodeID {
		metrics.ObserveVerification(false)
		return fmt.Errorf("node mismatch: expected %s, got %s", nodeID, envelope.NodeID)
	}
	if time.Now().After(envelope.ExpiresAt) {
		metrics.ObserveVerification(false)
		return fmt.Errorf("attestation for %s expired", nodeID)
	}

	cert, err := parseCertificate(envelope.CertificatePEM)
	if err != nil {
		metrics.ObserveVerification(false)
		return err
	}

	pool := x509.NewCertPool()
	authority, err := getAuthority()
	if err != nil {
		metrics.ObserveVerification(false)
		return err
	}
	pool.AddCert(authority.cert)

	if _, err := cert.Verify(x509.VerifyOptions{Roots: pool, CurrentTime: time.Now()}); err != nil {
		metrics.ObserveVerification(false)
		return fmt.Errorf("certificate validation failed: %w", err)
	}

	// Bind the chain-validated certificate to the requested node identity before
	// trusting anything else in the quote.
	if err := verifyNodeIdentity(cert, nodeID); err != nil {
		metrics.ObserveVerification(false)
		return err
	}
	if err := verifyEnvelopeCertificateFingerprint(envelope, cert); err != nil {
		metrics.ObserveVerification(false)
		return err
	}

	payload, err := envelope.payloadDigest()
	if err != nil {
		metrics.ObserveVerification(false)
		return err
	}
	mode := ParseAttestationSignatureMode(envelope.SignatureAlgo)
	if envelope.SignatureAlgo == "" {
		mode = AttestationSignatureRSA
	}
	if mode == AttestationSignatureXMSS {
		// Enforce the key ceiling and signed key expiry on the verifier side
		// before trusting the signature envelope.
		if err := checkVerificationLimits(nodeID, envelope); err != nil {
			metrics.ObserveVerification(false)
			return err
		}
	}
	switch mode {
	case AttestationSignatureRSA:
		pub, ok := cert.PublicKey.(*rsa.PublicKey)
		if !ok {
			metrics.ObserveVerification(false)
			return fmt.Errorf("attestor certificate is not RSA")
		}
		if err := rsa.VerifyPSS(pub, crypto.SHA256, payload, envelope.Signature, nil); err != nil {
			metrics.ObserveVerification(false)
			return fmt.Errorf("rsa-pss verification failed: %w", err)
		}
	case AttestationSignatureXMSS:
		if len(envelope.HashSigPublic) == 0 {
			metrics.ObserveVerification(false)
			return fmt.Errorf("xmss verification failed: missing hash_sig_public")
		}
		if envelope.HashSigPubKeyID == "" {
			metrics.ObserveVerification(false)
			return fmt.Errorf("xmss verification failed: missing hash_sig_pubkey_id")
		}
		if got := hashSigPubKeyID(envelope.HashSigPublic); got != envelope.HashSigPubKeyID {
			metrics.ObserveVerification(false)
			return fmt.Errorf("xmss verification failed: hash_sig_public does not match hash_sig_pubkey_id")
		}
		// The XMSS public key is ephemeral per signature index, so the quote is
		// only accepted when this exact key and index were issued and enrolled
		// for nodeID. Trusting HashSigPublic from the quote alone is rejected.
		enrolled, ok := lookupIdentityEnrollment(nodeID, envelope.SignatureIndex)
		if !ok {
			metrics.ObserveVerification(false)
			return fmt.Errorf("xmss verification failed: no enrollment record for node %s signature index %d", nodeID, envelope.SignatureIndex)
		}
		if err := verifyEnrolledIdentity(envelope, enrolled); err != nil {
			metrics.ObserveVerification(false)
			return err
		}
		if err := verifyStatefulHashSignature(payload, envelope.Signature, envelope.HashSigPublic); err != nil {
			metrics.ObserveVerification(false)
			return fmt.Errorf("xmss verification failed: %w", err)
		}
		xmssSeenMutex.Lock()
		last, seen := xmssSeenIndex[nodeID]
		xmssSeenMutex.Unlock()
		watermark, watermarkSet, err := readWatermark(nodeID)
		if err != nil {
			metrics.ObserveVerification(false)
			return fmt.Errorf("attestation: read replay watermark: %w", err)
		}
		// The durable watermark stores last_index+1, so 0 means "nothing
		// verified"; an absent in-memory entry must not be treated as index 0.
		effectiveLast := uint64(0)
		if seen {
			effectiveLast = last
		}
		if watermarkSet && watermark > effectiveLast+1 {
			effectiveLast = watermark - 1
		}
		if os.Getenv("MOHAWK_ATTESTATION_IDEMPOTENT_QUOTES") == "true" {
			quoteSum := sha256.Sum256(quote)
			quoteHex := hex.EncodeToString(quoteSum[:])
			xmssSeenMutex.Lock()
			lastQuote, quoteSeen := xmssSeenQuotes[nodeID]
			xmssSeenMutex.Unlock()
			if quoteSeen && lastQuote == quoteHex {
				metrics.ObserveVerification(true)
				return nil
			}
			xmssSeenQuotes[nodeID] = quoteHex
		}
		replay := (seen && envelope.SignatureIndex <= last) ||
			(watermarkSet && envelope.SignatureIndex+1 <= watermark)
		if replay {
			// A rekey publishes a new epoch while the previous one remains
			// verifiable for the overlap window. Accept an older index only
			// when it was issued before the rekey and is still inside that
			// window; otherwise it is a replay and is rejected.
			if allowed, reason := overlapAllows(nodeID, envelope, time.Now()); allowed {
				log.Printf("attestation overlap accepted node=%s old_index=%d new_epoch_index=%d reason=%s",
					nodeID, envelope.SignatureIndex, effectiveLast, reason)
			} else {
				metrics.ObserveVerification(false)
				return fmt.Errorf("%w: node=%s replay index %d <= %d (%s)", ErrQuoteReplay, nodeID, envelope.SignatureIndex, effectiveLast, reason)
			}
		}
		xmssSeenMutex.Lock()
		if os.Getenv("MOHAWK_ATTESTATION_IDEMPOTENT_QUOTES") == "true" {
			quoteSum := sha256.Sum256(quote)
			xmssSeenQuotes[nodeID] = hex.EncodeToString(quoteSum[:])
		}
		if current, ok := xmssSeenIndex[nodeID]; !ok || envelope.SignatureIndex > current {
			// Always record the index, including 0: a missing entry must not
			// make the first quote look replay-free.
			xmssSeenIndex[nodeID] = envelope.SignatureIndex
		}
		xmssSeenMutex.Unlock()
		if err := advanceWatermark(nodeID, envelope.SignatureIndex); err != nil {
			metrics.ObserveVerification(false)
			return fmt.Errorf("attestation: persist replay watermark: %w", err)
		}
	default:
		metrics.ObserveVerification(false)
		return fmt.Errorf("unsupported signature mode %q", envelope.SignatureAlgo)
	}

	metrics.ObserveVerification(true)
	return nil
}

func GenerateTPMQuote() ([]byte, error) {
	return GetVerifiedQuote("default-node")
}

func VerifyByzantineResilience(totalNodes int, maliciousNodes int) (bool, error) {
	if totalNodes <= 0 {
		return false, fmt.Errorf("total nodes must be positive")
	}
	if maliciousNodes < 0 || maliciousNodes > totalNodes {
		return false, fmt.Errorf("malicious node count out of range")
	}

	maxByzantine := hva.MaximumByzantineNodes(totalNodes)
	if maliciousNodes > maxByzantine {
		return false, fmt.Errorf(
			"security threshold violated: Theorem 1 allows at most %d Byzantine nodes out of %d at the 55.5%% honest boundary",
			maxByzantine,
			totalNodes,
		)
	}
	return true, nil
}

func CalculateGlobalTolerance(fTiers []int) int {
	total := 0
	for _, f := range fTiers {
		total += f
	}
	return total
}

func ServerTLSConfig(nodeID string) (*tls.Config, error) {
	attestor, err := getAttestor(nodeID)
	if err != nil {
		return nil, err
	}
	authority, err := getAuthority()
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	pool.AddCert(authority.cert)
	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    pool,
		Certificates: []tls.Certificate{attestor.tlsCert},
	}, nil
}

func ClientTLSConfig(nodeID string, serverName string) (*tls.Config, error) {
	attestor, err := getAttestor(nodeID)
	if err != nil {
		return nil, err
	}
	authority, err := getAuthority()
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	pool.AddCert(authority.cert)
	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		RootCAs:      pool,
		ServerName:   serverName,
		Certificates: []tls.Certificate{attestor.tlsCert},
	}, nil
}

func getAttestor(nodeID string) (*Attestor, error) {
	attestorMutex.Lock()
	defer attestorMutex.Unlock()

	leafCertPath := strings.TrimSpace(os.Getenv("MOHAWK_TPM_CERT_FILE"))
	leafKeyPath := strings.TrimSpace(os.Getenv("MOHAWK_TPM_KEY_FILE"))
	if (leafCertPath == "") != (leafKeyPath == "") {
		return nil, fmt.Errorf("MOHAWK_TPM_CERT_FILE and MOHAWK_TPM_KEY_FILE must be set together")
	}

	authority, err := getAuthority()
	if err != nil {
		return nil, err
	}
	if attestor, ok := attestors[nodeID]; ok && attestor.authority == authority && attestor.certPath == leafCertPath && attestor.keyPath == leafKeyPath {
		return attestor, nil
	}
	var attestor *Attestor
	if leafCertPath != "" {
		attestor, err = newAttestorFromFiles(nodeID, authority, leafCertPath, leafKeyPath)
	} else {
		attestor, err = newAttestor(nodeID, authority)
	}
	if err != nil {
		return nil, err
	}
	attestors[nodeID] = attestor
	return attestor, nil
}

func getAuthority() (*Authority, error) {
	authorityMutex.Lock()
	defer authorityMutex.Unlock()
	if err := enforceProductionHardwareTPMBuild(); err != nil {
		return nil, err
	}

	externalCertPath := strings.TrimSpace(os.Getenv("MOHAWK_TPM_CA_CERT_FILE"))
	externalKeyPath := strings.TrimSpace(os.Getenv("MOHAWK_TPM_CA_KEY_FILE"))
	if externalCertPath != "" {
		var (
			authority *Authority
			err       error
		)
		if externalKeyPath != "" {
			authority, err = loadAuthorityFromFiles(externalCertPath, externalKeyPath)
			if err != nil {
				if !allowAuthorityFallback(externalCertPath, externalKeyPath, err) {
					return nil, err
				}
			} else {
				if defaultAuthority == nil || defaultAuthority.cert == nil || !defaultAuthority.cert.Equal(authority.cert) {
					defaultAuthority = authority
					defaultAuthorityE = nil
					cacheMutex.Lock()
					quoteCache = make(map[string]CachedQuote)
					cacheMutex.Unlock()
				}
				return defaultAuthority, nil
			}
		} else {
			authority, err = loadAuthorityCertFromFile(externalCertPath)
			if err != nil {
				if !allowAuthorityFallback(externalCertPath, externalKeyPath, err) {
					return nil, err
				}
			} else {
				if defaultAuthority == nil || defaultAuthority.cert == nil || !defaultAuthority.cert.Equal(authority.cert) {
					defaultAuthority = authority
					defaultAuthorityE = nil
					cacheMutex.Lock()
					quoteCache = make(map[string]CachedQuote)
					cacheMutex.Unlock()
				}
				return defaultAuthority, nil
			}
		}
	}

	if requireHardwareTPMProduction() {
		return nil, fmt.Errorf("software TPM fallback is disabled for this production target; configure MOHAWK_TPM_CA_CERT_FILE and MOHAWK_TPM_CA_KEY_FILE")
	}

	if defaultAuthority != nil && defaultAuthorityE == nil && !authorityNeedsRotation(defaultAuthority.cert) {
		return defaultAuthority, nil
	}
	defaultAuthority, defaultAuthorityE = newAuthority("Sovereign-Mohawk TPM Root")
	if defaultAuthorityE == nil {
		cacheMutex.Lock()
		quoteCache = make(map[string]CachedQuote)
		cacheMutex.Unlock()
	}
	return defaultAuthority, defaultAuthorityE
}

func enforceProductionHardwareTPMBuild() error {
	if !requireHardwareTPMProduction() {
		return nil
	}
	if hasHardwareTPMBuild() {
		return nil
	}
	return fmt.Errorf("production TPM attestation requires linux,has_tpm build tags; software/fake TPM fallback is disabled")
}

func loadAuthorityFromFiles(certPath string, keyPath string) (*Authority, error) {
	certPath, err := sanitizePathInput(certPath)
	if err != nil {
		return nil, fmt.Errorf("invalid tpm ca cert path: %w", err)
	}
	keyPath, err = sanitizePathInput(keyPath)
	if err != nil {
		return nil, fmt.Errorf("invalid tpm ca key path: %w", err)
	}
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, fmt.Errorf("read tpm ca cert %q: %w", certPath, err)
	}
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("read tpm ca key %q: %w", keyPath, err)
	}

	certBlock, _ := pem.Decode(certPEM)
	if certBlock == nil {
		return nil, fmt.Errorf("decode tpm ca cert pem %q", certPath)
	}
	cert, err := x509.ParseCertificate(certBlock.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse tpm ca cert %q: %w", certPath, err)
	}

	keyBlock, _ := pem.Decode(keyPEM)
	if keyBlock == nil {
		return nil, fmt.Errorf("decode tpm ca key pem %q", keyPath)
	}
	parsedKey, err := x509.ParsePKCS1PrivateKey(keyBlock.Bytes)
	if err != nil {
		parsedAny, errAny := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
		if errAny != nil {
			return nil, fmt.Errorf("parse tpm ca key %q: %v / %v", keyPath, err, errAny)
		}
		rsaKey, ok := parsedAny.(*rsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("tpm ca key %q is not RSA", keyPath)
		}
		parsedKey = rsaKey
	}

	if !cert.IsCA {
		return nil, fmt.Errorf("tpm ca cert %q is not a CA certificate", certPath)
	}

	return &Authority{cert: cert, key: parsedKey}, nil
}

func loadAuthorityCertFromFile(certPath string) (*Authority, error) {
	certPath, err := sanitizePathInput(certPath)
	if err != nil {
		return nil, fmt.Errorf("invalid tpm ca cert path: %w", err)
	}
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, fmt.Errorf("read tpm ca cert %q: %w", certPath, err)
	}
	certBlock, _ := pem.Decode(certPEM)
	if certBlock == nil {
		return nil, fmt.Errorf("decode tpm ca cert pem %q", certPath)
	}
	cert, err := x509.ParseCertificate(certBlock.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse tpm ca cert %q: %w", certPath, err)
	}
	if !cert.IsCA {
		return nil, fmt.Errorf("tpm ca cert %q is not a CA certificate", certPath)
	}
	return &Authority{cert: cert, key: nil}, nil
}

func allowAuthorityFallback(certPath string, keyPath string, loadErr error) bool {
	if requireHardwareTPMProduction() {
		return false
	}
	if os.IsNotExist(loadErr) {
		return true
	}
	if strings.TrimSpace(certPath) != "" && pathStatMissingOrDir(certPath) {
		return true
	}
	if strings.TrimSpace(keyPath) != "" && pathStatMissingOrDir(keyPath) {
		return true
	}
	return false
}

func pathStatMissingOrDir(path string) bool {
	path, err := sanitizePathInput(path)
	if err != nil {
		return true
	}
	info, err := os.Stat(path)
	if err != nil {
		return os.IsNotExist(err)
	}
	return info.IsDir()
}

func authorityNeedsRotation(cert *x509.Certificate) bool {
	if cert == nil {
		return true
	}
	return time.Now().After(cert.NotAfter.Add(-rotateBeforeDuration()))
}

func authorityTTL() time.Duration {
	raw := strings.TrimSpace(os.Getenv("MOHAWK_TPM_CA_TTL"))
	if raw == "" {
		return defaultAuthorityTTL
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil || parsed <= 0 {
		return defaultAuthorityTTL
	}
	return parsed
}

func rotateBeforeDuration() time.Duration {
	raw := strings.TrimSpace(os.Getenv("MOHAWK_TPM_CA_ROTATE_BEFORE"))
	if raw == "" {
		return defaultAuthorityRotateBefore
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil || parsed <= 0 {
		return defaultAuthorityRotateBefore
	}
	return parsed
}

func newAuthority(commonName string) (*Authority, error) {
	key, err := rsa.GenerateKey(rand.Reader, 3072)
	if err != nil {
		return nil, err
	}

	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject: pkix.Name{
			CommonName:   commonName,
			Organization: []string{"Sovereign-Mohawk"},
		},
		NotBefore:             time.Now().Add(-1 * time.Minute),
		NotAfter:              time.Now().Add(authorityTTL()),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	return &Authority{cert: cert, key: key}, nil
}

func newAttestor(nodeID string, authority *Authority) (*Attestor, error) {
	if authority == nil || authority.cert == nil {
		return nil, fmt.Errorf("authority is not configured")
	}
	if authority.key == nil {
		return nil, fmt.Errorf("authority signing key is required to mint node certs; configure MOHAWK_TPM_CERT_FILE and MOHAWK_TPM_KEY_FILE for this node")
	}
	key, err := rsa.GenerateKey(rand.Reader, 3072)
	if err != nil {
		return nil, err
	}

	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject: pkix.Name{
			CommonName:   nodeID,
			Organization: []string{"Sovereign-Mohawk Nodes"},
		},
		DNSNames:    []string{nodeID},
		NotBefore:   time.Now().Add(-1 * time.Minute),
		NotAfter:    time.Now().Add(12 * time.Hour),
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, authority.cert, &key.PublicKey, authority.key)
	if err != nil {
		return nil, err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	tlsCert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte("pcr:sha256:boot=measured;runtime=verified;node=" + nodeID))
	var hashSeed [32]byte
	hashSeed, hashKeyID, err := loadHashSeed(nodeID)
	if err != nil {
		return nil, err
	}
	mode := ActiveAttestationSignatureMode()
	if mode == "" {
		return nil, fmt.Errorf("unsupported MOHAWK_TPM_IDENTITY_SIG_MODE %q", os.Getenv("MOHAWK_TPM_IDENTITY_SIG_MODE"))
	}
	statePath := xmssStateFilePath(nodeID)
	nextIndex, err := loadXMSSIndex(statePath)
	if err != nil {
		return nil, err
	}

	return &Attestor{
		nodeID:    nodeID,
		authority: authority,
		certPath:  "",
		keyPath:   "",
		tlsCert:   tlsCert,
		leafCert:  leaf,
		key:       key,
		pcrDigest: digest[:],
		sigMode:   mode,
		hashSeed:  hashSeed,
		hashKeyID: hashKeyID,
		statePath: statePath,
		sigIndex:  nextIndex,
	}, nil
}

func newAttestorFromFiles(nodeID string, authority *Authority, certPath string, keyPath string) (*Attestor, error) {
	if authority == nil || authority.cert == nil {
		return nil, fmt.Errorf("authority is not configured")
	}
	certPath, err := sanitizePathInput(certPath)
	if err != nil {
		return nil, fmt.Errorf("invalid tpm cert path: %w", err)
	}
	keyPath, err = sanitizePathInput(keyPath)
	if err != nil {
		return nil, fmt.Errorf("invalid tpm key path: %w", err)
	}
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, fmt.Errorf("read tpm cert %q: %w", certPath, err)
	}
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("read tpm key %q: %w", keyPath, err)
	}
	tlsCert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, fmt.Errorf("parse node tls keypair: %w", err)
	}
	if len(tlsCert.Certificate) == 0 {
		return nil, fmt.Errorf("node tls keypair has no certificate")
	}
	leaf, err := x509.ParseCertificate(tlsCert.Certificate[0])
	if err != nil {
		return nil, fmt.Errorf("parse node tls certificate: %w", err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(authority.cert)
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: pool, CurrentTime: time.Now()}); err != nil {
		return nil, fmt.Errorf("node tls certificate is not signed by configured TPM CA: %w", err)
	}

	var rsaKey *rsa.PrivateKey
	if parsed, ok := tlsCert.PrivateKey.(*rsa.PrivateKey); ok {
		rsaKey = parsed
	}
	mode := ActiveAttestationSignatureMode()
	if mode == "" {
		return nil, fmt.Errorf("unsupported MOHAWK_TPM_IDENTITY_SIG_MODE %q", os.Getenv("MOHAWK_TPM_IDENTITY_SIG_MODE"))
	}
	if mode == AttestationSignatureRSA && rsaKey == nil {
		return nil, fmt.Errorf("rsa attestation mode requires an RSA node key")
	}
	digest := sha256.Sum256([]byte("pcr:sha256:boot=measured;runtime=verified;node=" + nodeID))
	hashSeed, hashKeyID, err := loadHashSeed(nodeID)
	if err != nil {
		return nil, err
	}

	statePath := xmssStateFilePath(nodeID)
	nextIndex, err := loadXMSSIndex(statePath)
	if err != nil {
		return nil, err
	}

	return &Attestor{
		nodeID:    nodeID,
		authority: authority,
		certPath:  certPath,
		keyPath:   keyPath,
		tlsCert:   tlsCert,
		leafCert:  leaf,
		key:       rsaKey,
		pcrDigest: digest[:],
		sigMode:   mode,
		hashSeed:  hashSeed,
		hashKeyID: hashKeyID,
		statePath: statePath,
		sigIndex:  nextIndex,
	}, nil
}

// xmssStateFilePath returns the on-disk location of the node's next XMSS
// signature index, or "" when MOHAWK_TPM_XMSS_STATE_DIR is unset (in-memory
// counter, i.e. the pre-fix behaviour).
func xmssStateFilePath(nodeID string) string {
	dir := strings.TrimSpace(os.Getenv("MOHAWK_TPM_XMSS_STATE_DIR"))
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, hex.EncodeToString([]byte(nodeID))+".xmss-index")
}

// loadXMSSIndex reads the persisted next index; a missing file means 0.
func loadXMSSIndex(path string) (uint64, error) {
	if path == "" {
		return 0, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	next, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse xmss index file %q: %w", path, err)
	}
	return next, nil
}

// saveXMSSIndex atomically persists the next index so a restarted agent never
// reuses a one-time-signature index (which the verifier rejects as a replay).
func saveXMSSIndex(path string, next uint64) error {
	if path == "" {
		return nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".xmss-index-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		if tmpName != "" {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.WriteString(strconv.FormatUint(next, 10)); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	tmpName = ""
	return nil
}

func (a *Attestor) GenerateQuote() ([]byte, error) {
	envelope := QuoteEnvelope{
		NodeID:          a.nodeID,
		PCRDigest:       append([]byte(nil), a.pcrDigest...),
		IssuedAt:        time.Now().UTC(),
		ExpiresAt:       time.Now().Add(5 * time.Minute).UTC(),
		SignatureAlgo:   string(a.sigMode),
		HashSigKeyID:    a.hashKeyID,
		CertFingerprint: certFingerprint(a.leafCert),
		CertificatePEM:  pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: a.leafCert.Raw}),
	}
	var signature []byte
	var err error
	// issuedIndex/nextIndex are tracked outside the switch so the enrollment
	// rollback below can restore the exact pre-issuance counter (restoring the
	// consumed index would reuse it).
	var issuedIndex uint64
	var nextIndex uint64
	switch a.sigMode {
	case AttestationSignatureRSA:
		if a.key == nil {
			return nil, fmt.Errorf("rsa attestation mode requires rsa node key")
		}
		digest, digestErr := envelope.payloadDigest()
		if digestErr != nil {
			return nil, digestErr
		}
		signature, err = rsa.SignPSS(rand.Reader, a.key, crypto.SHA256, digest, nil)
		if err != nil {
			return nil, err
		}
	case AttestationSignatureXMSS:
		// Fail closed before consuming an index: an exhausted or expired
		// hash-sig key must never produce a quotable signature.
		meta, err := checkIssuanceLimits(a.nodeID, a.sigIndex)
		if err != nil {
			return nil, err
		}
		envelope.KeyExpiresAt = meta.ExpiresAt
		nextIndex = a.sigIndex
		a.sigMu.Lock()
		index := a.sigIndex
		issuedIndex = index
		a.sigIndex++
		if err := saveXMSSIndex(a.statePath, a.sigIndex); err != nil {
			// Roll back so a failed persist can never lead to a reused index.
			a.sigIndex = index
			a.sigMu.Unlock()
			return nil, fmt.Errorf("persist xmss signature index: %w", err)
		}
		a.sigMu.Unlock()
		envelope.SignatureIndex = index

		// Fix the per-index public key before computing the digest so its
		// identifier is covered by the signature. The public key depends only
		// on (seed, index), not on the digest, so it can be derived first.
		publicKey := buildHashSigPublicKey(a.hashSeed, index)
		envelope.HashSigPublic = publicKey
		envelope.HashSigPubKeyID = hashSigPubKeyID(publicKey)

		digest, digestErr := envelope.payloadDigest()
		if digestErr != nil {
			return nil, digestErr
		}
		signature, err = signStatefulHashDigestWithPublicKey(a.hashSeed, index, digest, publicKey)
		if err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unsupported attestation signature mode %q", a.sigMode)
	}
	envelope.Signature = signature
	if a.sigMode == AttestationSignatureXMSS {
		// Refuse to issue a quote that cannot be bound to a recorded identity:
		// verification is fail-closed without an enrollment record.
		if err := enrollIdentity(envelope, a.leafCert); err != nil {
			// Roll back the consumed index and the enrollment so a failed
			// issuance cannot leave a reusable index or an unverifiable quote.
			a.sigMu.Lock()
			a.sigIndex = nextIndex
			if a.statePath != "" {
				_ = saveXMSSIndex(a.statePath, nextIndex)
			}
			a.sigMu.Unlock()
			removeIdentityEnrollment(a.nodeID, issuedIndex)
			return nil, fmt.Errorf("enroll xmss identity: %w", err)
		}
	}
	return json.Marshal(envelope)
}

const (
	hashSignatureBits      = 256
	hashSignatureWordBytes = 32
)

// buildHashSigPublicKey derives the per-index XMSS public key from (seed, index).
// It depends only on the seed and index, not on the signed digest, so the
// caller can fix it in the envelope before computing the payload digest.
func buildHashSigPublicKey(seed [32]byte, index uint64) []byte {
	publicKey := make([]byte, 0, hashSignatureBits*2*hashSignatureWordBytes)
	for bit := 0; bit < hashSignatureBits; bit++ {
		zeroSecret := deriveHashSignatureSecret(seed, index, bit, 0)
		oneSecret := deriveHashSignatureSecret(seed, index, bit, 1)
		zeroPub := sha256.Sum256(zeroSecret[:])
		onePub := sha256.Sum256(oneSecret[:])
		publicKey = append(publicKey, zeroPub[:]...)
		publicKey = append(publicKey, onePub[:]...)
	}
	return publicKey
}

// signStatefulHashDigestWithPublicKey signs digest with the one-time key
// identified by index and the already-derived publicKey.
func signStatefulHashDigestWithPublicKey(seed [32]byte, index uint64, digest []byte, publicKey []byte) ([]byte, error) {
	expectedPubLen := hashSignatureBits * 2 * hashSignatureWordBytes
	if len(publicKey) != expectedPubLen {
		return nil, fmt.Errorf("public key length %d != %d", len(publicKey), expectedPubLen)
	}
	signature := make([]byte, 0, hashSignatureBits*hashSignatureWordBytes)
	for bit := 0; bit < hashSignatureBits; bit++ {
		zeroSecret := deriveHashSignatureSecret(seed, index, bit, 0)
		oneSecret := deriveHashSignatureSecret(seed, index, bit, 1)
		selected := zeroSecret
		if digestBit(digest, bit) == 1 {
			selected = oneSecret
		}
		signature = append(signature, selected[:]...)
	}
	return signature, nil
}

func signStatefulHashDigest(seed [32]byte, index uint64, digest []byte) ([]byte, []byte) {
	publicKey := buildHashSigPublicKey(seed, index)
	signature, _ := signStatefulHashDigestWithPublicKey(seed, index, digest, publicKey)
	return signature, publicKey
}

func verifyStatefulHashSignature(digest []byte, signature []byte, publicKey []byte) error {
	expectedSigLen := hashSignatureBits * hashSignatureWordBytes
	expectedPubLen := hashSignatureBits * 2 * hashSignatureWordBytes
	if len(signature) != expectedSigLen {
		return fmt.Errorf("signature length %d != %d", len(signature), expectedSigLen)
	}
	if len(publicKey) != expectedPubLen {
		return fmt.Errorf("public key length %d != %d", len(publicKey), expectedPubLen)
	}
	for bit := 0; bit < hashSignatureBits; bit++ {
		sigStart := bit * hashSignatureWordBytes
		sigEnd := sigStart + hashSignatureWordBytes
		hashed := sha256.Sum256(signature[sigStart:sigEnd])

		pubBase := bit * 2 * hashSignatureWordBytes
		if digestBit(digest, bit) == 0 {
			if !equalFixed32(publicKey[pubBase:pubBase+hashSignatureWordBytes], hashed[:]) {
				return fmt.Errorf("signature mismatch at bit %d", bit)
			}
		} else {
			oneStart := pubBase + hashSignatureWordBytes
			if !equalFixed32(publicKey[oneStart:oneStart+hashSignatureWordBytes], hashed[:]) {
				return fmt.Errorf("signature mismatch at bit %d", bit)
			}
		}
	}
	return nil
}

func deriveHashSignatureSecret(seed [32]byte, index uint64, bit int, choice byte) [32]byte {
	buf := make([]byte, 0, 32+8+2+1)
	buf = append(buf, seed[:]...)
	var indexBuf [8]byte
	binary.BigEndian.PutUint64(indexBuf[:], index)
	buf = append(buf, indexBuf[:]...)
	buf = append(buf, byte((bit>>8)&0xff), byte(bit&0xff), choice)
	return sha256.Sum256(buf)
}

func digestBit(digest []byte, bit int) byte {
	byteIdx := bit / 8
	bitIdx := uint(7 - (bit % 8))
	if (digest[byteIdx]>>bitIdx)&1 == 1 {
		return 1
	}
	return 0
}

func equalFixed32(a []byte, b []byte) bool {
	if len(a) != hashSignatureWordBytes || len(b) != hashSignatureWordBytes {
		return false
	}
	var diff byte
	for i := 0; i < hashSignatureWordBytes; i++ {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}

func (q QuoteEnvelope) payloadDigest() ([]byte, error) {
	payload := struct {
		NodeID        string    `json:"node_id"`
		PCRDigest     []byte    `json:"pcr_digest"`
		IssuedAt      time.Time `json:"issued_at"`
		ExpiresAt     time.Time `json:"expires_at"`
		SignatureAlgo string    `json:"signature_algo,omitempty"`
		HashSigKeyID  string    `json:"hash_sig_key_id,omitempty"`
		// CertFingerprint and HashSigPubKeyID are bound into the signed payload
		// so the certificate and the XMSS public key cannot be swapped after
		// signing.
		CertFingerprint string    `json:"cert_fingerprint"`
		HashSigPubKeyID string    `json:"hash_sig_pubkey_id,omitempty"`
		SignatureIndex  uint64    `json:"signature_index,omitempty"`
		KeyExpiresAt    time.Time `json:"key_expires_at,omitempty"`
	}{
		NodeID:          q.NodeID,
		PCRDigest:       q.PCRDigest,
		IssuedAt:        q.IssuedAt,
		ExpiresAt:       q.ExpiresAt,
		SignatureAlgo:   q.SignatureAlgo,
		HashSigKeyID:    q.HashSigKeyID,
		CertFingerprint: q.CertFingerprint,
		HashSigPubKeyID: q.HashSigPubKeyID,
		SignatureIndex:  q.SignatureIndex,
		KeyExpiresAt:    q.KeyExpiresAt,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(encoded)
	return digest[:], nil
}

func parseCertificate(pemBytes []byte) (*x509.Certificate, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, fmt.Errorf("certificate is not valid PEM")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("invalid certificate: %w", err)
	}
	return cert, nil
}

func loadHashSeed(nodeID string) ([32]byte, string, error) {
	seedHex := strings.TrimSpace(os.Getenv("MOHAWK_TPM_HASHSIG_SEED_HEX"))
	seedFile := strings.TrimSpace(os.Getenv("MOHAWK_TPM_HASHSIG_SEED_FILE"))
	requireSeeded := strings.EqualFold(strings.TrimSpace(os.Getenv("MOHAWK_TPM_HASHSIG_REQUIRE_SEEDED")), "true")

	var seed [32]byte
	var raw []byte
	var err error
	source := ""

	if seedHex != "" {
		raw, err = hex.DecodeString(strings.TrimPrefix(seedHex, "0x"))
		if err != nil {
			return seed, "", fmt.Errorf("decode MOHAWK_TPM_HASHSIG_SEED_HEX: %w", err)
		}
		source = "env-hex"
	} else if seedFile != "" {
		seedFile, err = sanitizePathInput(seedFile)
		if err != nil {
			return seed, "", fmt.Errorf("invalid MOHAWK_TPM_HASHSIG_SEED_FILE: %w", err)
		}
		content, readErr := os.ReadFile(seedFile)
		if readErr != nil {
			return seed, "", fmt.Errorf("read MOHAWK_TPM_HASHSIG_SEED_FILE: %w", readErr)
		}
		trimmed := strings.TrimSpace(string(content))
		raw, err = hex.DecodeString(strings.TrimPrefix(trimmed, "0x"))
		if err != nil {
			return seed, "", fmt.Errorf("decode hash-sig seed file %q as hex: %w", seedFile, err)
		}
		source = "seed-file"
	} else {
		if requireSeeded {
			return seed, "", fmt.Errorf("hash-signature seed is required but no seed source is configured")
		}
		raw = make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			return seed, "", err
		}
		source = "ephemeral-random"
	}

	if len(raw) != 32 {
		return seed, "", fmt.Errorf("hash-signature seed must be exactly 32 bytes, got %d", len(raw))
	}
	copy(seed[:], raw)
	idDigest := sha256.Sum256([]byte(nodeID + ":" + source + ":" + hex.EncodeToString(seed[:])))
	return seed, hex.EncodeToString(idDigest[:8]), nil
}

func sanitizePathInput(raw string) (string, error) {
	path := strings.TrimSpace(raw)
	if path == "" {
		return "", fmt.Errorf("path is empty")
	}
	if strings.Contains(path, "\x00") {
		return "", fmt.Errorf("path contains NUL byte")
	}
	for _, part := range strings.Split(path, string(filepath.Separator)) {
		if part == ".." {
			return "", fmt.Errorf("path traversal segment is not allowed")
		}
	}
	cleaned := filepath.Clean(path)
	if cleaned == "." || cleaned == ".." {
		return "", fmt.Errorf("path does not resolve to a file")
	}
	return cleaned, nil
}
