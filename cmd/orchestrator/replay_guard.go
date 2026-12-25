package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// replayVectorTTL bounds how long a submitted gradient vector is remembered
	// as a replay candidate. It is intentionally much longer than a round.
	replayVectorTTL = 30 * time.Minute
	// replayMaxVectorsPerNode bounds memory per node; the oldest entries are
	// evicted first.
	replayMaxVectorsPerNode = 256
)

type replayNodeState struct {
	LastRound int64            `json:"last_round"`
	LastSeen  time.Time        `json:"last_seen"`
	Vectors   map[string]int64 `json:"vectors"` // round-tagged vector hash -> last seen UnixNano
}

type replayStateFile struct {
	Nodes map[string]replayNodeState `json:"nodes"`
}

// replayGuard rejects stale rounds and replays of the same (round, vector) per
// (node, task). A new round that reuses a vector is a distinct gradient and is
// accepted. State can be persisted so an orchestrator restart does not reopen
// the replay window.
type replayGuard struct {
	mu          sync.Mutex
	nodes       map[string]*replayNodeState
	resyncAfter time.Duration
	statePath   string
	loadError   error
}

func newReplayGuard(resyncAfter time.Duration) *replayGuard {
	return newReplayGuardAt("", resyncAfter)
}

func newReplayGuardAt(statePath string, resyncAfter time.Duration) *replayGuard {
	g := &replayGuard{
		nodes:       make(map[string]*replayNodeState),
		resyncAfter: resyncAfter,
		statePath:   strings.TrimSpace(statePath),
	}
	if g.statePath == "" {
		return g
	}
	if err := g.load(); err != nil {
		// Fail closed: a corrupt/unreadable durable state must not silently
		// reopen replay protection.
		g.loadError = err
	}
	return g
}

// LoadError returns a non-nil error if durable state could not be loaded and
// the guard must fail closed.
func (g *replayGuard) LoadError() error { return g.loadError }

type replayDecision struct {
	accepted bool
	reason   string
}

func (g *replayGuard) allow(node, task string, round int, vector []float64, now time.Time) replayDecision {
	if g == nil {
		return replayDecision{accepted: true}
	}
	if round <= 0 {
		return replayDecision{false, "invalid_round"}
	}
	if g.loadError != nil {
		return replayDecision{false, "replay_state_unavailable"}
	}
	key := node + "\x00" + task
	// Include the round in the replay key: a legitimate new round that reuses a
	// gradient vector must not be rejected as a replay (this stalled the live
	// FL loop when the demo reuses a fixed vector). A resubmission of the same
	// (round, vector) is still rejected below.
	hash := gradientVectorHashForRound(round, vector)

	g.mu.Lock()
	defer g.mu.Unlock()

	st := g.nodes[key]
	if st == nil {
		st = &replayNodeState{Vectors: make(map[string]int64)}
		g.nodes[key] = st
	}
	if int64(round) <= st.LastRound {
		if g.resyncAfter > 0 && round == 1 && now.Sub(st.LastSeen) >= g.resyncAfter {
			// Explicit, operator-enabled resync after a long silence. It is
			// off by default; normal restarts must resume their round.
			st.LastRound = 1
			st.LastSeen = now
			st.Vectors = make(map[string]int64)
			_ = g.persistLocked()
			return replayDecision{accepted: true}
		}
		return replayDecision{false, "stale_or_duplicate_round"}
	}
	if ts, ok := st.Vectors[hash]; ok {
		if now.Sub(time.Unix(0, ts)) <= replayVectorTTL {
			return replayDecision{false, "duplicate_gradient"}
		}
		delete(st.Vectors, hash)
	}
	g.pruneLocked(now)
	st.LastRound = int64(round)
	st.LastSeen = now
	st.Vectors[hash] = now.UnixNano()
	if err := g.persistLocked(); err != nil {
		// In-memory state remains correct; keep accepting so a disk hiccup
		// does not stop the federation, and log loudly. Operators should treat
		// a persistent write failure as a durability incident.
		log.Printf("WARNING: replay guard state persist failed (%v): %v", g.statePath, err)
	}
	return replayDecision{accepted: true}
}

func (g *replayGuard) pruneLocked(now time.Time) {
	for _, st := range g.nodes {
		for h, ts := range st.Vectors {
			if now.Sub(time.Unix(0, ts)) > replayVectorTTL {
				delete(st.Vectors, h)
			}
		}
		if len(st.Vectors) > replayMaxVectorsPerNode {
			type entry struct {
				h  string
				ts int64
			}
			entries := make([]entry, 0, len(st.Vectors))
			for h, ts := range st.Vectors {
				entries = append(entries, entry{h: h, ts: ts})
			}
			sort.Slice(entries, func(i, j int) bool { return entries[i].ts < entries[j].ts })
			for _, e := range entries[:len(entries)-replayMaxVectorsPerNode] {
				delete(st.Vectors, e.h)
			}
		}
	}
}

func gradientVectorHash(vector []float64) string {
	h := sha256.New()
	_, _ = h.Write([]byte("mohawk-gradient-v1\x00"))
	var buf [8]byte
	for _, v := range vector {
		binary.LittleEndian.PutUint64(buf[:], math.Float64bits(v))
		_, _ = h.Write(buf[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// gradientVectorHashForRound hashes the round together with the vector. Without
// the round, a legitimate new round that reuses a vector was rejected as a
// replay and stalled aggregation; with it, same-round replays remain rejected
// while a new round with a reused vector is a distinct gradient.
func gradientVectorHashForRound(round int, vector []float64) string {
	h := sha256.New()
	_, _ = h.Write([]byte("mohawk-gradient-v2\x00"))
	var rb [8]byte
	binary.BigEndian.PutUint64(rb[:], uint64(round))
	_, _ = h.Write(rb[:])
	var buf [8]byte
	for _, v := range vector {
		binary.LittleEndian.PutUint64(buf[:], math.Float64bits(v))
		_, _ = h.Write(buf[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// replayStatePath returns the durable guard path (empty when disabled).
func replayStatePath() string {
	dir := strings.TrimSpace(os.Getenv("MOHAWK_ORCH_STATE_DIR"))
	if dir == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "replay-state.json")
}

func parseReplayResync() time.Duration {
	raw := strings.TrimSpace(os.Getenv("MOHAWK_GRADIENT_RESYNC_AFTER"))
	if raw == "" {
		return 0
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return 0
	}
	return d
}

func (g *replayGuard) load() error {
	if g.statePath == "" {
		return nil
	}
	raw, err := os.ReadFile(g.statePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var st replayStateFile
	if err := json.Unmarshal(raw, &st); err != nil {
		return fmt.Errorf("parse %s: %w", g.statePath, err)
	}
	if st.Nodes == nil {
		st.Nodes = make(map[string]replayNodeState)
	}
	nodes := make(map[string]*replayNodeState, len(st.Nodes))
	for k, v := range st.Nodes {
		if v.Vectors == nil {
			v.Vectors = make(map[string]int64)
		}
		nodes[k] = &replayNodeState{
			LastRound: v.LastRound,
			LastSeen:  v.LastSeen,
			Vectors:   v.Vectors,
		}
	}
	g.nodes = nodes
	return nil
}

func (g *replayGuard) persistLocked() error {
	if g.statePath == "" {
		return nil
	}
	st := replayStateFile{Nodes: make(map[string]replayNodeState, len(g.nodes))}
	for k, v := range g.nodes {
		cp := *v
		if cp.Vectors != nil {
			cp.Vectors = make(map[string]int64, len(v.Vectors))
			for h, ts := range v.Vectors {
				cp.Vectors[h] = ts
			}
		}
		st.Nodes[k] = cp
	}
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(g.statePath), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(g.statePath), ".replay-state-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(raw); err != nil {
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
	return os.Rename(tmpName, g.statePath)
}
