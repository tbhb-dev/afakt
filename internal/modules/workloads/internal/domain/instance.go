// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// InstanceRecord is an instance with what only the server keeps of it. A store reads one
// under its lock, and writes what a rule returns.
type InstanceRecord struct {
	workloads.Instance

	// Number counts the instances of the workload from 1, and never changes. Only
	// the tokens of an instance show it.
	Number int64
	// ReservationControl is the worker control number assigned to the offer.
	ReservationControl int64

	// ClaimRun and ClaimControl are the run and the control number of the claim,
	// and Deadline is when its command has to end. All are zero without them.
	ClaimRun, ClaimControl int64
	Deadline               time.Time
	// StopControl is the control number of a claimed instance's stop, and Grace is
	// the time between StopSignal and KILL. Grace is nil without one.
	StopControl int64
	Grace       *time.Duration
	// StopSignal is what the main process gets first at that stop.
	//exhaustruct:optional
	StopSignal workloads.Signal
	// CreationMarker says whether there was a marker for the creation of the
	// virtual machine. It's nil while nobody knows.
	CreationMarker *bool
	// ListedReservation is the reservation that the worker's reports have listed.
	// Progress is how far its preparation got, and ProgressedAt is when it last
	// got further.
	ListedReservation int64
	Progress          *int64
	ProgressedAt      time.Time
}

// Receipt is what the claim of the instance got, and what each repetition gets.
func (s InstanceRecord) Receipt() workloads.Receipt {
	return workloads.Receipt{
		Control:      s.ClaimControl,
		Run:          s.ClaimRun,
		ClaimedAt:    s.ClaimedAt,
		Deadline:     s.Deadline,
		ExpiresAt:    time.Time{},
		Stopped:      !s.StopRequestedAt.IsZero(),
		Command:      nil,
		LLMProfile:   "",
		StdinContent: nil,
	}
}

// WorkerRow is what a change of an instance reads of its worker.
type WorkerRow struct {
	ID, Name string
	// Run and Sequence are those of the latest saved report.
	Run, Sequence int64
	// Control is the newest number in the worker's control sequence.
	Control    int64
	Removed    bool
	ReportedAt time.Time
}
