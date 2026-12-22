package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAggregateHandler_RequiresAuthWhenConfigured(t *testing.T) {
	t.Setenv("AGGREGATOR_AUTH_TOKEN", "token-123")
	req := httptest.NewRequest(http.MethodPost, "/aggregate", strings.NewReader(`[{"id":"n1","value":1}]`))
	rr := httptest.NewRecorder()

	aggregateHandler(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
}

func TestAggregateHandler_AcceptsValidBearerToken(t *testing.T) {
	t.Setenv("AGGREGATOR_AUTH_TOKEN", "token-123")
	t.Setenv("AGGREGATOR_TOTAL_NODES", "101")
	t.Setenv("AGGREGATOR_MALICIOUS_NODES", "40")
	req := httptest.NewRequest(http.MethodPost, "/aggregate", strings.NewReader(updatesJSON(101, 1)))
	req.Header.Set("Authorization", "Bearer token-123")
	rr := httptest.NewRecorder()

	aggregateHandler(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestAggregateHandler_RejectsOversizedBody(t *testing.T) {
	t.Setenv("AGGREGATOR_TOTAL_NODES", "101")
	t.Setenv("AGGREGATOR_MALICIOUS_NODES", "40")
	pad := strings.Repeat("a", int(maxRequestBodyBytes)+1024)
	body := `[{"id":"n1","value":1,"pad":"` + pad + `"}]`
	req := httptest.NewRequest(http.MethodPost, "/aggregate", strings.NewReader(body))
	rr := httptest.NewRecorder()

	aggregateHandler(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for oversized payload, got %d", rr.Code)
	}
}

func TestAggregateHandler_FailsWhenFormalByzantineInputsMissing(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/aggregate", strings.NewReader(`[{"id":"n1","value":1}]`))
	rr := httptest.NewRecorder()

	aggregateHandler(rr, req)

	if rr.Code != http.StatusFailedDependency {
		t.Fatalf("expected 424 when formal check inputs are missing, got %d", rr.Code)
	}
}

func TestAggregateHandler_FailsWhenFormalByzantineCheckFails(t *testing.T) {
	t.Setenv("AGGREGATOR_TOTAL_NODES", "10")
	t.Setenv("AGGREGATOR_MALICIOUS_NODES", "6")
	req := httptest.NewRequest(http.MethodPost, "/aggregate", strings.NewReader(`[{"id":"n1","value":1}]`))
	rr := httptest.NewRecorder()

	aggregateHandler(rr, req)

	if rr.Code != http.StatusFailedDependency {
		t.Fatalf("expected 424 for formal check failure, got %d", rr.Code)
	}
}

func TestAggregateHandler_PassesWhenFormalByzantineCheckPasses(t *testing.T) {
	t.Setenv("AGGREGATOR_TOTAL_NODES", "101")
	t.Setenv("AGGREGATOR_MALICIOUS_NODES", "40")
	req := httptest.NewRequest(http.MethodPost, "/aggregate", strings.NewReader(updatesJSON(101, 1)))
	rr := httptest.NewRecorder()

	aggregateHandler(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func updatesJSON(n int, value float64) string {
	parts := make([]string, n)
	for i := range parts {
		parts[i] = fmt.Sprintf(`{"id":"n%d","value":%v}`, i, value)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func postAggregate(t *testing.T, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/aggregate", strings.NewReader(body))
	rr := httptest.NewRecorder()
	aggregateHandler(rr, req)
	return rr
}

func TestAggregateHandler_RejectsEmptyUpdates(t *testing.T) {
	t.Setenv("AGGREGATOR_TOTAL_NODES", "101")
	t.Setenv("AGGREGATOR_MALICIOUS_NODES", "40")
	if rr := postAggregate(t, `[]`); rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty updates, got %d", rr.Code)
	}
}

func TestAggregateHandler_RejectsCountMismatch(t *testing.T) {
	// Regression (#685): 1 update must not pass under an n=101 configuration.
	t.Setenv("AGGREGATOR_TOTAL_NODES", "101")
	t.Setenv("AGGREGATOR_MALICIOUS_NODES", "40")
	rr := postAggregate(t, `[{"id":"n1","value":1}]`)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for count mismatch, got %d", rr.Code)
	}
	var resp map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("response not strict JSON: %v", err)
	}
	if resp["formal_check_pass"] != false {
		t.Fatalf("formal_check_pass must be false, got %v", resp["formal_check_pass"])
	}
}

func TestAggregateHandler_RejectsDuplicateIDs(t *testing.T) {
	t.Setenv("AGGREGATOR_TOTAL_NODES", "2")
	t.Setenv("AGGREGATOR_MALICIOUS_NODES", "0")
	body := `[{"id":"n1","value":1},{"id":"n1","value":2}]`
	if rr := postAggregate(t, body); rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for duplicate ids, got %d", rr.Code)
	}
}

func TestAggregateHandler_KrumUnavailableIsNullNotZero(t *testing.T) {
	t.Setenv("AGGREGATOR_TOTAL_NODES", "3")
	t.Setenv("AGGREGATOR_MALICIOUS_NODES", "0")
	rr := postAggregate(t, updatesJSON(3, 2))
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["krum_available"] != false || resp["krum_mean"] != nil {
		t.Fatalf("krum_mean must be null when unavailable, got %v", resp["krum_mean"])
	}
	if resp["plain_mean"] != nil {
		t.Fatalf("plain_mean must be null unless AGGREGATOR_EXPOSE_PLAIN_MEAN=1, got %v", resp["plain_mean"])
	}
}

func TestAggregateHandler_PlainMeanOnlyWhenExposed(t *testing.T) {
	t.Setenv("AGGREGATOR_TOTAL_NODES", "5")
	t.Setenv("AGGREGATOR_MALICIOUS_NODES", "1")
	t.Setenv("AGGREGATOR_EXPOSE_PLAIN_MEAN", "1")
	rr := postAggregate(t, updatesJSON(5, 2))
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["plain_mean"] != 2.0 || resp["plain_mean_robust"] != false {
		t.Fatalf("plain_mean=2 labelled non-robust expected, got %v/%v",
			resp["plain_mean"], resp["plain_mean_robust"])
	}
	if resp["krum_available"] != true || resp["krum_mean"] == nil {
		t.Fatalf("krum aggregate expected, got %v", resp["krum_mean"])
	}
}
