// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

// Only a stop with a number beyond the known one is new.
func TestNewSince(t *testing.T) {
	t.Parallel()

	var known, unknown worker.Stop

	known.Number = 2
	answer := worker.Answer{
		Replaced: false,
		Control:  2,
		Stops:    []worker.Stop{unknown, known},
		Reserved: nil,
	}

	if !answer.NewSince(0) || !answer.NewSince(1) || answer.NewSince(2) {
		t.Error("wrong answer about what's new")
	}
}
