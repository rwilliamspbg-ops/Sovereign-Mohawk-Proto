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
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

const (
	testDelta = 1e-5
	testAlpha = 10.0
	testRDP   = 5.0 // alpha * (2C/n)^2 / (2*(noiseMultiplier*2C/n)^2) = alpha/(2*noiseMultiplier^2)
)

var testConvert = math.Log(1/testDelta) / (testAlpha - 1)

type testHarness struct {
	server *httptest.Server
	ledger *FileLedger
	svc    *Service
	path   string
}

func newTestHarness(t *testing.T, budget float64, maxRecords int) *testHarness {
	t.Helper()
	path := filepath.Join(t.TempDir(), "dp-ledger.jsonl")
	ledger, err := NewFileLedger(path, LedgerConfig{
		MaxEpsilon: budget,
		Delta:      testDelta,
		Alpha:      testAlpha,
		MaxRecords: maxRecords,
	})
	if err != nil {
		t.Fatalf("NewFileLedger: %v", err)
	}
	svc, err := NewService(ServiceConfig{
		Roster:          []string{"c1", "c2", "c3", "c4"},
		Dimension:       3,
		ClipNorm:        1,
		NoiseMultiplier: 1,
		Ledger:          ledger,
		Rand:            zeroReader{},
		Logger:          testLogger(t),
	}, ledger)
	if err != nil {
		_ = ledger.Close()
		t.Fatalf("NewService: %v", err)
	}
	mux := http.NewServeMux()
	mux.Handle("/fl/dp/release", http.HandlerFunc(svc.HandleRelease))
	server := httptest.NewServer(mux)
	t.Cleanup(func() {
		server.Close()
		_ = ledger.Close()
	})
	return &testHarness{server: server, ledger: ledger, svc: svc, path: path}
}

type releaseBody struct {
	ReleaseID string          `json:"release_id"`
	Selection string          `json:"selection"`
	Updates   []releaseUpdate `json:"updates"`
}

func (h *testHarness) post(t *testing.T, body string) (int, map[string]any) {
	t.Helper()
	resp, err := http.Post(h.server.URL+"/fl/dp/release", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST /fl/dp/release: %v", err)
	}
	defer resp.Body.Close()
	var out map[string]any
	dec := json.NewDecoder(resp.Body)
	if err := dec.Decode(&out); err != nil && err.Error() != "EOF" {
		t.Fatalf("decode response: %v", err)
	}
	return resp.StatusCode, out
}

func validBody(releaseID string, updates ...releaseUpdate) string {
	if updates == nil {
		updates = []releaseUpdate{
			{NodeID: "c1", Grads: []float64{3, 0, 0}},
			{NodeID: "c2", Grads: []float64{0, 4, 0}},
			{NodeID: "c3", Grads: []float64{0, 0, 0}},
			{NodeID: "c4", Grads: []float64{0, 0, 0}},
		}
	}
	b, err := json.Marshal(releaseBody{ReleaseID: releaseID, Updates: updates})
	if err != nil {
		panic(err)
	}
	return string(b)
}

func TestServiceReleaseHappyPathOneRecord(t *testing.T) {
	h := newTestHarness(t, 1000, 0)
	status, out := h.post(t, validBody("round-1"))
	if status != http.StatusOK {
		t.Fatalf("status = %d body = %v, want 200", status, out)
	}
	if out["status"] != "success" {
		t.Errorf("status field = %v, want success", out["status"])
	}
	vec, ok := out["vector"].([]any)
	if !ok || len(vec) != 3 {
		t.Fatalf("vector = %v, want 3 components", out["vector"])
	}
	want := []float64{0.25, 0.25, 0}
	for i, w := range want {
		if !closeEnough(vec[i].(float64), w, 1e-12) {
			t.Errorf("vector[%d] = %v, want %v", i, vec[i], w)
		}
	}
	if !closeEnough(out["sensitivity"].(float64), 0.5, 1e-15) {
		t.Errorf("sensitivity = %v, want 0.5 (2C/n)", out["sensitivity"])
	}
	if !closeEnough(out["epsilon"].(float64), testRDP+testConvert, 1e-9) {
		t.Errorf("epsilon = %v, want %v", out["epsilon"], testRDP+testConvert)
	}
	if out["record_seq"].(float64) != 1 || out["steps"].(float64) != 1 {
		t.Errorf("record_seq/steps = %v/%v, want 1/1", out["record_seq"], out["steps"])
	}
	if out["participation"].(float64) != 4 || out["input_count"].(float64) != 4 || out["clipped_count"].(float64) != 2 {
		t.Errorf("counts = participation %v input %v clipped %v, want 4/4/2",
			out["participation"], out["input_count"], out["clipped_count"])
	}
	if out["selection"] != "none" {
		t.Errorf("selection = %v, want none", out["selection"])
	}

	records := h.ledger.Records()
	if len(records) != 1 {
		t.Fatalf("ledger records = %d, want 1", len(records))
	}
	if records[0].Seq != 1 || !closeEnough(records[0].RDP, testRDP, 1e-12) {
		t.Errorf("ledger record = %+v", records[0])
	}
}

func TestServiceBudgetExhaustedIsFailClosed(t *testing.T) {
	budget := testConvert + 1.5*testRDP
	h := newTestHarness(t, budget, 0)

	if got := testutil.ToFloat64(dpWireReleasesTotal.WithLabelValues("budget_exhausted")); got != 0 {
		t.Fatalf("precondition: budget_exhausted metric = %v, want 0", got)
	}
	status, out := h.post(t, validBody("round-1"))
	if status != http.StatusOK {
		t.Fatalf("first release status = %d body = %v, want 200", status, out)
	}
	status, out = h.post(t, validBody("round-2"))
	if status != http.StatusConflict {
		t.Fatalf("second release status = %d body = %v, want 409", status, out)
	}
	if out["code"] != "budget_exhausted" {
		t.Errorf("error code = %v, want budget_exhausted", out["code"])
	}
	if _, ok := out["vector"]; ok {
		t.Error("budget-exhausted response must not carry a vector")
	}
	if got := len(h.ledger.Records()); got != 1 {
		t.Fatalf("records = %d after a rejected release, want 1", got)
	}
	snap, err := h.ledger.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if snap.Steps != 1 {
		t.Fatalf("steps = %d after a rejected release, want 1", snap.Steps)
	}
	if got := testutil.ToFloat64(dpWireReleasesTotal.WithLabelValues("budget_exhausted")); got != 1 {
		t.Errorf("budget_exhausted metric = %v, want 1", got)
	}
}

func TestServiceNoDoubleCountingAcrossTwoReleases(t *testing.T) {
	h := newTestHarness(t, 1000, 0)
	before := testutil.ToFloat64(dpWireReleasesTotal.WithLabelValues("success"))
	if status, _ := h.post(t, validBody("round-1")); status != http.StatusOK {
		t.Fatalf("first release status = %d", status)
	}
	status, out := h.post(t, validBody("round-2"))
	if status != http.StatusOK {
		t.Fatalf("second release status = %d body = %v", status, out)
	}
	if !closeEnough(out["epsilon"].(float64), 2*testRDP+testConvert, 1e-9) {
		t.Errorf("second epsilon = %v, want sequential composition %v", out["epsilon"], 2*testRDP+testConvert)
	}
	records := h.ledger.Records()
	if len(records) != 2 {
		t.Fatalf("records = %d, want 2", len(records))
	}
	if records[0].Seq != 1 || records[1].Seq != 2 {
		t.Errorf("sequence numbers = %d,%d, want 1,2", records[0].Seq, records[1].Seq)
	}
	if got := testutil.ToFloat64(dpWireReleasesTotal.WithLabelValues("success")) - before; got != 2 {
		t.Errorf("success metric delta = %v, want 2", got)
	}
}

func TestServiceLedgerPersistsAcrossRestart(t *testing.T) {
	h := newTestHarness(t, 1000, 0)
	if status, _ := h.post(t, validBody("round-1")); status != http.StatusOK {
		t.Fatalf("first release status = %d", status)
	}
	// Close the only writer, then reopen the same durable file with a new
	// service. The replayed budget must carry over.
	if err := h.ledger.Close(); err != nil {
		t.Fatalf("close first ledger: %v", err)
	}
	ledger, err := NewFileLedger(h.path, LedgerConfig{MaxEpsilon: 1000, Delta: testDelta, Alpha: testAlpha})
	if err != nil {
		t.Fatalf("reopen ledger: %v", err)
	}
	t.Cleanup(func() { _ = ledger.Close() })
	svc, err := NewService(ServiceConfig{
		Roster:          []string{"c1", "c2", "c3", "c4"},
		Dimension:       3,
		ClipNorm:        1,
		NoiseMultiplier: 1,
		Ledger:          ledger,
		Rand:            zeroReader{},
		Logger:          testLogger(t),
	}, ledger)
	if err != nil {
		t.Fatalf("NewService after reopen: %v", err)
	}
	mux := http.NewServeMux()
	mux.Handle("/fl/dp/release", http.HandlerFunc(svc.HandleRelease))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	status, out := postJSON(t, server.URL, validBody("round-2"))
	if status != http.StatusOK {
		t.Fatalf("second release after restart status = %d body = %v", status, out)
	}
	if out["record_seq"].(float64) != 2 || out["steps"].(float64) != 2 {
		t.Errorf("record_seq/steps = %v/%v after restart, want 2/2", out["record_seq"], out["steps"])
	}
	if !closeEnough(out["epsilon"].(float64), 2*testRDP+testConvert, 1e-9) {
		t.Errorf("epsilon after restart = %v, want %v", out["epsilon"], 2*testRDP+testConvert)
	}
}

func postJSON(t *testing.T, url, body string) (int, map[string]any) {
	t.Helper()
	resp, err := http.Post(url+"/fl/dp/release", "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode response from %s: %v", url, err)
	}
	return resp.StatusCode, out
}

func testLogger(t *testing.T) *log.Logger {
	t.Helper()
	return log.New(io.Discard, "", 0)
}

func TestServiceRejectsInvalidRequestsWithoutRecords(t *testing.T) {
	h := newTestHarness(t, 1000, 0)
	tests := map[string]string{
		"unknown node": validBody("r1",
			releaseUpdate{NodeID: "c9", Grads: []float64{1, 0, 0}},
			releaseUpdate{NodeID: "c2", Grads: []float64{0, 1, 0}},
			releaseUpdate{NodeID: "c3", Grads: []float64{0, 0, 1}},
			releaseUpdate{NodeID: "c4", Grads: []float64{0, 0, 0}}),
		"duplicate node": validBody("r1",
			releaseUpdate{NodeID: "c1", Grads: []float64{1, 0, 0}},
			releaseUpdate{NodeID: "c1", Grads: []float64{0, 1, 0}},
			releaseUpdate{NodeID: "c3", Grads: []float64{0, 0, 1}},
			releaseUpdate{NodeID: "c4", Grads: []float64{0, 0, 0}}),
		"wrong dimension": validBody("r1",
			releaseUpdate{NodeID: "c1", Grads: []float64{1, 0}},
			releaseUpdate{NodeID: "c2", Grads: []float64{0, 1, 0}},
			releaseUpdate{NodeID: "c3", Grads: []float64{0, 0, 1}},
			releaseUpdate{NodeID: "c4", Grads: []float64{0, 0, 0}}),
		"too many updates": validBody("r1",
			releaseUpdate{NodeID: "c1", Grads: []float64{1, 0, 0}},
			releaseUpdate{NodeID: "c2", Grads: []float64{0, 1, 0}},
			releaseUpdate{NodeID: "c3", Grads: []float64{0, 0, 1}},
			releaseUpdate{NodeID: "c4", Grads: []float64{0, 0, 0}},
			releaseUpdate{NodeID: "c5", Grads: []float64{0, 0, 0}}),
		"empty updates": `{"release_id":"r1","updates":[]}`,
		"missing release id": `{"updates":[` +
			`{"node_id":"c1","grads":[1,0,0]},` +
			`{"node_id":"c2","grads":[0,1,0]},` +
			`{"node_id":"c3","grads":[0,0,1]},` +
			`{"node_id":"c4","grads":[0,0,0]}]}`,
		"unknown json field": `{"release_id":"r1","bogus":true,"updates":[` +
			`{"node_id":"c1","grads":[1,0,0]},` +
			`{"node_id":"c2","grads":[0,1,0]},` +
			`{"node_id":"c3","grads":[0,0,1]},` +
			`{"node_id":"c4","grads":[0,0,0]}]}`,
		"control characters in release id": validBody("r1\ninjected",
			releaseUpdate{NodeID: "c1", Grads: []float64{1, 0, 0}},
			releaseUpdate{NodeID: "c2", Grads: []float64{0, 1, 0}},
			releaseUpdate{NodeID: "c3", Grads: []float64{0, 0, 1}},
			releaseUpdate{NodeID: "c4", Grads: []float64{0, 0, 0}}),
	}
	for name, body := range tests {
		status, out := h.post(t, body)
		if status != http.StatusBadRequest {
			t.Errorf("%s: status = %d body = %v, want 400", name, status, out)
			continue
		}
		if _, ok := out["vector"]; ok {
			t.Errorf("%s: error response carried a vector", name)
		}
	}
	if got := len(h.ledger.Records()); got != 0 {
		t.Fatalf("records = %d after invalid requests, want 0", got)
	}
}

func TestServiceRejectsMultiKrumSelection(t *testing.T) {
	h := newTestHarness(t, 1000, 0)
	body := validBody("r1")
	body = strings.Replace(body, `"updates"`, `"selection":"multi-krum","updates"`, 1)
	status, out := h.post(t, body)
	if status != http.StatusBadRequest {
		t.Fatalf("status = %d body = %v, want 400", status, out)
	}
	if out["code"] != "data_dependent_selection" {
		t.Errorf("code = %v, want data_dependent_selection", out["code"])
	}
	if _, ok := out["vector"]; ok {
		t.Error("rejected Multi-Krum request carried a vector")
	}
	if got := len(h.ledger.Records()); got != 0 {
		t.Fatalf("records = %d after rejected Multi-Krum request, want 0", got)
	}
	if got := testutil.ToFloat64(dpWireReleasesTotal.WithLabelValues("data_dependent_selection")); got != 1 {
		t.Errorf("data_dependent_selection metric = %v, want 1", got)
	}

	// The service must refuse to be constructed with data-dependent selection.
	if _, err := NewService(ServiceConfig{
		Roster:          []string{"c1"},
		Dimension:       1,
		ClipNorm:        1,
		NoiseMultiplier: 1,
		Selection:       SelectionMultiKrum,
		Ledger:          h.ledger,
	}, h.ledger); err == nil {
		t.Fatal("NewService accepted SelectionMultiKrum")
	} else if !errors.Is(err, ErrDataDependentSelection) {
		t.Fatalf("NewService error = %v, want ErrDataDependentSelection", err)
	}
}

func TestServiceNormalizeUpdatesRejectsNonFinite(t *testing.T) {
	h := newTestHarness(t, 1000, 0)
	if _, err := h.svc.normalizeUpdates([]releaseUpdate{
		{NodeID: "c1", Grads: []float64{0, 0, 0}},
		{NodeID: "c2", Grads: []float64{0, math.Inf(1), 0}},
		{NodeID: "c3", Grads: []float64{0, 0, 1}},
		{NodeID: "c4", Grads: []float64{0, 0, 0}},
	}); err == nil {
		t.Fatal("normalizeUpdates accepted an infinite component")
	}
	if _, err := h.svc.normalizeUpdates([]releaseUpdate{
		{NodeID: "c1", Grads: []float64{0, 0, 0}},
		{NodeID: "c2", Grads: []float64{0, math.NaN(), 0}},
		{NodeID: "c3", Grads: []float64{0, 0, 1}},
		{NodeID: "c4", Grads: []float64{0, 0, 0}},
	}); err == nil {
		t.Fatal("normalizeUpdates accepted a NaN component")
	}
}

func TestServiceRejectsMalformedMethodsAndJSON(t *testing.T) {
	h := newTestHarness(t, 1000, 0)
	resp, err := h.server.Client().Get(h.server.URL + "/fl/dp/release")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET status = %d, want 405", resp.StatusCode)
	}

	status, out := h.post(t, `{not json`)
	if status != http.StatusBadRequest {
		t.Errorf("bad JSON status = %d body = %v, want 400", status, out)
	}
	if got := len(h.ledger.Records()); got != 0 {
		t.Errorf("records = %d after malformed request, want 0", got)
	}
}
