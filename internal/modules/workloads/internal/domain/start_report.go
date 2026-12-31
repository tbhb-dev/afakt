// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"cmp"
	"slices"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// CoveredBy says whether a report that leaves a start out says that it's gone:
// the list is complete, and the control number that it repeats covers the claim.
// A report from before the claim says nothing about it.
func CoveredBy(start StartRecord, report workloads.Report) bool {
	return start.State == workloads.StartClaimed && report.Complete && report.Control != nil &&
		start.ClaimControl > 0 && start.ClaimControl <= *report.Control
}

// ApplyEntry returns a reserved or claimed start with what a report's entry says
// about it, and whether that changes it. An entry with another reservation says
// nothing.
//
// Of a reserved start, it records that the worker lists it, and the time if its
// preparation got further: a number that doesn't grow doesn't count. Of a claimed
// one, it keeps the first time that the worker gives for the main process.
func ApplyEntry(
	start StartRecord, entry workloads.StartReport, now time.Time,
) (StartRecord, bool) {
	if entry.Reservation != start.Reservation {
		return start, false
	}

	switch start.State {
	case workloads.StartReserved:
		if start.ListedReservation == start.Reservation &&
			number(entry.Progress) <= number(start.Progress) {
			return start, false
		}

		start.ListedReservation, start.Progress = start.Reservation, entry.Progress
		start.ProgressedAt = now

		return start, true
	case workloads.StartClaimed:
		if entry.StartedAt.IsZero() || !start.StartedAt.IsZero() {
			return start, false
		}

		start.StartedAt = entry.StartedAt

		return start, true
	case workloads.StartHeld, workloads.StartWaiting, workloads.StartWithdrawn,
		workloads.StartEnded:
	}

	return start, false
}

// number counts a preparation without one below every number.
func number(progress *int64) int64 {
	if progress == nil {
		return -1
	}

	return *progress
}

// AnswerOffers returns the worker's outstanding reservations.
func AnswerOffers(open []StartRecord) []workloads.Offer {
	var offers []workloads.Offer

	for _, start := range open {
		if start.State == workloads.StartReserved && start.StopRequestedAt.IsZero() {
			offers = append(
				offers,
				workloads.Offer{
					StartID:     start.ID,
					Reservation: start.Reservation,
					Number:      start.ReservationControl,
				},
			)
		}
	}

	return offers
}

// AnswerStops returns the stops of an answer to a report: every pending stop of
// the worker's reserved and claimed starts, in the order of their numbers, and a
// stop for each entry that isn't one of them with its reservation, so that the
// worker removes only that virtual machine.
func AnswerStops(open []StartRecord, entries []workloads.StartReport) []workloads.Stop {
	var stops []workloads.Stop

	for _, start := range open {
		if start.StopRequestedAt.IsZero() {
			continue
		}

		stop := workloads.Stop{
			StartID: start.ID, Reservation: start.Reservation, Number: start.StopControl,
			Reason: start.StopReason, Signal: cmp.Or(start.StopSignal, workloads.Terminate),
			Grace: workloads.DefaultTerminationGrace, Unknown: false,
		}
		if start.Grace != nil {
			stop.Grace = *start.Grace
		}

		stops = append(stops, stop)
	}

	slices.SortStableFunc(
		stops,
		func(a, b workloads.Stop) int { return cmp.Compare(a.Number, b.Number) },
	)

	for _, entry := range entries {
		current := slices.ContainsFunc(open, func(start StartRecord) bool {
			return start.ID == entry.ID && start.Reservation == entry.Reservation
		})
		stop := workloads.Stop{
			StartID: entry.ID, Reservation: entry.Reservation, Number: 0,
			Reason: UnknownStart, Signal: workloads.Terminate,
			Grace: workloads.DefaultTerminationGrace, Unknown: true,
		}

		if !current && !slices.Contains(stops, stop) {
			stops = append(stops, stop)
		}
	}

	return stops
}
