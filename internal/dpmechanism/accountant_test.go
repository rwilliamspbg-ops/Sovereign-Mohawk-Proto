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

package dpmechanism

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

func TestAccountantRecordsAndChecksBudget(t *testing.T) {
	acct, err := NewAccountant(20, 1e-5, 10)
	if err != nil {
		t.Fatalf("NewAccountant: %v", err)
	}
	// sigma=2, sensitivity=1: RDP per step is 10*1/(2*4)=1.25.
	// After 14 steps the converted total is 14*1.25 + ln(1e5)/9 = 18.78 < 20;
	// the 15th step is 20.03 > 20 and must be rejected without mutation.
	for i := 0; i < 14; i++ {
		if err := acct.RecordGaussian(1, 2); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	if got := acct.Steps(); got != 14 {
		t.Fatalf("Steps = %d, want 14", got)
	}
	if err := acct.RecordGaussian(1, 2); err == nil {
		t.Fatal("expected the 15th step to exhaust the budget")
	}
	if got := acct.Steps(); got != 14 {
		t.Fatalf("failed step advanced the ledger: Steps = %d, want 14", got)
	}
	if err := acct.Check(); err != nil {
		t.Fatalf("Check after a rejected over-budget step: %v", err)
	}
}

func TestAccountantMatchesExistingAccountant(t *testing.T) {
	existing := internal.NewRDPAccountant(100, 1e-5)
	existing.Alpha = 10
	acct, err := NewAccountant(100, 1e-5, 10)
	if err != nil {
		t.Fatalf("NewAccountant: %v", err)
	}
	for i := 0; i < 10; i++ {
		if err := existing.RecordGaussianStepRDPWithSensitivity(2, 1); err != nil {
			t.Fatalf("existing step %d: %v", i, err)
		}
		if err := acct.RecordGaussian(1, 2); err != nil {
			t.Fatalf("new step %d: %v", i, err)
		}
	}
	if got, want := acct.Epsilon(), existing.GetCurrentEpsilon(); math.Abs(got-want) > 1e-12 {
		t.Fatalf("epsilon = %g, existing accountant = %g", got, want)
	}
}

type errorMechanism struct{}

func (errorMechanism) RDP(float64) (float64, error) {
	return 0, fmt.Errorf("intentional mechanism failure")
}

type infMechanism struct{}

func (infMechanism) RDP(float64) (float64, error) {
	return math.Inf(1), nil
}

type negMechanism struct{}

func (negMechanism) RDP(float64) (float64, error) {
	return -1, nil
}

func TestAccountantRejectsInvalidMechanisms(t *testing.T) {
	acct, err := NewAccountant(100, 1e-5, 10)
	if err != nil {
		t.Fatalf("NewAccountant: %v", err)
	}
	if err := acct.Record(nil); err == nil {
		t.Error("Record(nil) = nil error, want rejection")
	}
	if err := acct.Record(errorMechanism{}); err == nil {
		t.Error("Record(error mechanism) = nil error, want rejection")
	}
	if err := acct.Record(infMechanism{}); err == nil {
		t.Error("Record(infinite RDP) = nil error, want rejection")
	}
	if err := acct.Record(negMechanism{}); err == nil {
		t.Error("Record(negative RDP) = nil error, want rejection")
	}
	if got := acct.Steps(); got != 0 {
		t.Fatalf("rejected mechanisms advanced the ledger: Steps = %d", got)
	}
}

func TestAccountantConcurrentDoesNotOverbook(t *testing.T) {
	acct, err := NewAccountant(20, 1e-5, 10)
	if err != nil {
		t.Fatalf("NewAccountant: %v", err)
	}
	// sigma=2 gives 1.25 RDP per step; 14 steps fit below 20, the 15th does not.
	const callers = 200
	start := make(chan struct{})
	errs := make(chan error, callers)
	successes := make(chan struct{}, callers)
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if err := acct.RecordGaussian(1, 2); err != nil {
				if !strings.Contains(err.Error(), "budget exhausted") {
					errs <- err
				}
				return
			}
			successes <- struct{}{}
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	close(successes)

	if got := len(successes); got != 14 {
		t.Fatalf("concurrent successes = %d, want exactly 14 (the budget fit)", got)
	}
	if got := acct.Steps(); got != 14 {
		t.Fatalf("Steps = %d, want 14", got)
	}
	for err := range errs {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestAccountantConcurrentRecords(t *testing.T) {
	acct, err := NewAccountant(1000, 1e-5, 10)
	if err != nil {
		t.Fatalf("NewAccountant: %v", err)
	}
	const workers, perWorker = 20, 25
	var wg sync.WaitGroup
	errs := make(chan error, workers*perWorker)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < perWorker; i++ {
				if err := acct.RecordGaussian(1, 2); err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent RecordGaussian: %v", err)
	}
	if got := acct.Steps(); got != workers*perWorker {
		t.Fatalf("Steps = %d, want %d", got, workers*perWorker)
	}
}
