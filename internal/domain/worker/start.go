// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import "time"

// Phase is how far a start is on its worker.
type Phase string

// A start passes through these in order, and can skip any of them.
const (
	Preparing Phase = "preparing"
	Starting  Phase = "starting"
	Running   Phase = "running"
	Ending    Phase = "ending"
)

// StartReport is one start in a worker's report.
type StartReport struct {
	ID          string
	Reservation uint64
	Phase       Phase
	// StartedAt is when the main process started. It's zero until that's known.
	StartedAt time.Time
	// Progress grows while the preparation gets further. It's nil without one.
	Progress *int64
}
