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
			instance domain.InstanceRecord
			job      workloads.WorkloadRecord
		)

		now := time.Unix(10, 0).UTC()
		instance.State = rapid.SampledFrom([]workloads.InstanceState{
			workloads.InstanceHeld, workloads.InstanceWaiting, workloads.InstanceReserved,
			workloads.InstanceWithdrawn, workloads.InstanceClaimed, workloads.InstanceEnded,
		}).Draw(trial, "instance state")
		retry := rapid.IntRange(-1, 1).Draw(trial, "retry")
		instance.RetryAfter = now.Add(time.Duration(retry) * time.Second)
		stopped := rapid.Bool().Draw(trial, "stop")

		if stopped {
			instance.StopRequestedAt = now
		}

		job.Phase = rapid.SampledFrom([]workloads.WorkloadPhase{
			workloads.WorkloadActive, workloads.WorkloadTerminating, workloads.WorkloadFinished,
		}).Draw(trial, "workload phase")
		job.WorkerID = rapid.SampledFrom([]string{"", "w", "x"}).Draw(trial, "workload worker")
		terminating := rapid.Bool().Draw(trial, "termination requested")

		if terminating {
			job.TerminationRequestedAt = now
		}

		want := !stopped && !terminating && job.Phase == workloads.WorkloadActive &&
			job.WorkerID != "x" &&
			(instance.State == workloads.InstanceWaiting || instance.State == workloads.InstanceWithdrawn && retry <= 0)

		if got := domain.Reservable(job, instance, "w", now); got != want {
			trial.Fatalf("reservable got %t, want %t", got, want)
		}
	})
}

func TestReservableWorkerMatch(t *testing.T) {
	t.Parallel()

	var (
		instance domain.InstanceRecord
		job      workloads.WorkloadRecord
	)

	now := time.Unix(10, 0).UTC()
	instance.State = workloads.InstanceWaiting
	job.Phase, job.WorkerID = workloads.WorkloadActive, "w"

	if !domain.Reservable(job, instance, "w", now) {
		t.Error("expected matching worker to be reservable")
	}

	if domain.Reservable(job, instance, "x", now) {
		t.Error("expected other worker not to be reservable")
	}
}

func TestReservableInstance(t *testing.T) {
	t.Parallel()

	instant, unset := now(), time.Time{}
	for _, test := range []struct {
		name       string
		state      workloads.InstanceState
		retryAfter time.Time
		stop       time.Time
		terminate  time.Time
		want       bool
	}{
		{"waiting without a worker", workloads.InstanceWaiting, unset, unset, unset, true},
		{"withdrawn at retry time", workloads.InstanceWithdrawn, instant, unset, unset, true},
		{"withdrawn before retry time", workloads.InstanceWithdrawn, instant.Add(time.Second), unset, unset, false},
		{"already reserved", workloads.InstanceReserved, unset, unset, unset, false},
		{"stop requested", workloads.InstanceWaiting, unset, instant, unset, false},
		{"termination requested", workloads.InstanceWaiting, unset, unset, instant, false},
	} {
		var (
			instance domain.InstanceRecord
			job      workloads.WorkloadRecord
		)

		instance.State, instance.RetryAfter, instance.StopRequestedAt = test.state, test.retryAfter, test.stop
		job.Phase, job.TerminationRequestedAt = workloads.WorkloadActive, test.terminate

		if got := domain.Reservable(job, instance, "w", instant); got != test.want {
			t.Errorf("%s: reservable = %t, want %t", test.name, got, test.want)
		}
	}
}
