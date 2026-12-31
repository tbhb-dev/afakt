// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads_test

import (
	"net/http"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/identity"
)

// A workload must not outlive the token that its supervisor starts with while no
// supervisor renews its token.
func TestWorkloadLifetimeFitsToken(t *testing.T) {
	t.Parallel()

	answer, created := create(t, "")
	if answer.Code != http.StatusCreated {
		t.Fatalf("status %d, body %s", answer.Code, answer.Body)
	}

	if got := (<-created).TTL; got <= 0 || got > identity.WorkloadAPITokenLifetime {
		t.Errorf("workload lifetime %v exceeds workload API token lifetime %v",
			got, identity.WorkloadAPITokenLifetime)
	}
}
