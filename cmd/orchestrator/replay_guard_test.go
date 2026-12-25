package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReplayGuardRejectsStaleRoundAndReplayedVector(t *testing.T) {
	g := newReplayGuard(0)
	now := time.Unix(1000, 0)
	v := []float64{1, 2, 3}

	if d := g.allow("node-a", "task-init", 1, v, now); !d.accepted {
		t.Fatalf("first gradient rejected: %q", d.reason)
	}
	if d := g.allow("node-a", "task-init", 1, v, now.Add(time.Second)); d.accepted {
		t.Fatal("duplicate round accepted")
	}
	// F-1 fix: a new round that reuses a vector is a distinct gradient.
	if d := g.allow("node-a", "task-init", 2, v, now.Add(time.Second)); !d.accepted {
		t.Fatalf("new round reusing a vector rejected: %q", d.reason)
	}
	// ...but a same-round resubmission is still a replay.
	if d := g.allow("node-a", "task-init", 2, v, now.Add(2*time.Second)); d.accepted {
		t.Fatal("same-round replay accepted")
	}
	if d := g.allow("node-a", "task-init", 3, []float64{4, 5, 6}, now.Add(3*time.Second)); !d.accepted {
		t.Fatalf("new vector/round rejected: %q", d.reason)
	}
	if d := g.allow("node-a", "task-init", 2, []float64{7}, now.Add(4*time.Second)); d.accepted {
		t.Fatal("round older than last accepted accepted")
	}
	// Per-node isolation: the same vector from a different node is a different client.
	if d := g.allow("node-b", "task-init", 1, v, now.Add(4*time.Second)); !d.accepted {
		t.Fatalf("other node rejected: %q", d.reason)
	}
}

func TestReplayGuardResyncRequiresOperatorWindow(t *testing.T) {
	g := newReplayGuard(time.Hour)
	now := time.Unix(0, 0)
	v := []float64{9}
	if d := g.allow("n", "t", 1, v, now); !d.accepted {
		t.Fatalf("first rejected: %q", d.reason)
	}
	if d := g.allow("n", "t", 1, v, now.Add(time.Minute)); d.accepted {
		t.Fatal("resync accepted before the configured window")
	}
	if d := g.allow("n", "t", 1, v, now.Add(2*time.Hour)); !d.accepted {
		t.Fatalf("resync after window rejected: %q", d.reason)
	}
}

func TestReplayGuardPersistsAcrossReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "replay-state.json")
	v := []float64{1, 2}
	now := time.Unix(0, 0)

	g := newReplayGuardAt(path, 0)
	if d := g.allow("n", "t", 5, v, now); !d.accepted {
		t.Fatalf("first rejected: %q", d.reason)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("state not persisted: %v", err)
	}

	g2 := newReplayGuardAt(path, 0)
	if d := g2.allow("n", "t", 5, v, now.Add(time.Second)); d.accepted {
		t.Fatal("rejected round accepted after reload (state not loaded)")
	}
	// F-1 fix must survive a reload: a new round with the same vector is a
	// distinct gradient, while the same (round, vector) remains a replay.
	if d := g2.allow("n", "t", 5, v, now.Add(2*time.Second)); d.accepted {
		t.Fatal("same-round replay accepted after reload")
	}
	if d := g2.allow("n", "t", 6, v, now.Add(3*time.Second)); !d.accepted {
		t.Fatalf("new round reusing vector rejected after reload: %q", d.reason)
	}
	// One accepted gradient per (node, round): a second vector in round 6 is a
	// duplicate/stale round, while round 7 with a new vector is accepted.
	if d := g2.allow("n", "t", 6, []float64{3}, now.Add(4*time.Second)); d.accepted {
		t.Fatal("second gradient in the same round accepted after reload")
	}
	if d := g2.allow("n", "t", 7, []float64{3}, now.Add(5*time.Second)); !d.accepted {
		t.Fatalf("new round after reload rejected: %q", d.reason)
	}
}

func TestReplayGuardFailClosedOnCorruptState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "replay-state.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	g := newReplayGuardAt(path, 0)
	if err := g.LoadError(); err == nil {
		t.Fatal("expected load error for corrupt state")
	}
	if d := g.allow("n", "t", 1, []float64{1}, time.Now()); d.accepted {
		t.Fatal("guard accepted a submission with unreadable durable state")
	}
}

func TestCollectorRejectsStaleBeforeBatching(t *testing.T) {
	c := newGradientBatchCollectorWithGuard(10, 1, 0, newReplayGuard(0))
	if ok, reason := c.add("n", "t", 1, []float64{1}); !ok {
		t.Fatalf("first gradient rejected: %q", reason)
	}
	if ok, reason := c.add("n", "t", 1, []float64{1}); ok {
		t.Fatal("stale gradient admitted to the batch")
	} else if reason != "stale_or_duplicate_round" {
		t.Fatalf("reason = %q, want stale_or_duplicate_round", reason)
	}
	if len(c.pending) != 1 {
		t.Fatalf("pending = %d, want 1 (rejected entry must not be batched)", len(c.pending))
	}
}
