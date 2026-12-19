package network

import (
	"context"
	"fmt"
	"os"
	"strings"

	libp2p "github.com/libp2p/go-libp2p"
	corehost "github.com/libp2p/go-libp2p/core/host"
	peer "github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
)

type KEXMode string

type AggregationMode string

const (
	KEXModeX25519               KEXMode         = "x25519"
	KEXModeHybridX25519MLKEM768 KEXMode         = "x25519-mlkem768-hybrid"
	AggregationModePlaintext    AggregationMode = "plaintext"
	AggregationModeFHEThreshold AggregationMode = "fhe_threshold_v1"
)

func ParseKEXMode(raw string) KEXMode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "default", "pqc", "pqc-hybrid", string(KEXModeHybridX25519MLKEM768):
		return KEXModeHybridX25519MLKEM768
	case string(KEXModeX25519):
		return KEXModeX25519
	case "hybrid", "ml-kem", "mlkem", "ml-kem-768", "mlkem768":
		return KEXModeHybridX25519MLKEM768
	default:
		return KEXMode("")
	}
}

func ParseAggregationMode(raw string) AggregationMode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "default", string(AggregationModePlaintext):
		return AggregationModePlaintext
	case string(AggregationModeFHEThreshold), "fhe", "tfhe", "threshold-fhe":
		return AggregationModeFHEThreshold
	default:
		return AggregationMode("")
	}
}

func SupportedAggregationModes() []AggregationMode {
	return []AggregationMode{AggregationModePlaintext, AggregationModeFHEThreshold}
}

func ParseKEXModeStrict(raw string) (KEXMode, error) {
	mode := ParseKEXMode(raw)
	if mode == "" {
		return "", fmt.Errorf("unsupported KEX mode %q", raw)
	}
	return mode, nil
}

// ValidateKEXMode reports whether mode is parseable and permitted for this
// process. Hybrid is always permitted; classical X25519 requires the
// mohawk_classical_kex build tag and MOHAWK_ALLOW_CLASSICAL_KEX=1. Callers
// should return the typed ErrClassicalDowngradeDenied to the operator instead
// of falling back to hybrid or cleartext.
func ValidateKEXMode(mode KEXMode) error {
	parsed := ParseKEXMode(string(mode))
	if parsed == "" {
		return fmt.Errorf("unsupported KEX mode %q", mode)
	}
	return ensureKEXModeAllowed(parsed)
}

func SupportedKEXModes() []KEXMode {
	return []KEXMode{KEXModeX25519, KEXModeHybridX25519MLKEM768}
}

func (mode KEXMode) ExpectedPublicKeyBytes() int {
	if mode == KEXModeHybridX25519MLKEM768 {
		return 1216
	}
	return 32
}

type Config struct {
	ListenAddrs        []string
	AnnounceAddrs      []string
	RelayAddrs         []string
	EnableRelayService bool
	EnableHolePunching bool
	EnableNATPortMap   bool
	ResourceScope      string
	KEXMode            KEXMode
	AggregationMode    AggregationMode
}

func DefaultConfig(port int) Config {
	listenAddrs := []string{
		fmt.Sprintf("/ip4/0.0.0.0/tcp/%d", port),
	}
	if !isQUICDisabled() {
		listenAddrs = append(listenAddrs, fmt.Sprintf("/ip4/0.0.0.0/udp/%d/quic-v1", port))
	}

	return Config{
		ListenAddrs:        listenAddrs,
		EnableRelayService: true,
		EnableHolePunching: true,
		EnableNATPortMap:   true,
		ResourceScope:      "regional-shard",
		// Hybrid is the default: the gradient 2.0.0 handshake performs a
		// real X25519 + ML-KEM-768 key agreement and AEAD-encrypts the
		// payload. Classical X25519 is an explicit, non-default opt-in that
		// requires the mohawk_classical_kex build tag and
		// MOHAWK_ALLOW_CLASSICAL_KEX=1 (see ensureKEXModeAllowed).
		KEXMode:         KEXModeHybridX25519MLKEM768,
		AggregationMode: AggregationModePlaintext,
	}
}

func isQUICDisabled() bool {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv("MOHAWK_DISABLE_QUIC")))
	switch raw {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func (cfg Config) Validate() error {
	mode := ParseKEXMode(string(cfg.KEXMode))
	if mode == "" {
		return fmt.Errorf("unsupported KEX mode %q", cfg.KEXMode)
	}
	if err := ensureKEXModeAllowed(mode); err != nil {
		return err
	}
	if ParseAggregationMode(string(cfg.AggregationMode)) == "" {
		return fmt.Errorf("unsupported aggregation mode %q", cfg.AggregationMode)
	}
	return nil
}

func (cfg Config) Normalized() (Config, error) {
	mode := ParseKEXMode(string(cfg.KEXMode))
	if mode == "" {
		return cfg, fmt.Errorf("unsupported KEX mode %q", cfg.KEXMode)
	}
	if err := ensureKEXModeAllowed(mode); err != nil {
		return cfg, err
	}
	cfg.KEXMode = mode
	aggMode := ParseAggregationMode(string(cfg.AggregationMode))
	if aggMode == "" {
		return cfg, fmt.Errorf("unsupported aggregation mode %q", cfg.AggregationMode)
	}
	cfg.AggregationMode = aggMode
	return cfg, nil
}

func NewHost(ctx context.Context, cfg Config) (corehost.Host, error) {
	_ = ctx
	normalized, err := cfg.Normalized()
	if err != nil {
		return nil, err
	}
	cfg = normalized
	options := []libp2p.Option{}
	if len(cfg.ListenAddrs) > 0 {
		options = append(options, libp2p.ListenAddrStrings(cfg.ListenAddrs...))
	}
	if len(cfg.AnnounceAddrs) > 0 {
		announce := make([]ma.Multiaddr, 0, len(cfg.AnnounceAddrs))
		for _, raw := range cfg.AnnounceAddrs {
			maddr, err := ma.NewMultiaddr(raw)
			if err != nil {
				return nil, fmt.Errorf("invalid announce address %q: %w", raw, err)
			}
			announce = append(announce, maddr)
		}
		options = append(options, libp2p.AddrsFactory(func([]ma.Multiaddr) []ma.Multiaddr {
			return announce
		}))
	}
	if cfg.EnableNATPortMap {
		options = append(options, libp2p.NATPortMap())
	}
	if cfg.EnableRelayService {
		options = append(options, libp2p.EnableRelayService())
	}
	if cfg.EnableHolePunching {
		options = append(options, libp2p.EnableHolePunching())
	}

	if len(cfg.RelayAddrs) > 0 {
		peers, err := parseRelays(cfg.RelayAddrs)
		if err != nil {
			return nil, err
		}
		options = append(options, libp2p.EnableAutoRelayWithStaticRelays(peers))
	}

	return libp2p.New(options...)
}

func parseRelays(addrs []string) ([]peer.AddrInfo, error) {
	peers := make([]peer.AddrInfo, 0, len(addrs))
	for _, addr := range addrs {
		maddr, err := ma.NewMultiaddr(addr)
		if err != nil {
			return nil, fmt.Errorf("invalid relay multiaddr %q: %w", addr, err)
		}
		info, err := peer.AddrInfoFromP2pAddr(maddr)
		if err != nil {
			return nil, fmt.Errorf("invalid relay peer addr %q: %w", addr, err)
		}
		peers = append(peers, *info)
	}
	return peers, nil
}
