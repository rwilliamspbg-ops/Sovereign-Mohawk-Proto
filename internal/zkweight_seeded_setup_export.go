package internal

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/consensys/gnark-crypto/ecc"
	"github.com/consensys/gnark/backend/groth16"
	"github.com/consensys/gnark/frontend"
	"github.com/consensys/gnark/frontend/cs/r1cs"
)

// The seeded Groth16 setup (mpcSetupBN254 over WeightUpdateCircuitSeeded) is
// currently generated lazily and in-process by ensureWeightSeededSetup. A split
// prover/verifier process pair needs the same (pk, vk) on both endpoints, so
// this file adds an explicit export/load path. The setup is still the documented
// single_party_dev simulation: exporting the keys does not turn it into a
// production ceremony, and the keys must be treated as sensitive (they contain
// the toxic waste of the simulated setup).

const (
	weightSeededProvingKeyFileName   = "proving_key.bin"
	weightSeededVerifyingKeyFileName = "verifying_key.bin"
	weightSeededSetupBeacon          = "sovereign-mohawk seeded weight-update mpc beacon"
	weightSeededSetupContributors    = 3
)

var (
	// weightSeededLoaded is set by LoadWeightSeededSetup. When true,
	// ensureWeightSeededSetup must not regenerate the keys, or a loaded
	// prover/verifier would silently use a different setup than its peer.
	weightSeededLoaded  bool
	weightSeededLoadErr error
)

// ExportWeightSeededSetup generates the seeded Groth16 setup and writes
// proving_key.bin and verifying_key.bin into dir (mode 0700/0600). It uses the
// same contributor count and beacon as ensureWeightSeededSetup, so the output
// is compatible with the in-process prover/verifier.
//
// This is a development setup simulation, not a production ceremony: the
// toxic waste is held by whoever runs it. Keep the directory private and
// regenerate (rather than share across trust boundaries) if the keys may have
// leaked.
func ExportWeightSeededSetup(dir string) error {
	if dir == "" {
		return fmt.Errorf("ExportWeightSeededSetup: empty keys directory")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create keys directory %s: %w", dir, err)
	}
	ccs, err := frontend.Compile(ecc.BN254.ScalarField(), r1cs.NewBuilder, &WeightUpdateCircuitSeeded{})
	if err != nil {
		return fmt.Errorf("compile WeightUpdateCircuitSeeded: %w", err)
	}
	pk, vk, err := mpcSetupBN254(ccs, weightSeededSetupContributors, []byte(weightSeededSetupBeacon))
	if err != nil {
		return fmt.Errorf("seeded setup: %w", err)
	}
	if err := writeKeyFile(filepath.Join(dir, weightSeededProvingKeyFileName), pk); err != nil {
		return err
	}
	if err := writeKeyFile(filepath.Join(dir, weightSeededVerifyingKeyFileName), vk); err != nil {
		return err
	}
	return nil
}

// LoadWeightSeededSetup installs the proving/verifying keys found in dir as the
// active seeded setup. After a successful load, ensureWeightSeededSetup is a
// no-op, so prover and verifier processes that both load the same files share
// one setup. A missing or corrupt key file returns an error; callers must fail
// closed rather than fall back to an in-process setup.
func LoadWeightSeededSetup(dir string) error {
	if dir == "" {
		return fmt.Errorf("LoadWeightSeededSetup: empty keys directory")
	}
	pk, err := readProvingKeyFile(filepath.Join(dir, weightSeededProvingKeyFileName))
	if err != nil {
		return fmt.Errorf("load proving key: %w", err)
	}
	vk, err := readVerifyingKeyFile(filepath.Join(dir, weightSeededVerifyingKeyFileName))
	if err != nil {
		return fmt.Errorf("load verifying key: %w", err)
	}
	// Proving needs the compiled constraint system as well as the proving key;
	// recompiling it deterministically (same circuit) and restoring all three
	// keeps a loaded setup functionally identical to an in-process setup.
	ccs, err := frontend.Compile(ecc.BN254.ScalarField(), r1cs.NewBuilder, &WeightUpdateCircuitSeeded{})
	if err != nil {
		return fmt.Errorf("recompile circuit for loaded setup: %w", err)
	}
	weightSeededCCS = ccs
	weightSeededPK = pk
	weightSeededVK = vk
	weightSeededLoaded = true
	weightSeededLoadErr = nil
	return nil
}

// WeightSeededSetupLoaded reports whether a setup was explicitly loaded from
// disk (as opposed to lazily generated in-process). Tests and the split probe
// use it to assert that both endpoints share keys.
func WeightSeededSetupLoaded() bool { return weightSeededLoaded }

func writeKeyFile(path string, w io.WriterTo) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if _, err := w.WriteTo(f); err != nil {
		_ = f.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func readProvingKeyFile(path string) (groth16.ProvingKey, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	pk := groth16.NewProvingKey(ecc.BN254)
	if _, err := pk.ReadFrom(f); err != nil {
		return nil, fmt.Errorf("read proving key: %w", err)
	}
	return pk, nil
}

func readVerifyingKeyFile(path string) (groth16.VerifyingKey, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	vk := groth16.NewVerifyingKey(ecc.BN254)
	if _, err := vk.ReadFrom(f); err != nil {
		return nil, fmt.Errorf("read verifying key: %w", err)
	}
	return vk, nil
}
