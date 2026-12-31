// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// The worker's row has run 2. A removed worker gets nothing, whatever its run.
func TestAskerRefusal(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name    string
		removed bool
		run     int64
		want    error
	}{
		{"the row's run", false, 2, nil},
		{"a run that hasn't reported yet", false, 3, nil},
		{"an older run", false, 1, workloads.ErrRunSuperseded},
		{"a removed worker", true, 2, workloads.ErrClaimRefused},
		{"a removed worker with an older run", true, 1, workloads.ErrClaimRefused},
	} {
		worker := held(workloads.InstanceClaimed).worker
		worker.Removed = test.removed

		got := domain.AskerRefusal(worker, test.run)
		if !errors.Is(got, test.want) {
			t.Errorf("%s: got %v, want %v", test.name, got, test.want)
		}
	}
}

func TestVouchRefusal(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name   string
		state  workloads.InstanceState
		worker string
		want   error
	}{
		{"its claimed instance", workloads.InstanceClaimed, "w", nil},
		{"another's claimed instance", workloads.InstanceClaimed, "x", workloads.ErrClaimRefused},
		{"its ended instance", workloads.InstanceEnded, "w", workloads.ErrInstanceEnded},
		{"another's ended instance", workloads.InstanceEnded, "x", workloads.ErrClaimRefused},
		{"its reservation", workloads.InstanceReserved, "w", workloads.ErrClaimRefused},
		{"its withdrawn reservation", workloads.InstanceWithdrawn, "w", workloads.ErrClaimRefused},
	} {
		instance := held(test.state).instance

		got := domain.VouchRefusal(instance, test.worker)
		if !errors.Is(got, test.want) {
			t.Errorf("%s: got %v, want %v", test.name, got, test.want)
		}
	}
}
