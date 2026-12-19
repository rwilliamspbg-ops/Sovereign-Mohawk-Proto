package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// gradientStateDir is the durable directory for per-node replay state. It
// defaults to the temp dir so the default build keeps working, but operators
// should point MOHAWK_STATE_DIR at a persistent volume; otherwise container
// removal loses the round watermark and the orchestrator will reject the
// restarted node's round 1 rather than accept it.
func gradientStateDir() string {
	if dir := strings.TrimSpace(os.Getenv("MOHAWK_STATE_DIR")); dir != "" {
		return dir
	}
	return os.TempDir()
}

func gradientRoundPath(nodeID string) string {
	sum := sha256.Sum256([]byte(nodeID))
	return filepath.Join(gradientStateDir(), "gradient-round-"+hex.EncodeToString(sum[:8])+".txt")
}

// loadSubmittedRound returns the last persisted round (0 when never started).
// A missing file means a new node; a corrupt or out-of-range file is an error
// so the agent fails closed instead of restarting at round 1 against a live
// orchestrator. Atoi (rather than ParseInt(...64) plus int) rejects values
// outside the platform int range instead of truncating them.
func loadSubmittedRound(nodeID string) (int, error) {
	path := gradientRoundPath(nodeID)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	round, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || round < 1 {
		return 0, fmt.Errorf("corrupt gradient round state %s: %w", path, err)
	}
	return round, nil
}

func saveSubmittedRound(nodeID string, round int) error {
	path := gradientRoundPath(nodeID)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".gradient-round-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := fmt.Fprintf(tmp, "%d\n", round); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
