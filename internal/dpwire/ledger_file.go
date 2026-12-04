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

package dpwire

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sync"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/dpmechanism"
)

// This file implements the durable, single-writer ledger required by
// docs/DP_PRODUCTION_POLICY.md section 5.5 for production. The in-memory
// AccountantLedger remains the reference/spike implementation; it is not a
// durability guarantee.
//
// On-disk format (JSON Lines, one object per line, every line newline-
// terminated):
//
//	{"type":"header","version":1,"max_epsilon":...,"delta":...,"alpha":...,"max_records":...}
//	{"type":"record","seq":1,"rdp":...,"epsilon":...,"step":{...}}
//	{"type":"record","seq":2,...}
//
// The header binds the budget, delta, alpha, and record cap. A ledger file
// cannot be re-configured in place: reopening with different values fails
// closed, because the budget state would no longer match the records.
//
// Durability rules:
//   - A record is written with a single WriteAt and fsync'd before the
//     ledger advances its in-memory state or returns success. A release
//     returns success only after the record is durable.
//   - A crash mid-append can leave a trailing line with no newline. That
//     partial append is truncated on the next open; any other corruption
//     (invalid JSON, bad sequence, RDP/epsilon mismatch, configuration
//     mismatch) fails closed and makes the ledger unreadable rather than
//     silently dropping or double-counting a step.
//   - The file is opened with O_RDWR and records are appended at a tracked
//     offset with WriteAt, so the writer owns the tail. An exclusive
//     OS lock on <ledger>.lock enforces the single-writer rule for the life
//     of the ledger.
//
// Recovery rule: truncate a trailing line that is not valid JSON (a partial
// append); reject the ledger if the trailing line is valid JSON without a
// newline (ambiguous) or if any complete record fails verification.
//
// Single-host: the lock is an OS advisory lock on a local filesystem. It
// does not coordinate multiple hosts or network filesystems with
// inconsistent locking semantics.

const (
	fileLedgerVersion = 1
	fileLedgerKind    = "ledger"
	fileHeaderKind    = "header"
	fileRecordKind    = "record"
)

type fileLedgerHeader struct {
	Type       string  `json:"type"`
	Version    int     `json:"version"`
	MaxEpsilon float64 `json:"max_epsilon"`
	Delta      float64 `json:"delta"`
	Alpha      float64 `json:"alpha"`
	MaxRecords int     `json:"max_records"`
	// RunHash is an opaque fingerprint of the fixed run configuration
	// (roster, dimension, clip, noise, adjacency, rate). It is optional:
	// NewFileLedger leaves it empty for back-compatibility, while
	// NewFileLedgerWithRun binds the production run and rejects a change.
	RunHash string `json:"run_hash,omitempty"`
}

type fileLedgerRecord struct {
	Type    string  `json:"type"`
	Seq     int64   `json:"seq"`
	RDP     float64 `json:"rdp"`
	Epsilon float64 `json:"epsilon"`
	Alpha   float64 `json:"alpha"`
	Delta   float64 `json:"delta"`
	Step    Step    `json:"step"`
}

// FileLedger is a Ledger backed by an append-only, fsynced JSONL file with a
// single-writer lock. It is the production ledger. The zero value is not
// usable; construct one with NewFileLedger.
type FileLedger struct {
	path string

	mu      sync.Mutex
	f       *os.File
	unlock  func() error
	closed  bool
	acc     *dpmechanism.Accountant
	alpha   float64
	delta   float64
	maxEps  float64
	maxRecs int
	runHash string
	records []Record
	size    int64
}

// NewFileLedger opens (creating if necessary) the durable ledger at path and
// replays any existing records into the accountant. It fails closed if the
// file is corrupt, if its header does not match cfg, or if another writer
// holds the single-writer lock.
//
// NewFileLedger does not bind the fixed run configuration (roster,
// dimension, clip, noise, adjacency, rate). Use NewFileLedgerWithRun for a
// production run so a configuration change fails closed instead of silently
// changing the query under a live budget.
func NewFileLedger(path string, cfg LedgerConfig) (*FileLedger, error) {
	return newFileLedger(path, cfg, "")
}

// NewFileLedgerWithRun is NewFileLedger with a run fingerprint. The ledger
// stores runHash in its header and refuses to reopen the file with a
// different fingerprint. The caller is responsible for deriving runHash
// from the fixed run configuration (for example a SHA-256 over the roster,
// dimension, clip bound, noise multiplier, sensitivity, adjacency, and
// rate); the ledger treats it as an opaque binding.
func NewFileLedgerWithRun(path string, cfg LedgerConfig, runHash string) (*FileLedger, error) {
	return newFileLedger(path, cfg, runHash)
}

func newFileLedger(path string, cfg LedgerConfig, runHash string) (*FileLedger, error) {
	if path == "" {
		return nil, errors.New("dpwire: ledger path is empty")
	}
	alpha := cfg.Alpha
	if alpha == 0 {
		alpha = DefaultAlpha
	}
	if err := validateFileLedgerConfig(cfg, alpha); err != nil {
		return nil, err
	}
	acc, err := dpmechanism.NewAccountant(cfg.MaxEpsilon, cfg.Delta, alpha)
	if err != nil {
		return nil, fmt.Errorf("dpwire: ledger accountant: %w", err)
	}

	unlock, err := lockFile(path + ".lock")
	if err != nil {
		return nil, fmt.Errorf("dpwire: acquire single-writer ledger lock %s: %w", path+".lock", err)
	}

	l := &FileLedger{
		path:    path,
		unlock:  unlock,
		acc:     acc,
		alpha:   alpha,
		delta:   cfg.Delta,
		maxEps:  cfg.MaxEpsilon,
		maxRecs: cfg.MaxRecords,
		runHash: runHash,
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		_ = unlock()
		return nil, fmt.Errorf("dpwire: open ledger %s: %w", path, err)
	}
	l.f = f

	info, err := f.Stat()
	if err != nil {
		_ = l.close()
		return nil, fmt.Errorf("dpwire: stat ledger %s: %w", path, err)
	}
	if info.Size() == 0 {
		if err := l.writeHeader(); err != nil {
			_ = l.close()
			return nil, err
		}
	} else if err := l.replay(); err != nil {
		_ = l.close()
		return nil, err
	}
	return l, nil
}

func validateFileLedgerConfig(cfg LedgerConfig, alpha float64) error {
	if math.IsNaN(alpha) || math.IsInf(alpha, 0) || alpha <= 1 {
		return fmt.Errorf("dpwire: ledger Alpha must be finite and > 1, got %g", alpha)
	}
	if math.IsNaN(cfg.MaxEpsilon) || math.IsInf(cfg.MaxEpsilon, 0) || cfg.MaxEpsilon <= 0 {
		return fmt.Errorf("dpwire: ledger MaxEpsilon must be finite and positive, got %g", cfg.MaxEpsilon)
	}
	if math.IsNaN(cfg.Delta) || math.IsInf(cfg.Delta, 0) || cfg.Delta <= 0 || cfg.Delta >= 1 {
		return fmt.Errorf("dpwire: ledger Delta must be strictly between 0 and 1, got %g", cfg.Delta)
	}
	if cfg.MaxRecords < 0 {
		return fmt.Errorf("dpwire: ledger MaxRecords must be non-negative, got %d", cfg.MaxRecords)
	}
	return nil
}

func (l *FileLedger) writeHeader() error {
	line, err := json.Marshal(fileLedgerHeader{
		Type:       fileHeaderKind,
		Version:    fileLedgerVersion,
		MaxEpsilon: l.maxEps,
		Delta:      l.delta,
		Alpha:      l.alpha,
		MaxRecords: l.maxRecs,
		RunHash:    l.runHash,
	})
	if err != nil {
		return fmt.Errorf("dpwire: encode ledger header: %w", err)
	}
	line = append(line, '\n')
	if _, err := l.f.WriteAt(line, 0); err != nil {
		return fmt.Errorf("dpwire: write ledger header: %w", err)
	}
	if err := l.f.Sync(); err != nil {
		return fmt.Errorf("dpwire: sync ledger header: %w", err)
	}
	l.size = int64(len(line))
	// Best-effort: the file contents are fsynced above. Flushing the
	// directory entry as well makes creation durable on local POSIX
	// filesystems; failure here is not a privacy failure.
	_ = syncDir(filepath.Dir(l.path))
	return nil
}

func (l *FileLedger) checkHeader(h fileLedgerHeader) error {
	if h.Type != fileHeaderKind {
		return fmt.Errorf("dpwire: ledger %s: missing header", l.path)
	}
	if h.Version != fileLedgerVersion {
		return fmt.Errorf("dpwire: ledger %s: unsupported version %d (want %d)", l.path, h.Version, fileLedgerVersion)
	}
	if h.MaxEpsilon != l.maxEps || h.Delta != l.delta || h.Alpha != l.alpha || h.MaxRecords != l.maxRecs {
		return fmt.Errorf("dpwire: ledger %s: configuration mismatch (file budget=%g delta=%g alpha=%g max_records=%d; configured budget=%g delta=%g alpha=%g max_records=%d)",
			l.path, h.MaxEpsilon, h.Delta, h.Alpha, h.MaxRecords, l.maxEps, l.delta, l.alpha, l.maxRecs)
	}
	if l.runHash != "" && h.RunHash != l.runHash {
		return fmt.Errorf("dpwire: ledger %s: run configuration mismatch (file run_hash=%q, configured run_hash=%q)", l.path, h.RunHash, l.runHash)
	}
	return nil
}

// replay loads the header and every complete record. A trailing partial
// append (no newline and not valid JSON) is truncated; a trailing valid
// JSON object without a newline, or any invalid complete record, is an
// error because the ledger cannot be trusted to be unambiguous.
func (l *FileLedger) replay() error {
	f, err := os.Open(l.path)
	if err != nil {
		return fmt.Errorf("dpwire: open ledger %s for replay: %w", l.path, err)
	}
	defer f.Close()

	r := bufio.NewReaderSize(f, 256*1024)
	var offset int64
	first := true
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			if err == nil {
				body := line[:len(line)-1]
				if first {
					var h fileLedgerHeader
					if err := json.Unmarshal(body, &h); err != nil {
						return fmt.Errorf("dpwire: parse ledger header: %w", err)
					}
					if err := l.checkHeader(h); err != nil {
						return err
					}
					first = false
				} else {
					if err := l.appendRecordLine(body); err != nil {
						return err
					}
				}
				offset += int64(len(line))
				continue
			}
			if err == io.EOF {
				// Final line without a newline.
				if json.Valid(line) {
					return fmt.Errorf("dpwire: ledger %s ends with a valid JSON object but no newline at offset %d; refusing ambiguous truncation", l.path, offset)
				}
				if err := l.f.Truncate(offset); err != nil {
					return fmt.Errorf("dpwire: truncate partial ledger record: %w", err)
				}
				if err := l.f.Sync(); err != nil {
					return fmt.Errorf("dpwire: sync truncated ledger: %w", err)
				}
				l.size = offset
				break
			}
			return fmt.Errorf("dpwire: read ledger %s: %w", l.path, err)
		}
		if err == io.EOF {
			break
		}
		return fmt.Errorf("dpwire: read ledger %s: %w", l.path, err)
	}
	// offset is the number of bytes consumed, including the truncation
	// case above; the next append must go after the last valid record, not
	// at offset zero (which would overwrite the header).
	l.size = offset
	if first {
		return fmt.Errorf("dpwire: ledger %s is not empty but has no header", l.path)
	}
	return nil
}

func (l *FileLedger) appendRecordLine(line []byte) error {
	var rec fileLedgerRecord
	if err := json.Unmarshal(line, &rec); err != nil {
		return fmt.Errorf("dpwire: parse ledger record: %w", err)
	}
	if rec.Type != fileRecordKind {
		return fmt.Errorf("dpwire: ledger %s: unexpected record type %q", l.path, rec.Type)
	}
	if rec.Alpha != l.alpha || rec.Delta != l.delta {
		return fmt.Errorf("dpwire: ledger %s: record %d: alpha/delta mismatch (file %g/%g, ledger %g/%g)",
			l.path, rec.Seq, rec.Alpha, rec.Delta, l.alpha, l.delta)
	}
	if rec.Seq != int64(len(l.records)+1) {
		return fmt.Errorf("dpwire: ledger %s: non-sequential sequence %d (want %d)", l.path, rec.Seq, len(l.records)+1)
	}
	sg, err := newSampledGaussianStep(rec.Step, l.delta)
	if err != nil {
		return fmt.Errorf("dpwire: ledger %s: record %d: %w", l.path, rec.Seq, err)
	}
	rdp, err := sg.RDP(l.alpha)
	if err != nil {
		return fmt.Errorf("dpwire: ledger %s: record %d: evaluate RDP: %w", l.path, rec.Seq, err)
	}
	if rdp != rec.RDP {
		return fmt.Errorf("dpwire: ledger %s: record %d: RDP mismatch (file %g, recomputed %g)", l.path, rec.Seq, rec.RDP, rdp)
	}
	if err := l.acc.Record(sg); err != nil {
		return fmt.Errorf("dpwire: ledger %s: record %d: %w", l.path, rec.Seq, err)
	}
	if got := l.acc.Epsilon(); got != rec.Epsilon {
		return fmt.Errorf("dpwire: ledger %s: record %d: epsilon mismatch (file %g, recomputed %g)", l.path, rec.Seq, rec.Epsilon, got)
	}
	l.records = append(l.records, Record{
		Seq:             rec.Seq,
		RDP:             rec.RDP,
		Epsilon:         rec.Epsilon,
		Sensitivity:     rec.Step.Sensitivity,
		NoiseMultiplier: rec.Step.NoiseMultiplier,
		Rate:            stepRate(rec.Step.Rate),
		Participation:   rec.Step.Participation,
		InputCount:      rec.Step.InputCount,
		ClippedCount:    rec.Step.ClippedCount,
		Adjacency:       rec.Step.Adjacency,
		Selection:       rec.Step.Selection,
	})
	return nil
}

// Record atomically checks the budget, appends one audit record, fsyncs it,
// and commits the step. If it returns an error, no step was committed and no
// budget was consumed. A returned error means the caller must not use a
// release for that step.
func (l *FileLedger) Record(step Step) (RecordResult, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return RecordResult{}, errors.New("dpwire: ledger is closed")
	}

	sg, err := newSampledGaussianStep(step, l.delta)
	if err != nil {
		return RecordResult{}, err
	}
	rdp, err := sg.RDP(l.alpha)
	if err != nil {
		return RecordResult{}, fmt.Errorf("dpwire: evaluate step RDP: %w", err)
	}
	if l.maxRecs > 0 && len(l.records) >= l.maxRecs {
		return RecordResult{}, fmt.Errorf("%w: %d", ErrLedgerFull, l.maxRecs)
	}
	ok, projected := l.acc.Inner().CanRecordRDP(rdp)
	if !ok {
		return RecordResult{}, fmt.Errorf("%w: next step would reach epsilon %.6g > budget %.6g",
			ErrBudgetExhausted, projected, l.maxEps)
	}

	seq := int64(len(l.records) + 1)
	line, err := json.Marshal(fileLedgerRecord{
		Type:    fileRecordKind,
		Seq:     seq,
		RDP:     rdp,
		Epsilon: projected,
		Alpha:   l.alpha,
		Delta:   l.delta,
		Step:    step,
	})
	if err != nil {
		return RecordResult{}, fmt.Errorf("dpwire: encode ledger record: %w", err)
	}
	line = append(line, '\n')

	offset := l.size
	if _, err := l.f.WriteAt(line, offset); err != nil {
		return RecordResult{}, fmt.Errorf("dpwire: append ledger record %d: %w", seq, err)
	}
	if err := l.f.Sync(); err != nil {
		// Best-effort rollback of an unsynced tail. The step was not
		// committed; do not leave a partial record that a later replay
		// would misinterpret.
		_ = l.f.Truncate(offset)
		_ = l.f.Sync()
		return RecordResult{}, fmt.Errorf("dpwire: sync ledger record %d: %w", seq, err)
	}
	if err := l.acc.Record(sg); err != nil {
		_ = l.f.Truncate(offset)
		_ = l.f.Sync()
		return RecordResult{}, fmt.Errorf("dpwire: commit ledger record %d: %w", seq, err)
	}

	l.size = offset + int64(len(line))
	l.records = append(l.records, Record{
		Seq:             seq,
		RDP:             rdp,
		Epsilon:         projected,
		Sensitivity:     step.Sensitivity,
		NoiseMultiplier: step.NoiseMultiplier,
		Rate:            stepRate(step.Rate),
		Participation:   step.Participation,
		InputCount:      step.InputCount,
		ClippedCount:    step.ClippedCount,
		Adjacency:       step.Adjacency,
		Selection:       step.Selection,
	})
	return RecordResult{
		Seq:     seq,
		RDP:     rdp,
		Epsilon: projected,
		Steps:   len(l.records),
		Alpha:   l.alpha,
		Delta:   l.delta,
	}, nil
}

// Precheck reports whether recording step would fit in the remaining budget.
// It does not modify the ledger or the file.
func (l *FileLedger) Precheck(step Step) (CheckResult, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return CheckResult{}, errors.New("dpwire: ledger is closed")
	}
	sg, err := newSampledGaussianStep(step, l.delta)
	if err != nil {
		return CheckResult{}, err
	}
	rdp, err := sg.RDP(l.alpha)
	if err != nil {
		return CheckResult{}, fmt.Errorf("dpwire: evaluate step RDP: %w", err)
	}
	if l.maxRecs > 0 && len(l.records) >= l.maxRecs {
		return CheckResult{}, fmt.Errorf("%w: %d", ErrLedgerFull, l.maxRecs)
	}
	ok, projected := l.acc.Inner().CanRecordRDP(rdp)
	if !ok {
		return CheckResult{Allowed: false, RDP: rdp, ProjectedEpsilon: projected}, nil
	}
	return CheckResult{Allowed: true, RDP: rdp, ProjectedEpsilon: projected}, nil
}

// Snapshot returns a read-only view of the ledger's budget and step count.
func (l *FileLedger) Snapshot() (Snapshot, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return Snapshot{}, errors.New("dpwire: ledger is closed")
	}
	eps := l.acc.Epsilon()
	return Snapshot{
		Steps:       len(l.records),
		Epsilon:     eps,
		MaxEpsilon:  l.maxEps,
		Alpha:       l.alpha,
		Delta:       l.delta,
		Exhausted:   eps > l.maxEps,
		RecordCount: len(l.records),
	}, nil
}

// Records returns a copy of the audit records in commit order.
func (l *FileLedger) Records() []Record {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]Record, len(l.records))
	copy(out, l.records)
	return out
}

// Close fsyncs and closes the ledger and releases the single-writer lock.
// It is safe to call more than once; the second call returns nil.
func (l *FileLedger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	l.closed = true
	var err error
	if l.f != nil {
		if serr := l.f.Sync(); serr != nil {
			err = fmt.Errorf("dpwire: sync ledger on close: %w", serr)
		}
		if cerr := l.f.Close(); err == nil {
			err = cerr
		}
	}
	if uerr := l.unlock(); err == nil {
		err = uerr
	}
	return err
}

func (l *FileLedger) close() error {
	if l.f != nil {
		_ = l.f.Close()
	}
	if l.unlock != nil {
		_ = l.unlock()
	}
	return nil
}

// newSampledGaussianStep validates a ledger step and builds the mechanism.
// It is shared by Record, Precheck, and replay so that an audit record is
// verified with exactly the same rules as a new step.
func newSampledGaussianStep(step Step, delta float64) (*dpmechanism.SampledGaussian, error) {
	if !isPositiveFinite(step.Sensitivity) {
		return nil, fmt.Errorf("dpwire: step Sensitivity must be positive and finite, got %g", step.Sensitivity)
	}
	if !isPositiveFinite(step.NoiseMultiplier) {
		return nil, fmt.Errorf("dpwire: step NoiseMultiplier must be positive and finite, got %g", step.NoiseMultiplier)
	}
	rate := step.Rate
	if rate == 0 {
		rate = 1
	}
	if math.IsNaN(rate) || math.IsInf(rate, 0) || rate <= 0 || rate > 1 {
		return nil, fmt.Errorf("dpwire: step Rate must be in (0,1] or 0, got %g", rate)
	}
	if step.Participation <= 0 {
		return nil, fmt.Errorf("dpwire: step Participation must be positive, got %d", step.Participation)
	}
	if step.InputCount <= 0 {
		return nil, fmt.Errorf("dpwire: step InputCount must be positive, got %d", step.InputCount)
	}
	if step.ClippedCount < 0 || step.ClippedCount > step.InputCount {
		return nil, fmt.Errorf("dpwire: step ClippedCount %d is out of range for %d inputs",
			step.ClippedCount, step.InputCount)
	}
	if step.Selection != "" && step.Selection != string(SelectionNone) {
		return nil, fmt.Errorf("%w (step selection %q)", ErrDataDependentSelection, step.Selection)
	}
	sigma := step.NoiseMultiplier * step.Sensitivity
	sg, err := dpmechanism.NewSampledGaussian(step.Sensitivity, sigma, delta, rate)
	if err != nil {
		return nil, fmt.Errorf("dpwire: build sampled-Gaussian step: %w", err)
	}
	return sg, nil
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
