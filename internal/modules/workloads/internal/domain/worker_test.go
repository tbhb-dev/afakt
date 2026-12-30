// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// Each worker has a task queue of its own.
func TestPollQueue(t *testing.T) {
	t.Parallel()

	if got := domain.PollQueue("worker_1"); got != "workloads/worker_1" {
		t.Errorf("got %s", got)
	}
}
