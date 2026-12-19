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
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/cloudflare/circl/kem/mlkem/mlkem768"
)

// Sizes for the X25519 + ML-KEM-768 hybrid.
//
//   - X25519 public key: 32 bytes
//   - ML-KEM-768 public key: 1184 bytes
//   - hybrid public key: 1216 bytes (matches KEXModeHybridX25519MLKEM768)
//   - ML-KEM-768 encapsulation ciphertext: 1088 bytes
//
// The hybrid public key is the concatenation x25519_pk || mlkem_pk.
const (
	hybridX25519PublicKeySize = 32
	hybridMLKEMPublicKeySize  = mlkem768.PublicKeySize  // 1184
	hybridMLKEMCiphertextSize = mlkem768.CiphertextSize // 1088
	hybridPublicKeySize       = hybridX25519PublicKeySize + hybridMLKEMPublicKeySize
	hybridCiphertextSize      = hybridMLKEMCiphertextSize
	hybridSharedSecretSize    = mlkem768.SharedKeySize // 32
)

// ErrClassicalDowngradeDenied is returned when a peer or configuration asks
// for the classical-only X25519 mode without the explicit, non-default opt-in
// (build tag mohawk_classical_kex plus MOHAWK_ALLOW_CLASSICAL_KEX=1).
var ErrClassicalDowngradeDenied = errors.New("network: classical-only KEX downgrade denied")

// ErrGradientProtocolUpgradeRequired is returned when a peer sends a pre-v2
// plaintext gradient envelope. Accepting it would silently downgrade the
// gradient channel to unauthenticated cleartext, so it is rejected instead.
var ErrGradientProtocolUpgradeRequired = errors.New("network: gradient v1 plaintext envelope rejected; upgrade to /mohawk/gradient/2.0.0")

// ErrGradientHandshakeFailed is returned when the KEX handshake cannot be
// completed or the derived keys do not authenticate.
var ErrGradientHandshakeFailed = errors.New("network: gradient KEX handshake failed")

// kexKeypair is an ephemeral X25519 key optionally paired with an ML-KEM-768
// key. The classical mode carries only the X25519 half.
type kexKeypair struct {
	hybrid bool
	x25519 *ecdh.PrivateKey
	kemPub *mlkem768.PublicKey
	kem    *mlkem768.PrivateKey
}

// generateKEXKeypair generates a fresh ephemeral keypair for mode. Hybrid
// generates real ML-KEM-768 and X25519 keys; there is no random stand-in and
// no fallback to a key of the right length.
func generateKEXKeypair(mode KEXMode) (*kexKeypair, error) {
	switch mode {
	case KEXModeHybridX25519MLKEM768:
		kemPub, kemPriv, err := mlkem768.GenerateKeyPair(nil)
		if err != nil {
			return nil, fmt.Errorf("generate ml-kem-768 keypair: %w", err)
		}
		_, x25519Priv, err := generateX25519Keypair()
		if err != nil {
			return nil, err
		}
		return &kexKeypair{hybrid: true, x25519: x25519Priv, kemPub: kemPub, kem: kemPriv}, nil
	case KEXModeX25519:
		_, x25519Priv, err := generateX25519Keypair()
		if err != nil {
			return nil, err
		}
		return &kexKeypair{hybrid: false, x25519: x25519Priv}, nil
	default:
		return nil, fmt.Errorf("network: unsupported KEX mode %q", mode)
	}
}

// generateX25519Keypair returns a fresh X25519 keypair.
func generateX25519Keypair() (*ecdh.PublicKey, *ecdh.PrivateKey, error) {
	priv, err := ecdh.X25519().GenerateKey(nil)
	if err != nil {
		return nil, nil, fmt.Errorf("generate x25519 keypair: %w", err)
	}
	return priv.PublicKey(), priv, nil
}

// publicKey returns the wire-format public key: 1216 bytes for hybrid
// (x25519_pk || mlkem_pk) and 32 bytes for classical X25519.
func (k *kexKeypair) publicKey() []byte {
	if k.hybrid {
		out := make([]byte, 0, hybridPublicKeySize)
		out = append(out, k.x25519.PublicKey().Bytes()...)
		mlkemPK := make([]byte, hybridMLKEMPublicKeySize)
		k.kemPub.Pack(mlkemPK)
		out = append(out, mlkemPK...)
		return out
	}
	return k.x25519.PublicKey().Bytes()
}

// publicKeySize reports the wire size of publicKey.
func (k *kexKeypair) publicKeySize() int { return len(k.publicKey()) }

// encapsulate performs the client half of the key agreement: ML-KEM-768
// encapsulation to the peer's public key plus the X25519 DH with the peer's
// public key. For classical mode there is no encapsulation ciphertext.
func (k *kexKeypair) encapsulate(peerPK []byte) (ct []byte, x25519SS, mlkemSS []byte, err error) {
	peerX25519, err := parseX25519PublicKey(peerPK[:hybridX25519PublicKeySize])
	if err != nil {
		return nil, nil, nil, err
	}
	x25519SS, err = k.x25519.ECDH(peerX25519)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("network: x25519 key agreement: %w", err)
	}
	if !k.hybrid {
		return nil, x25519SS, nil, nil
	}
	if len(peerPK) != hybridPublicKeySize {
		return nil, nil, nil, fmt.Errorf("network: hybrid peer public key is %d bytes, want %d", len(peerPK), hybridPublicKeySize)
	}
	peerMLKEM := new(mlkem768.PublicKey)
	if err := peerMLKEM.Unpack(peerPK[hybridX25519PublicKeySize:]); err != nil {
		return nil, nil, nil, fmt.Errorf("network: unpack ml-kem-768 peer public key: %w", err)
	}
	ct = make([]byte, hybridCiphertextSize)
	mlkemSS = make([]byte, hybridSharedSecretSize)
	peerMLKEM.EncapsulateTo(ct, mlkemSS, nil)
	return ct, x25519SS, mlkemSS, nil
}

// decapsulate performs the server half of the key agreement: ML-KEM-768
// decapsulation of the peer's ciphertext with our private key plus the X25519
// DH with the peer's public key.
func (k *kexKeypair) decapsulate(peerPK, ct []byte) (x25519SS, mlkemSS []byte, err error) {
	peerX25519, err := parseX25519PublicKey(peerPK[:hybridX25519PublicKeySize])
	if err != nil {
		return nil, nil, err
	}
	x25519SS, err = k.x25519.ECDH(peerX25519)
	if err != nil {
		return nil, nil, fmt.Errorf("network: x25519 key agreement: %w", err)
	}
	if !k.hybrid {
		if len(ct) != 0 {
			return nil, nil, fmt.Errorf("network: classical KEX unexpectedly carried an encapsulation ciphertext")
		}
		return x25519SS, nil, nil
	}
	if len(peerPK) != hybridPublicKeySize {
		return nil, nil, fmt.Errorf("network: hybrid peer public key is %d bytes, want %d", len(peerPK), hybridPublicKeySize)
	}
	if len(ct) != hybridCiphertextSize {
		return nil, nil, fmt.Errorf("network: hybrid encapsulation ciphertext is %d bytes, want %d", len(ct), hybridCiphertextSize)
	}
	// The ciphertext was produced by the peer for *our* ML-KEM public key, so
	// decapsulation uses our own private key.
	mlkemSS = make([]byte, hybridSharedSecretSize)
	k.kem.DecapsulateTo(mlkemSS, ct)
	return x25519SS, mlkemSS, nil
}

// combineHybridSecrets orders the two shared-secret halves identically on both
// sides so the HKDF input is byte-for-byte equal.
func combineHybridSecrets(x25519SS, mlkemSS []byte) []byte {
	out := make([]byte, 0, len(x25519SS)+len(mlkemSS))
	out = append(out, x25519SS...)
	out = append(out, mlkemSS...)
	return out
}

func parseX25519PublicKey(raw []byte) (*ecdh.PublicKey, error) {
	if len(raw) != hybridX25519PublicKeySize {
		return nil, fmt.Errorf("network: x25519 public key is %d bytes, want %d", len(raw), hybridX25519PublicKeySize)
	}
	pub, err := ecdh.X25519().NewPublicKey(raw)
	if err != nil {
		return nil, fmt.Errorf("network: parse x25519 public key: %w", err)
	}
	return pub, nil
}

// transcriptHash binds both public keys and both nonces into the key
// derivation so a key exchange cannot be replayed or mixed between peers.
func transcriptHash(mode string, clientPK, serverPK, clientNonce, serverNonce []byte) []byte {
	h := sha256.New()
	h.Write([]byte("mohawk/gradient/kex/v1\x00"))
	h.Write([]byte(mode))
	h.Write([]byte{0})
	h.Write(clientPK)
	h.Write([]byte{0})
	h.Write(serverPK)
	h.Write([]byte{0})
	h.Write(clientNonce)
	h.Write([]byte{0})
	h.Write(serverNonce)
	return h.Sum(nil)
}

// sessionKeys derives directional AEAD keys from the combined raw shared
// secret and the transcript.
func sessionKeys(mode string, rawSS []byte, clientPK, serverPK, clientNonce, serverNonce []byte) ([32]byte, [32]byte, error) {
	transcript := transcriptHash(mode, clientPK, serverPK, clientNonce, serverNonce)
	prk := hkdfExtract(transcript, rawSS)
	c2sRaw, err := hkdfExpand(prk, []byte("mohawk/gradient/c2s/v1"), 32)
	if err != nil {
		return [32]byte{}, [32]byte{}, err
	}
	s2cRaw, err := hkdfExpand(prk, []byte("mohawk/gradient/s2c/v1"), 32)
	if err != nil {
		return [32]byte{}, [32]byte{}, err
	}
	var c2s, s2c [32]byte
	copy(c2s[:], c2sRaw)
	copy(s2c[:], s2cRaw)
	return c2s, s2c, nil
}

func hkdfExtract(salt, ikm []byte) []byte {
	mac := hmac.New(sha256.New, salt)
	mac.Write(ikm)
	return mac.Sum(nil)
}

func hkdfExpand(prk, info []byte, length int) ([]byte, error) {
	if length <= 0 || length > 255*sha256.Size {
		return nil, fmt.Errorf("network: invalid hkdf output length %d", length)
	}
	blocks := (length + sha256.Size - 1) / sha256.Size
	out := make([]byte, 0, blocks*sha256.Size)
	var prev []byte
	for i := 1; i <= blocks; i++ {
		mac := hmac.New(sha256.New, prk)
		mac.Write(prev)
		mac.Write(info)
		mac.Write([]byte{byte(i)})
		prev = mac.Sum(nil)
		out = append(out, prev...)
	}
	return out[:length], nil
}

// aeadSeal encrypts plaintext with AES-256-GCM under key, using a 12-byte
// nonce made of a fixed direction prefix and the 64-bit record sequence, and
// binds aad (the transcript plus direction) as additional authenticated data.
func aeadSeal(key [32]byte, direction byte, seq uint64, aad, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, fmt.Errorf("network: aes cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("network: gcm: %w", err)
	}
	nonce := make([]byte, 12)
	nonce[0] = direction
	binary.BigEndian.PutUint64(nonce[4:], seq)
	record := make([]byte, 0, len(aad)+12)
	record = append(record, aad...)
	record = append(record, byte(direction))
	record = binary.BigEndian.AppendUint64(record, seq)
	return gcm.Seal(nil, nonce, plaintext, record), nil
}

// aeadOpen is the decryption counterpart of aeadSeal.
func aeadOpen(key [32]byte, direction byte, seq uint64, aad, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, fmt.Errorf("network: aes cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("network: gcm: %w", err)
	}
	if len(ciphertext) < gcm.Overhead() {
		return nil, errors.New("network: ciphertext too short")
	}
	nonce := make([]byte, 12)
	nonce[0] = direction
	binary.BigEndian.PutUint64(nonce[4:], seq)
	record := make([]byte, 0, len(aad)+12)
	record = append(record, aad...)
	record = append(record, byte(direction))
	record = binary.BigEndian.AppendUint64(record, seq)
	plain, err := gcm.Open(nil, nonce, ciphertext, record)
	if err != nil {
		return nil, fmt.Errorf("network: authenticate/decrypt gradient record: %w", err)
	}
	return plain, nil
}
