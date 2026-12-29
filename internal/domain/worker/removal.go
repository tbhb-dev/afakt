// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"errors"
	"fmt"
)

// MaxListedWorkloads is how many workloads of a worker an answer names at most.
const MaxListedWorkloads = 50

// HeldWorkload is a workload that the server still has on a worker. Its name can
// be empty.
type HeldWorkload struct{ ID, Name, State string }

// Held is what the server still has on a worker. Total counts every workload,
// also those that Workloads leaves out.
type Held struct {
	Workloads []HeldWorkload
	Total     int
}

// ErrHasWorkloads means that the server still has workloads on the worker.
var ErrHasWorkloads = errors.New("the worker still has workloads")

// HasWorkloadsError refuses to remove a worker that the server still has
// workloads on.
type HasWorkloadsError struct{ Held Held }

func (e *HasWorkloadsError) Error() string {
	return fmt.Sprintf("%s: %d", ErrHasWorkloads, e.Held.Total)
}

// Unwrap makes the error an [ErrHasWorkloads].
func (e *HasWorkloadsError) Unwrap() error { return ErrHasWorkloads }
