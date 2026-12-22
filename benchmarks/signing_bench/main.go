// Command signing_bench measures Ed25519 sign/verify throughput (Go stdlib
// crypto/ed25519) at a few key sizes, to isolate crypto overhead vs the
// network/consensus cost in the BFT suite. Outputs JSON to stdout.
package main

import (
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"time"
)

type result struct {
	Ops          int   `json:"ops"`
	SignOpsPerSec float64 `json:"sign_ops_per_sec"`
	VerifyOpsPerSec float64 `json:"verify_ops_per_sec"`
	KeyGenOpsPerSec float64 `json:"keygen_ops_per_sec"`
	SignatureLen int   `json:"signature_len"`
	PublicKeyLen int   `json:"public_key_len"`
	GoVersion    string `json:"go_version"`
	GOOS         string `json:"goos"`
	GOARCH       string `json:"goarch"`
	Hostname     string `json:"hostname"`
}

func main() {
	ops := 200000
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	msg := []byte("sovereign-mohawk signing bench message")
	sig := make([]byte, ed25519.SignatureSize)

	// keygen
	t0 := time.Now()
	for i := 0; i < ops; i++ {
		_, _, _ = ed25519.GenerateKey(nil)
	}
	keygen := float64(ops) / float64(time.Since(t0).Seconds())

	// sign
	t0 = time.Now()
	for i := 0; i < ops; i++ {
		sig = ed25519.Sign(priv, msg)
	}
	sign := float64(ops) / float64(time.Since(t0).Seconds())

	// verify
	t0 = time.Now()
	ok := 0
	for i := 0; i < ops; i++ {
		if ed25519.Verify(pub, msg, sig) {
			ok++
		}
	}
	verify := float64(ops) / float64(time.Since(t0).Seconds())

	out := result{Ops: ops, SignOpsPerSec: sign, VerifyOpsPerSec: verify,
		KeyGenOpsPerSec: keygen, SignatureLen: len(sig), PublicKeyLen: len(pub),
		GoVersion: runtime.Version(), GOOS: runtime.GOOS, GOARCH: runtime.GOARCH,
		Hostname: hostname()}
	_ = ok
	raw, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(raw))
}

func hostname() string {
	if h, err := os.Hostname(); err == nil {
		return h
	}
	return "unknown"
}