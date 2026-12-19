package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGradientRoundRoundTripAndMissing(t *testing.T) {
	t.Setenv("MOHAWK_STATE_DIR", t.TempDir())

	if got, err := loadSubmittedRound("new-node"); err != nil || got != 0 {
		t.Fatalf("missing state = (%d, %v), want (0, nil)", got, err)
	}
	if err := saveSubmittedRound("new-node", 7); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, err := loadSubmittedRound("new-node")
	if err != nil || got != 7 {
		t.Fatalf("loaded = (%d, %v), want (7, nil)", got, err)
	}
}

func TestGradientRoundCorruptFailsClosed(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MOHAWK_STATE_DIR", dir)
	path := gradientRoundPath("corrupt-node")
	if err := os.WriteFile(path, []byte("not-a-round"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadSubmittedRound("corrupt-node"); err == nil {
		t.Fatal("corrupt round state loaded without error")
	}
}

func TestGradientRoundPathIsStableAndSanitized(t *testing.T) {
	t.Setenv("MOHAWK_STATE_DIR", t.TempDir())
	a := gradientRoundPath("../odd/node/id")
	b := gradientRoundPath("../odd/node/id")
	if a != b {
		t.Fatalf("path not stable: %q vs %q", a, b)
	}
	if filepath.Dir(a) != filepath.Clean(gradientStateDir()) {
		t.Fatalf("path escaped state dir: %q", a)
	}
	_ = filepath.Join
}
