// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

func TestReservable(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		var (
			start domain.StartRecord
			job   workloads.WorkloadRecord
		)

		now := time.Unix(10, 0).UTC()
		start.State = rapid.SampledFrom([]workloads.StartState{
			workloads.StartHeld, workloads.StartWaiting, workloads.StartReserved,
			workloads.StartWithdrawn, workloads.StartClaimed, workloads.StartEnded,
		}).Draw(trial, "start state")
		retry := rapid.IntRange(-1, 1).Draw(trial, "retry")
		start.RetryAfter = now.Add(time.Duration(retry) * time.Second)
		stopped := rapid.Bool().Draw(trial, "stop")

		if stopped {
			start.StopRequestedAt = now
		}

		job.State = rapid.SampledFrom([]workloads.State{
			workloads.WorkloadWaiting, workloads.WorkloadTerminating, workloads.WorkloadExited,
		}).Draw(trial, "workload state")
		job.WorkerID = rapid.SampledFrom([]string{"", "w", "x"}).Draw(trial, "workload worker")
		terminating := rapid.Bool().Draw(trial, "termination requested")

		if terminating {
			job.TerminationRequestedAt = now
		}

		want := !stopped && !terminating && job.State != workloads.WorkloadTerminating &&
			job.WorkerID != "x" &&
			(start.State == workloads.StartWaiting || start.State == workloads.StartWithdrawn && retry <= 0)

		if got := domain.Reservable(job, start, "w", now); got != want {
			trial.Fatalf("reservable got %t, want %t", got, want)
		}
	})
}

func TestReservableWorkerMatch(t *testing.T) {
	t.Parallel()

	var (
		start domain.StartRecord
		job   workloads.WorkloadRecord
	)

	now := time.Unix(10, 0).UTC()
	start.State = workloads.StartWaiting
	job.State, job.WorkerID = workloads.WorkloadExited, "w"

	if !domain.Reservable(job, start, "w", now) {
		t.Error("expected matching worker to be reservable")
	}

	if domain.Reservable(job, start, "x", now) {
		t.Error("expected other worker not to be reservable")
	}
}

func TestReservableStart(t *testing.T) {
	t.Parallel()

	instant, unset := now(), time.Time{}
	for _, test := range []struct {
		name       string
		state      workloads.StartState
		retryAfter time.Time
		stop       time.Time
		terminate  time.Time
		want       bool
	}{
		{"waiting without a worker", workloads.StartWaiting, unset, unset, unset, true},
		{"withdrawn at retry time", workloads.StartWithdrawn, instant, unset, unset, true},
		{"withdrawn before retry time", workloads.StartWithdrawn, instant.Add(time.Second), unset, unset, false},
		{"already reserved", workloads.StartReserved, unset, unset, unset, false},
		{"stop requested", workloads.StartWaiting, unset, instant, unset, false},
		{"termination requested", workloads.StartWaiting, unset, unset, instant, false},
	} {
		var (
			start domain.StartRecord
			job   workloads.WorkloadRecord
		)

		start.State, start.RetryAfter, start.StopRequestedAt = test.state, test.retryAfter, test.stop
		job.State, job.TerminationRequestedAt = workloads.WorkloadWaiting, test.terminate

		if got := domain.Reservable(job, start, "w", instant); got != test.want {
			t.Errorf("%s: reservable = %t, want %t", test.name, got, test.want)
		}
	}
}
