// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

// Only a stop with a number beyond the stored one is new, and only to a worker
// that stores one.
func TestNewSince(t *testing.T) {
	t.Parallel()

	var known, unknown worker.Stop

	known.Number = 2
	answer := worker.Answer{Replaced: false, Control: 2, Stops: []worker.Stop{unknown, known}}

	if answer.NewSince(nil) || !answer.NewSince(new(int64(1))) || answer.NewSince(new(int64(2))) {
		t.Error("wrong answer about what's new")
	}
}
