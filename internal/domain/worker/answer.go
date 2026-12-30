// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import "time"

// UnknownStart is the reason of a stop for an entry that the server doesn't
// know, so that the worker removes only that virtual machine.
const UnknownStart = "unknown"

// Answer is what the server says to a report.
type Answer struct {
	// Replaced says that a newer report has taken this one's place. The answer
	// then says nothing, and the worker leaves its stored control number.
	Replaced bool
	// Control is the newest control number of the worker.
	Control int64
	Stops   []Stop
	// Reserved has the starts that the worker has to claim.
	Reserved []Offer
}

// Offer is a start that's reserved for a worker, with its reservation.
type Offer struct {
	StartID     string
	Reservation uint64
}

// Stop tells a worker to stop one start with one reservation.
type Stop struct {
	StartID     string
	Reservation uint64
	// Number is the stop's control number. It's zero for a start that the server
	// doesn't know.
	Number int64
	Reason string
	Grace  time.Duration
	// Unknown says that the server doesn't know of this start and reservation.
	Unknown bool
}

// NewSince says whether a stop is newer than the control number that the worker
// knows of.
func (a Answer) NewSince(control int64) bool {
	for _, stop := range a.Stops {
		if stop.Number > control {
			return true
		}
	}

	return false
}
