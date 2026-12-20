package main

import (
	"os"
	"strings"
	"testing"
)

// TestShippedDefaultsFailClosedGuards pins the deployment defaults that make
// the fail-closed collector reachable: compose/helm must set Multi-Krum f > 0
// and point the replay guard at a persistent location, and the federated
// router must not opt into insecure dev quotes by default.
func TestShippedDefaultsFailClosedGuards(t *testing.T) {
	compose, err := os.ReadFile("../../docker-compose.yml")
	if err != nil {
		t.Fatalf("read docker-compose.yml: %v", err)
	}
	composeText := string(compose)
	for _, want := range []string{
		"MOHAWK_LIVE_MULTIKRUM_F=${MOHAWK_LIVE_MULTIKRUM_F:-3}",
		"MOHAWK_ORCH_STATE_DIR=/var/lib/mohawk/orchestrator-state",
		"./data/orchestrator-state:/var/lib/mohawk/orchestrator-state",
		"MOHAWK_ROUTER_ALLOW_INSECURE_DEV_QUOTES=${MOHAWK_ROUTER_ALLOW_INSECURE_DEV_QUOTES:-false}",
	} {
		if !strings.Contains(composeText, want) {
			t.Errorf("docker-compose.yml is missing %q", want)
		}
	}

	values, err := os.ReadFile("../../helm/sovereign-mohawk/values.yaml")
	if err != nil {
		t.Fatalf("read helm values.yaml: %v", err)
	}
	valuesText := string(values)
	for _, want := range []string{
		`MOHAWK_LIVE_MULTIKRUM_F: "3"`,
		`MOHAWK_ORCH_STATE_DIR: "{{ .Values.orchestrator.persistence.mountPath }}/replay"`,
	} {
		if !strings.Contains(valuesText, want) {
			t.Errorf("helm values.yaml is missing %q", want)
		}
	}
}
