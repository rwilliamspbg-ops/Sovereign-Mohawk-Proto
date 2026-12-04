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

package main

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/dpwire"
)

func setDPWiringEnv(t *testing.T, dir, budget string) {
	t.Helper()
	t.Setenv(dpEnabledEnv, "1")
	t.Setenv(dpLedgerEnv, filepath.Join(dir, "ledger.jsonl"))
	t.Setenv(dpLedgerCreateEnv, "1")
	t.Setenv(dpRosterEnv, "c1,c2,c3,c4")
	t.Setenv(dpDimEnv, "3")
	t.Setenv(dpClipEnv, "1")
	t.Setenv(dpNoiseEnv, "1")
	t.Setenv(dpBudgetEnv, budget)
	t.Setenv(dpDeltaEnv, "1e-5")
	t.Setenv(dpAlphaEnv, "10")
	t.Setenv("FL_AGGREGATOR_AUTH_TOKEN", "test-token")
}

func TestDPWiringMissingLedgerFailsClosed(t *testing.T) {
	setDPWiringEnv(t, t.TempDir(), "1000")
	t.Setenv(dpLedgerEnv, filepath.Join(t.TempDir(), "missing", "ledger.jsonl"))
	t.Setenv(dpLedgerCreateEnv, "0")

	_, _, _, err := startDPWiring()
	if err == nil {
		t.Fatal("startDPWiring succeeded with a missing ledger and no create flag")
	}
	if !strings.Contains(err.Error(), dpLedgerCreateEnv) {
		t.Fatalf("error = %v, want create-flag guidance", err)
	}
}

func TestDPWiringMissingLedgerCreateFlagAllowsNewRun(t *testing.T) {
	setDPWiringEnv(t, t.TempDir(), "1000")
	t.Setenv(dpLedgerCreateEnv, "1")

	svc, ledger, _, err := startDPWiring()
	if err != nil {
		t.Fatalf("startDPWiring: %v", err)
	}
	if svc == nil || ledger == nil {
		t.Fatal("startDPWiring returned a nil service or ledger")
	}
	if err := ledger.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}

func TestDPWiringRequiresAuthTokenWhenEnabled(t *testing.T) {
	setDPWiringEnv(t, t.TempDir(), "1000")
	t.Setenv("FL_AGGREGATOR_AUTH_TOKEN", "")
	t.Setenv(dpLedgerCreateEnv, "1")

	_, _, _, err := startDPWiring()
	if err == nil {
		t.Fatal("startDPWiring succeeded with DP enabled but no auth token")
	}
	if !strings.Contains(err.Error(), "FL_AGGREGATOR_AUTH_TOKEN") {
		t.Fatalf("error = %v, want auth-token guidance", err)
	}
}

func startTestServer(t *testing.T) (*httptest.Server, *dpwire.FileLedger) {
	t.Helper()
	svc, ledger, _, err := startDPWiring()
	if err != nil {
		t.Fatalf("startDPWiring: %v", err)
	}
	if svc == nil {
		t.Fatal("startDPWiring returned a nil service with a nil error")
	}
	mux := http.NewServeMux()
	registerDPWiring(mux, svc)
	server := httptest.NewServer(mux)
	t.Cleanup(func() {
		server.Close()
		_ = ledger.Close()
	})
	return server, ledger
}

const dpTestBatch = `{"release_id":"round-1","updates":[` +
	`{"node_id":"c1","grads":[3,0,0]},` +
	`{"node_id":"c2","grads":[0,4,0]},` +
	`{"node_id":"c3","grads":[0,0,0]},` +
	`{"node_id":"c4","grads":[0,0,0]}]}`

func doDPPost(t *testing.T, url, body, auth string) (int, map[string]any) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url+"/fl/dp/release", strings.NewReader(body))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if auth != "" {
		req.Header.Set("Authorization", "Bearer "+auth)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /fl/dp/release: %v", err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode response (status %d): %v", resp.StatusCode, err)
	}
	return resp.StatusCode, out
}

func TestDPWiringEndToEndReleaseMetricsAndAuth(t *testing.T) {
	dir := t.TempDir()
	setDPWiringEnv(t, dir, "1000")
	server, ledger := startTestServer(t)

	// The DP route uses the same bearer-token gate as the existing submit
	// route. Without the token it must not release.
	status, out := doDPPost(t, server.URL, dpTestBatch, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d body = %v, want 401", status, out)
	}
	if _, ok := out["vector"]; ok {
		t.Error("unauthenticated response carried a vector")
	}

	status, out = doDPPost(t, server.URL, dpTestBatch, "test-token")
	if status != http.StatusOK {
		t.Fatalf("authenticated status = %d body = %v, want 200", status, out)
	}
	vec, ok := out["vector"].([]any)
	if !ok || len(vec) != 3 {
		t.Fatalf("vector = %v, want 3 components", out["vector"])
	}
	for i, v := range vec {
		f, _ := v.(float64)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			t.Fatalf("vector[%d] = %v, want a finite released value", i, f)
		}
	}
	if out["selection"] != "none" {
		t.Errorf("selection = %v, want none", out["selection"])
	}
	if out["participation"].(float64) != 4 || out["input_count"].(float64) != 4 {
		t.Errorf("participation/input = %v/%v, want 4/4", out["participation"], out["input_count"])
	}
	snap, err := ledger.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if snap.Steps != 1 || snap.RecordCount != 1 {
		t.Fatalf("steps/records = %d/%d, want 1/1", snap.Steps, snap.RecordCount)
	}
	if len(ledger.Records()) != 1 || ledger.Records()[0].Seq != 1 {
		t.Fatalf("ledger records = %+v, want one seq-1 record", ledger.Records())
	}

	// Metrics are exposed on /metrics and describe the DP path only.
	resp, err := http.Get(server.URL + "/metrics")
	if err != nil {
		t.Fatalf("GET /metrics: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/metrics status = %d, want 200", resp.StatusCode)
	}
}

func TestDPWiringBudgetExhaustedEndToEnd(t *testing.T) {
	dir := t.TempDir()
	// One step costs RDP 5 plus the conversion floor; 1.5x RDP is enough
	// for one release and not two.
	budget := math.Log(1/1e-5)/9 + 1.5*5
	setDPWiringEnv(t, dir, strconv.FormatFloat(budget, 'g', -1, 64))
	server, ledger := startTestServer(t)

	if status, out := doDPPost(t, server.URL, dpTestBatch, "test-token"); status != http.StatusOK {
		t.Fatalf("first release status = %d body = %v, want 200", status, out)
	}
	status, out := doDPPost(t, server.URL, dpTestBatch, "test-token")
	if status != http.StatusConflict {
		t.Fatalf("second release status = %d body = %v, want 409", status, out)
	}
	if out["code"] != "budget_exhausted" {
		t.Errorf("code = %v, want budget_exhausted", out["code"])
	}
	if _, ok := out["vector"]; ok {
		t.Error("budget-exhausted response carried a vector")
	}
	if got := len(ledger.Records()); got != 1 {
		t.Fatalf("records = %d after a rejected release, want 1", got)
	}
}

func TestDPWiringLedgerPersistsAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	budget := "1000"
	setDPWiringEnv(t, dir, budget)

	server, ledger := startTestServer(t)
	if status, out := doDPPost(t, server.URL, dpTestBatch, "test-token"); status != http.StatusOK {
		t.Fatalf("first release status = %d body = %v", status, out)
	}
	if err := ledger.Close(); err != nil {
		t.Fatalf("close first ledger: %v", err)
	}
	server.Close()

	// Reopen the same durable file with a fresh process-equivalent service.
	setDPWiringEnv(t, dir, budget)
	server2, ledger2 := startTestServer(t)
	defer server2.Close()
	defer ledger2.Close()

	status, out := doDPPost(t, server2.URL, dpTestBatch, "test-token")
	if status != http.StatusOK {
		t.Fatalf("second release after restart status = %d body = %v", status, out)
	}
	if out["record_seq"].(float64) != 2 || out["steps"].(float64) != 2 {
		t.Errorf("record_seq/steps = %v/%v after restart, want 2/2", out["record_seq"], out["steps"])
	}
	if got := len(ledger2.Records()); got != 2 {
		t.Errorf("records after restart = %d, want 2", got)
	}
}

func TestDPWiringFailsClosedOnRunConfigChange(t *testing.T) {
	dir := t.TempDir()
	setDPWiringEnv(t, dir, "1000")

	server, ledger := startTestServer(t)
	if status, out := doDPPost(t, server.URL, dpTestBatch, "test-token"); status != http.StatusOK {
		t.Fatalf("first release status = %d body = %v", status, out)
	}
	if err := ledger.Close(); err != nil {
		t.Fatalf("close first ledger: %v", err)
	}
	server.Close()

	// Reuse the ledger with a changed roster: the run hash in the header
	// must reject it instead of composing a different query under the old
	// budget.
	t.Setenv(dpRosterEnv, "c1,c2,c3,c5")
	if _, _, _, err := startDPWiring(); err == nil {
		t.Fatal("startup with a changed roster unexpectedly succeeded")
	}

	// The same roster still starts, so the failure is the run binding, not
	// the ledger file or lock.
	t.Setenv(dpRosterEnv, "c1,c2,c3,c4")
	again, againLedger, _, err := startDPWiring()
	if err != nil {
		t.Fatalf("start with the original roster: %v", err)
	}
	defer againLedger.Close()
	if again == nil {
		t.Fatal("startDPWiring returned a nil service with a nil error")
	}
}

func TestDPWiringRejectsMultiKrumSelectionEndToEnd(t *testing.T) {
	dir := t.TempDir()
	setDPWiringEnv(t, dir, "1000")
	server, ledger := startTestServer(t)

	body := `{"release_id":"round-1","selection":"multi-krum","updates":[` +
		`{"node_id":"c1","grads":[1,0,0]},` +
		`{"node_id":"c2","grads":[0,1,0]},` +
		`{"node_id":"c3","grads":[0,0,1]},` +
		`{"node_id":"c4","grads":[0,0,0]}]}`
	status, out := doDPPost(t, server.URL, body, "test-token")
	if status != http.StatusBadRequest {
		t.Fatalf("status = %d body = %v, want 400", status, out)
	}
	if out["code"] != "data_dependent_selection" {
		t.Errorf("code = %v, want data_dependent_selection", out["code"])
	}
	if _, ok := out["vector"]; ok {
		t.Error("rejected Multi-Krum request carried a vector")
	}
	if got := len(ledger.Records()); got != 0 {
		t.Fatalf("records = %d after a rejected Multi-Krum request, want 0", got)
	}
}

func TestDPWiringFailsClosedOnCorruptLedger(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ledger.jsonl"), []byte("not a ledger\n"), 0o600); err != nil {
		t.Fatalf("write corrupt ledger: %v", err)
	}
	setDPWiringEnv(t, dir, "1000")
	if _, _, _, err := startDPWiring(); err == nil {
		t.Fatal("startDPWiring accepted a corrupt ledger; it must fail closed")
	}
}

func TestDPWiringDisabledKeepsExistingBehavior(t *testing.T) {
	t.Setenv(dpEnabledEnv, "0")
	t.Setenv(dpLedgerEnv, filepath.Join(t.TempDir(), "ledger.jsonl"))
	svc, ledger, cfg, err := startDPWiring()
	if err != nil {
		t.Fatalf("startDPWiring with the feature disabled: %v", err)
	}
	if svc != nil || ledger != nil || cfg.Enabled {
		t.Fatalf("disabled wiring returned svc=%v ledger=%v enabled=%v", svc, ledger, cfg.Enabled)
	}
}

func TestDPWiringFailsClosedOnMissingRequiredConfig(t *testing.T) {
	t.Setenv(dpEnabledEnv, "1")
	t.Setenv(dpLedgerEnv, filepath.Join(t.TempDir(), "ledger.jsonl"))
	t.Setenv(dpRosterEnv, "")
	t.Setenv(dpDimEnv, "3")
	t.Setenv(dpClipEnv, "1")
	t.Setenv(dpNoiseEnv, "1")
	t.Setenv(dpBudgetEnv, "1000")
	if _, _, _, err := startDPWiring(); err == nil {
		t.Fatal("startDPWiring accepted an empty roster; it must fail closed")
	}
}
