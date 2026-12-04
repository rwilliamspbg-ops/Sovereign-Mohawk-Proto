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
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testFileLedgerConfig(maxEpsilon float64, maxRecords int) LedgerConfig {
	return LedgerConfig{MaxEpsilon: maxEpsilon, Delta: 1e-5, Alpha: 10, MaxRecords: maxRecords}
}

func openTestFileLedger(t *testing.T, path string, cfg LedgerConfig) *FileLedger {
	t.Helper()
	l, err := NewFileLedger(path, cfg)
	if err != nil {
		t.Fatalf("NewFileLedger(%s): %v", path, err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l
}

func TestFileLedgerReplayAndNoDoubleCounting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dp-ledger.jsonl")
	cfg := testFileLedgerConfig(1000, 0)
	ledger := openTestFileLedger(t, path, cfg)

	first, err := AggregateDP(context.Background(), ledger, meanConfig(),
		[][]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0, 0, 0}})
	if err != nil {
		t.Fatalf("first release: %v", err)
	}
	if first.Steps != 1 || first.RecordSeq != 1 {
		t.Fatalf("first release steps/seq = %d/%d, want 1/1", first.Steps, first.RecordSeq)
	}
	if err := ledger.Close(); err != nil {
		t.Fatalf("close first ledger: %v", err)
	}

	// Reopen: the durable file, not the in-memory ledger, must restore the
	// budget and the audit record.
	reopened, err := NewFileLedger(path, cfg)
	if err != nil {
		t.Fatalf("reopen ledger: %v", err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	snap, err := reopened.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if snap.Steps != 1 || snap.RecordCount != 1 {
		t.Fatalf("reopened steps/records = %d/%d, want 1/1", snap.Steps, snap.RecordCount)
	}
	if !closeEnough(snap.Epsilon, first.Epsilon, 1e-12) {
		t.Errorf("reopened epsilon = %v, want %v", snap.Epsilon, first.Epsilon)
	}
	records := reopened.Records()
	if len(records) != 1 || records[0].Seq != 1 || !closeEnough(records[0].RDP, 5, 1e-12) {
		t.Fatalf("reopened records = %+v, want one record with seq 1 RDP 5", records)
	}
	if records[0].Sensitivity != 0.5 || records[0].Participation != 4 || records[0].InputCount != 4 {
		t.Errorf("reopened record metadata = %+v", records[0])
	}

	second, err := AggregateDP(context.Background(), reopened, meanConfig(),
		[][]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0, 0, 0}})
	if err != nil {
		t.Fatalf("second release: %v", err)
	}
	if second.RecordSeq != 2 || second.Steps != 2 {
		t.Fatalf("second release seq/steps = %d/%d, want 2/2", second.RecordSeq, second.Steps)
	}
	conversion := math.Log(1/1e-5) / 9
	wantTwo := 2*5 + conversion
	if !closeEnough(second.Epsilon, wantTwo, 1e-9) {
		t.Errorf("second epsilon = %v, want sequential composition %v (not a double-counted single step)", second.Epsilon, wantTwo)
	}
	if closeEnough(second.Epsilon, 2*first.Epsilon, 1e-9) {
		t.Errorf("second epsilon = %v equals twice the first; the ledger may be double counting", second.Epsilon)
	}
	if got := len(reopened.Records()); got != 2 {
		t.Errorf("records = %d after two releases, want 2", got)
	}
}

func TestFileLedgerBudgetFailClosedPersists(t *testing.T) {
	const (
		delta = 1e-5
		alpha = 10.0
		rdp   = 5.0
	)
	budget := math.Log(1/delta)/(alpha-1) + 1.5*rdp
	path := filepath.Join(t.TempDir(), "dp-ledger.jsonl")
	cfg := testFileLedgerConfig(budget, 0)
	ledger := openTestFileLedger(t, path, cfg)

	if _, err := AggregateDP(context.Background(), ledger, meanConfig(),
		[][]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0, 0, 0}}); err != nil {
		t.Fatalf("first release: %v", err)
	}
	_, err := AggregateDP(context.Background(), ledger, meanConfig(),
		[][]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0, 0, 0}})
	if !errors.Is(err, ErrBudgetExhausted) {
		t.Fatalf("second release error = %v, want ErrBudgetExhausted", err)
	}
	snap, _ := ledger.Snapshot()
	if snap.Steps != 1 || snap.RecordCount != 1 {
		t.Fatalf("steps/records = %d/%d after rejected release, want 1/1", snap.Steps, snap.RecordCount)
	}
	if err := ledger.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	// The rejected step must not have been durably recorded either.
	reopened, err := NewFileLedger(path, cfg)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	snap, err = reopened.Snapshot()
	if err != nil {
		t.Fatalf("reopened snapshot: %v", err)
	}
	if snap.Steps != 1 {
		t.Fatalf("reopened steps = %d, want 1 (the rejected step must not be durable)", snap.Steps)
	}
}

func TestFileLedgerSingleWriter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dp-ledger.jsonl")
	cfg := testFileLedgerConfig(100, 0)
	first, err := NewFileLedger(path, cfg)
	if err != nil {
		t.Fatalf("first ledger: %v", err)
	}
	defer first.Close()

	if second, err := NewFileLedger(path, cfg); err == nil {
		_ = second.Close()
		t.Fatal("second ledger open succeeded while the first holds the single-writer lock")
	}

	if err := first.Close(); err != nil {
		t.Fatalf("close first: %v", err)
	}
	second, err := NewFileLedger(path, cfg)
	if err != nil {
		t.Fatalf("open after close: %v", err)
	}
	t.Cleanup(func() { _ = second.Close() })
}

func TestFileLedgerRejectsConfigMismatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dp-ledger.jsonl")
	ledger := openTestFileLedger(t, path, testFileLedgerConfig(100, 0))
	if err := ledger.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if _, err := NewFileLedger(path, testFileLedgerConfig(200, 0)); err == nil {
		t.Fatal("reopen with a different budget succeeded; the ledger must fail closed")
	}
	if _, err := NewFileLedger(path, testFileLedgerConfig(100, 5)); err == nil {
		t.Fatal("reopen with a different record cap succeeded; the ledger must fail closed")
	}
}

func TestFileLedgerTruncatesTrailingPartialAppend(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dp-ledger.jsonl")
	ledger := openTestFileLedger(t, path, testFileLedgerConfig(1000, 0))
	if _, err := AggregateDP(context.Background(), ledger, meanConfig(),
		[][]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0, 0, 0}}); err != nil {
		t.Fatalf("release: %v", err)
	}
	if err := ledger.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("open for append: %v", err)
	}
	if _, err := f.WriteString(`{"type":"record","seq":2,"rdp":`); err != nil {
		t.Fatalf("append partial: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close append: %v", err)
	}

	reopened, err := NewFileLedger(path, testFileLedgerConfig(1000, 0))
	if err != nil {
		t.Fatalf("reopen after partial append: %v", err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	snap, err := reopened.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if snap.Steps != 1 {
		t.Fatalf("steps = %d after partial-append recovery, want 1", snap.Steps)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	if !strings.HasSuffix(string(data), "\n") {
		t.Error("ledger does not end with a newline after truncation recovery")
	}
	if strings.Contains(string(data), `"seq":2`) {
		t.Error("partial record was not truncated")
	}
}

func TestFileLedgerRejectsCorruptCompleteRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dp-ledger.jsonl")
	ledger := openTestFileLedger(t, path, testFileLedgerConfig(1000, 0))
	if _, err := AggregateDP(context.Background(), ledger, meanConfig(),
		[][]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0, 0, 0}}); err != nil {
		t.Fatalf("release: %v", err)
	}
	if err := ledger.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	step := Step{
		Sensitivity:     0.5,
		NoiseMultiplier: 1,
		Rate:            1,
		Participation:   4,
		InputCount:      4,
		ClippedCount:    0,
		Adjacency:       "replace-one",
		Selection:       "none",
	}
	line, err := json.Marshal(fileLedgerRecord{
		Type:    fileRecordKind,
		Seq:     2,
		RDP:     123, // deliberately wrong
		Epsilon: 124,
		Step:    step,
	})
	if err != nil {
		t.Fatalf("marshal corrupt record: %v", err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("open append: %v", err)
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		t.Fatalf("append corrupt record: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close append: %v", err)
	}

	if _, err := NewFileLedger(path, testFileLedgerConfig(1000, 0)); err == nil {
		t.Fatal("reopen accepted a corrupt record; the ledger must fail closed")
	}
}

func TestFileLedgerMaxRecordsFailsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dp-ledger.jsonl")
	cfg := testFileLedgerConfig(1000, 1)
	ledger := openTestFileLedger(t, path, cfg)
	if _, err := AggregateDP(context.Background(), ledger, meanConfig(),
		[][]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0, 0, 0}}); err != nil {
		t.Fatalf("first release: %v", err)
	}
	_, err := AggregateDP(context.Background(), ledger, meanConfig(),
		[][]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0, 0, 0}})
	if !errors.Is(err, ErrLedgerFull) {
		t.Fatalf("second release error = %v, want ErrLedgerFull", err)
	}
	snap, _ := ledger.Snapshot()
	if snap.Steps != 1 {
		t.Fatalf("steps = %d after ledger-full rejection, want 1", snap.Steps)
	}
	if err := ledger.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	reopened, err := NewFileLedger(path, cfg)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	if snap, _ := reopened.Snapshot(); snap.Steps != 1 {
		t.Errorf("reopened steps = %d, want 1", snap.Steps)
	}
}

func TestFileLedgerRejectsDataDependentAndInvalidSteps(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dp-ledger.jsonl")
	ledger := openTestFileLedger(t, path, testFileLedgerConfig(1000, 0))

	_, err := ledger.Record(Step{
		Sensitivity: 0.5, NoiseMultiplier: 1, Rate: 1, Participation: 4,
		InputCount: 4, ClippedCount: 0, Adjacency: "replace-one", Selection: "multi-krum",
	})
	if !errors.Is(err, ErrDataDependentSelection) {
		t.Fatalf("Multi-Krum step error = %v, want ErrDataDependentSelection", err)
	}

	badSteps := []Step{
		{Sensitivity: 0, NoiseMultiplier: 1, Participation: 4, InputCount: 4},
		{Sensitivity: 0.5, NoiseMultiplier: 0, Participation: 4, InputCount: 4},
		{Sensitivity: 0.5, NoiseMultiplier: 1, Participation: 4, InputCount: 0},
		{Sensitivity: 0.5, NoiseMultiplier: 1, Participation: 4, InputCount: 4, ClippedCount: 5},
		{Sensitivity: 0.5, NoiseMultiplier: 1, Participation: 4, InputCount: 4, Rate: 1.5},
	}
	for i, step := range badSteps {
		if _, err := ledger.Record(step); err == nil {
			t.Errorf("step %d was accepted: %+v", i, step)
		}
	}
	if got := len(ledger.Records()); got != 0 {
		t.Fatalf("rejected steps consumed records: %d", got)
	}
	if err := ledger.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	if n := strings.Count(string(data), "\"type\":\"record\""); n != 0 {
		t.Errorf("ledger has %d record lines after all rejections, want 0", n)
	}
}

func TestFileLedgerCloseThenRecordFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dp-ledger.jsonl")
	ledger := openTestFileLedger(t, path, testFileLedgerConfig(1000, 0))
	if err := ledger.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if _, err := ledger.Record(Step{
		Sensitivity: 0.5, NoiseMultiplier: 1, Participation: 4, InputCount: 4,
	}); err == nil {
		t.Fatal("Record succeeded after Close")
	}
}

func TestFileLedgerRejectsNilPathAndInvalidConfig(t *testing.T) {
	if _, err := NewFileLedger("", testFileLedgerConfig(100, 0)); err == nil {
		t.Fatal("empty ledger path accepted")
	}
	if _, err := NewFileLedger(filepath.Join(t.TempDir(), "x"), LedgerConfig{MaxEpsilon: 0, Delta: 1e-5}); err == nil {
		t.Fatal("non-positive budget accepted")
	}
	if _, err := NewFileLedger(filepath.Join(t.TempDir(), "x"), LedgerConfig{MaxEpsilon: 100, Delta: 0}); err == nil {
		t.Fatal("zero delta accepted")
	}
	if _, err := NewFileLedger(filepath.Join(t.TempDir(), "x"), LedgerConfig{MaxEpsilon: 100, Delta: 1}); err == nil {
		t.Fatal("delta 1 accepted")
	}
	if _, err := NewFileLedger(filepath.Join(t.TempDir(), "x"), LedgerConfig{MaxEpsilon: 100, Delta: 1e-5, MaxRecords: -1}); err == nil {
		t.Fatal("negative MaxRecords accepted")
	}
}

func TestFileLedgerRecordMetadataIsComplete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dp-ledger.jsonl")
	ledger := openTestFileLedger(t, path, testFileLedgerConfig(1000, 0))
	res, err := AggregateDP(context.Background(), ledger, meanConfig(),
		[][]float64{{3, 0, 0}, {0, 4, 0}, {0, 0, 0}, {0, 0, 0}})
	if err != nil {
		t.Fatalf("release: %v", err)
	}
	records := ledger.Records()
	if len(records) != 1 {
		t.Fatalf("records = %d, want 1", len(records))
	}
	rec := records[0]
	if rec.Seq != 1 || !closeEnough(rec.RDP, res.RDP, 1e-12) || !closeEnough(rec.Epsilon, res.Epsilon, 1e-12) {
		t.Fatalf("record = %+v, result = %+v", rec, res)
	}
	if rec.Sensitivity != 0.5 || rec.NoiseMultiplier != 1 || rec.Rate != 1 || rec.Participation != 4 ||
		rec.InputCount != 4 || rec.ClippedCount != 2 || rec.Adjacency != "replace-one" || rec.Selection != "none" {
		t.Fatalf("record metadata = %+v", rec)
	}
	if !closeEnough(rec.Epsilon, rec.RDP+math.Log(1/1e-5)/9, 1e-12) {
		t.Errorf("record epsilon %v != RDP + conversion %v", rec.Epsilon, rec.RDP+math.Log(1/1e-5)/9)
	}
	// The file must contain the audit fields the policy requires.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	for _, want := range []string{`"max_epsilon"`, `"delta"`, `"alpha"`, `"seq"`, `"rdp"`, `"epsilon"`, `"participation"`, `"input_count"`, `"clipped_count"`, `"adjacency"`, `"rate"`, `"selection"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("ledger file missing %s", want)
		}
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) < 2 {
		t.Fatalf("ledger has %d lines, want a header and at least one record", len(lines))
	}
	recordLine := lines[len(lines)-1]
	for _, want := range []string{`"alpha":10`, `"delta":0.00001`, `"seq":1`, `"rdp":`} {
		if !strings.Contains(recordLine, want) {
			t.Errorf("audit record line missing %s: %s", want, recordLine)
		}
	}
}

func TestFileLedgerRecordsRate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dp-ledger.jsonl")
	cfg := testFileLedgerConfig(1000, 0)
	ledger := openTestFileLedger(t, path, cfg)

	releaseCfg := meanConfig()
	releaseCfg.Rate = 0.5
	if _, err := AggregateDP(context.Background(), ledger, releaseCfg,
		[][]float64{{1, 0, 0}, {0, 1, 0}}); err != nil {
		t.Fatalf("release: %v", err)
	}
	if got := ledger.Records(); len(got) != 1 || got[0].Rate != 0.5 {
		t.Fatalf("records = %+v, want one record with Rate 0.5", got)
	}
	if err := ledger.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	// Reopen to exercise replay's projection of the same field.
	reopened, err := NewFileLedger(path, cfg)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer reopened.Close()
	if got := reopened.Records(); len(got) != 1 || got[0].Rate != 0.5 {
		t.Fatalf("reopened records = %+v, want one record with Rate 0.5", got)
	}
}

func TestFileLedgerReopenAppendsAfterHeader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dp-ledger.jsonl")
	cfg := testFileLedgerConfig(1000, 0)

	ledger := openTestFileLedger(t, path, cfg)
	if _, err := AggregateDP(context.Background(), ledger, meanConfig(),
		[][]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0, 0, 0}}); err != nil {
		t.Fatalf("first release: %v", err)
	}
	if err := ledger.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	reopened := openTestFileLedger(t, path, cfg)
	if _, err := AggregateDP(context.Background(), reopened, meanConfig(),
		[][]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0, 0, 0}}); err != nil {
		t.Fatalf("second release after reopen: %v", err)
	}
	if err := reopened.Close(); err != nil {
		t.Fatalf("close reopened: %v", err)
	}

	// A third open must see both records with the header intact. Without
	// fixing the append offset, the second record would overwrite the
	// header and this reopen would fail.
	third := openTestFileLedger(t, path, cfg)
	if got := len(third.Records()); got != 2 {
		t.Fatalf("records after reopen+append+reopen = %d, want 2", got)
	}
	if got := third.Records()[1].Seq; got != 2 {
		t.Fatalf("second record seq = %d, want 2", got)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("ledger lines = %d, want header + 2 records", len(lines))
	}
	if !strings.HasPrefix(lines[0], `{"type":"header"`) {
		t.Fatalf("first line is not the header: %s", lines[0])
	}
	if !strings.Contains(lines[2], `"seq":2`) {
		t.Fatalf("third line is not record 2: %s", lines[2])
	}
}

func TestFileLedgerRunHashBinding(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dp-ledger.jsonl")
	cfg := testFileLedgerConfig(1000, 0)

	first, err := NewFileLedgerWithRun(path, cfg, "run-a")
	if err != nil {
		t.Fatalf("open with run-a: %v", err)
	}
	if _, err := AggregateDP(context.Background(), first, meanConfig(),
		[][]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0, 0, 0}}); err != nil {
		t.Fatalf("first release: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	// Reopening with the same run binding must work and keep the step.
	reopened, err := NewFileLedgerWithRun(path, cfg, "run-a")
	if err != nil {
		t.Fatalf("reopen with same run hash: %v", err)
	}
	if _, err := AggregateDP(context.Background(), reopened, meanConfig(),
		[][]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0, 0, 0}}); err != nil {
		t.Fatalf("second release: %v", err)
	}
	if got := len(reopened.Records()); got != 2 {
		t.Fatalf("records = %d, want 2", got)
	}
	if err := reopened.Close(); err != nil {
		t.Fatalf("close reopened: %v", err)
	}

	// A changed run configuration must fail closed at open, not silently
	// compose a different query under the old budget.
	if _, err := NewFileLedgerWithRun(path, cfg, "run-b"); err == nil {
		t.Fatalf("reopen with different run hash unexpectedly succeeded")
	}

	// Back-compatibility: the plain constructor leaves the run binding
	// unenforced (it still replays the file).
	legacy, err := NewFileLedger(path, cfg)
	if err != nil {
		t.Fatalf("legacy open: %v", err)
	}
	if got := len(legacy.Records()); got != 2 {
		t.Fatalf("legacy records = %d, want 2", got)
	}
	if err := legacy.Close(); err != nil {
		t.Fatalf("close legacy: %v", err)
	}
}

func TestFileLedgerMissingParentDirectoryFailsClosed(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-such-dir", "ledger.jsonl")
	if _, err := NewFileLedger(missing, testFileLedgerConfig(100, 0)); err == nil {
		t.Fatal("opening a ledger in a missing directory succeeded")
	}
}
