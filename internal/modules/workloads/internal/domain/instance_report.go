// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"cmp"
	"slices"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// CoveredBy says whether a report that leaves an instance out says that it's gone:
// the list is complete, and the control number that it repeats covers the claim.
// A report from before the claim says nothing about it.
func CoveredBy(instance InstanceRecord, report workloads.Report) bool {
	return instance.State == workloads.InstanceClaimed && report.Complete &&
		report.Control != nil &&
		instance.ClaimControl > 0 &&
		instance.ClaimControl <= *report.Control
}

// ApplyEntry returns a reserved or claimed instance with what a report's entry says
// about it, and whether that changes it. An entry with another reservation says
// nothing.
//
// Of a reserved instance, it records that the worker lists it, and the time if its
// preparation got further: a number that doesn't grow doesn't count. Of a claimed
// one, it keeps the first time that the worker gives for the main process.
func ApplyEntry(
	instance InstanceRecord, entry workloads.InstanceReport, now time.Time,
) (InstanceRecord, bool) {
	if entry.Reservation != instance.Reservation {
		return instance, false
	}

	switch instance.State {
	case workloads.InstanceReserved:
		if instance.ListedReservation == instance.Reservation &&
			number(entry.Progress) <= number(instance.Progress) {
			return instance, false
		}

		instance.ListedReservation, instance.Progress = instance.Reservation, entry.Progress
		instance.ProgressedAt = now

		return instance, true
	case workloads.InstanceClaimed:
		if entry.StartedAt.IsZero() || !instance.StartedAt.IsZero() {
			return instance, false
		}

		instance.StartedAt = entry.StartedAt

		return instance, true
	case workloads.InstanceHeld, workloads.InstanceWaiting, workloads.InstanceWithdrawn,
		workloads.InstanceEnded:
	}

	return instance, false
}

// number counts a preparation without one below every number.
func number(progress *int64) int64 {
	if progress == nil {
		return -1
	}

	return *progress
}

// AnswerOffers returns the worker's outstanding reservations.
func AnswerOffers(open []InstanceRecord) []workloads.Offer {
	var offers []workloads.Offer

	for _, instance := range open {
		if instance.State == workloads.InstanceReserved && instance.StopRequestedAt.IsZero() {
			offers = append(
				offers,
				workloads.Offer{
					InstanceID:  instance.ID,
					Reservation: instance.Reservation,
					Number:      instance.ReservationControl,
				},
			)
		}
	}

	return offers
}

// AnswerStops returns the stops of an answer to a report: every pending stop of
// the worker's reserved and claimed instances, in the order of their numbers, and a
// stop for each entry that isn't one of them with its reservation, so that the
// worker removes only that virtual machine.
func AnswerStops(open []InstanceRecord, entries []workloads.InstanceReport) []workloads.Stop {
	var stops []workloads.Stop

	for _, instance := range open {
		if instance.StopRequestedAt.IsZero() {
			continue
		}

		stop := workloads.Stop{
			InstanceID:  instance.ID,
			Reservation: instance.Reservation,
			Number:      instance.StopControl,
			Reason:      instance.StopReason,
			Signal:      cmp.Or(instance.StopSignal, workloads.Terminate),
			Grace:       workloads.DefaultTerminationGrace,
			Unknown:     false,
		}
		if instance.Grace != nil {
			stop.Grace = *instance.Grace
		}

		stops = append(stops, stop)
	}

	slices.SortStableFunc(
		stops,
		func(a, b workloads.Stop) int { return cmp.Compare(a.Number, b.Number) },
	)

	for _, entry := range entries {
		current := slices.ContainsFunc(open, func(instance InstanceRecord) bool {
			return instance.ID == entry.ID && instance.Reservation == entry.Reservation
		})
		stop := workloads.Stop{
			InstanceID: entry.ID, Reservation: entry.Reservation, Number: 0,
			Reason: UnknownInstance, Signal: workloads.Terminate,
			Grace: workloads.DefaultTerminationGrace, Unknown: true,
		}

		if !current && !slices.Contains(stops, stop) {
			stops = append(stops, stop)
		}
	}

	return stops
}
