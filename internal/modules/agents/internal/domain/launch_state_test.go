// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"errors"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const (
	work       = 10 * time.Minute
	testWorker = "worker_x"
	notStarted = "workload-not-started"
	timeLimit  = "time-limit"
)

var errBusy = errors.New("the database is busy")

func created() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }

func record() agents.LaunchRecord {
	var launch agents.Launch

	launch.LaunchID, launch.TimeLimitSeconds = "agent_launch_x", int(work/time.Second)

	return agents.LaunchRecord{
		ProjectID: "", Launch: launch, CreatedAt: created(), WorkloadID: "workload_x",
		StartID: "workload_start_x",
		Result: agents.Result{
			LaunchID: "", Worker: "", WorkloadID: "", Outcome: "", ExitCode: nil,
			Stdout: "", Stderr: "", Reason: "",
		},
	}
}

// startAt builds a start of the launch. A zero time is none.
func startAt(state workloads.StartState, claimed, stopped time.Time) workloads.Start {
	var start workloads.Start

	start.State, start.ClaimedAt, start.StopRequestedAt = state, claimed, stopped
	start.WorkerID = testWorker

	return start
}

// Liveness: the server stops a start whose time is over, and records a result after its
// cleanup's limit at the latest.
func TestNext(t *testing.T) {
	t.Parallel()

	var never time.Time

	claimed := created().Add(time.Minute)
	over := claimed.Add(work)
	untaken := created().Add(agents.TakeLimit)

	outcome := startAt(workloads.StartClaimed, claimed, never)
	outcome.Outcome = workloads.OutcomeSucceeded

	for _, test := range []struct {
		name      string
		start     workloads.Start
		seen, now time.Time
		want      domain.Action
	}{
		{"ended", startAt(workloads.StartEnded, never, never), never, created(), domain.Finish},
		{"outcome just seen", outcome, over, over, domain.Wait},
		{"outcome without removal", outcome, over, over.Add(agents.CleanupLimit), domain.Finish},
		{
			"waiting for a worker", startAt(workloads.StartWaiting, never, never), never,
			untaken.Add(-time.Second), domain.Wait,
		},
		{
			"nobody took it", startAt(workloads.StartWaiting, never, never), never, untaken,
			domain.Stop,
		},
		{
			"at work", startAt(workloads.StartClaimed, claimed, never), never,
			over.Add(-time.Second), domain.Wait,
		},
		{
			"claimed late", startAt(workloads.StartClaimed, untaken, never), never, untaken,
			domain.Wait,
		},
		{
			"work is over", startAt(workloads.StartClaimed, claimed, never), never, over,
			domain.Stop,
		},
		{"stopping", startAt(workloads.StartClaimed, claimed, over), never, over, domain.Wait},
		{
			"the stop got no answer", startAt(workloads.StartClaimed, claimed, over), never,
			over.Add(agents.CleanupLimit), domain.Finish,
		},
	} {
		if got := domain.Next(record(), test.start, test.seen, test.now); got != test.want {
			t.Errorf("%s: %d, want %d", test.name, got, test.want)
		}
	}
}

// Only an answer that the harness finished succeeds.
func TestConcludeUnfinished(t *testing.T) {
	t.Parallel()

	var never time.Time

	start := startAt(workloads.StartEnded, created(), never)
	start.ExitCode = new(0)

	for unfinished, want := range map[bool]agents.Outcome{
		false: agents.Succeeded, true: agents.Failed,
	} {
		got := domain.Conclude(record(), start, domain.Report{
			Stdout: "", Stderr: "", Truncated: false, Unfinished: unfinished,
		}, false)
		if got.Outcome != want {
			t.Errorf("unfinished %t: %+v", unfinished, got)
		}
	}
}

// Safety: a launch succeeds only after exit status 0 of an ended start whose whole answer
// arrived, fits, and is a finished one.
func TestConcludeStatus(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		code := rapid.IntRange(0, 2).Draw(trial, "code")
		truncated, unfinished := rapid.Bool().Draw(trial, "truncated"),
			rapid.Bool().Draw(trial, "unfinished")
		ended, missing := rapid.Bool().Draw(trial, "ended"), rapid.Bool().Draw(trial, "missing")

		var never time.Time

		start := startAt(workloads.StartClaimed, created(), never)
		if ended {
			start.State = workloads.StartEnded
		}

		start.ExitCode = &code
		got := domain.Conclude(record(), start, domain.Report{
			Stdout: "out", Stderr: "err", Truncated: truncated, Unfinished: unfinished,
		}, missing)

		outcome, reason := agents.Succeeded, ""

		switch {
		case truncated:
			outcome, reason = agents.Failed, "output-too-large"
		case !ended:
			outcome, reason = agents.Failed, "workload-not-removed"
		case code != 0:
			outcome, reason = agents.Failed, "harness-failed"
		case missing:
			outcome, reason = agents.Lost, "output-missing"
		case unfinished:
			outcome, reason = agents.Failed, "harness-failed"
		}

		want := agents.Result{
			LaunchID: "agent_launch_x", Worker: testWorker, WorkloadID: "workload_x",
			Outcome: outcome, ExitCode: &code, Stdout: "out", Stderr: "err", Reason: reason,
		}
		if got != want {
			trial.Fatalf("%+v, want %+v", got, want)
		}
	})
}

// endCase is a start without an exit status, and what its launch then says.
type endCase struct {
	name    string
	start   workloads.Start
	because string
	outcome agents.Outcome
	reason  string
}

func checkWithoutStatus(t *testing.T, worker string, cases []endCase) {
	t.Helper()

	for _, test := range cases {
		test.start.Reason = test.because
		if test.start.State == workloads.StartEnded {
			test.start.Outcome = workloads.OutcomeFailed
		}

		got := domain.Conclude(record(), test.start, domain.Report{
			Stdout: "", Stderr: "", Truncated: false, Unfinished: false,
		}, false)

		if got.Outcome != test.outcome || got.Reason != test.reason || got.Worker != worker {
			t.Errorf("%s: %+v", test.name, got)
		}
	}
}

// What a launch says whose start no worker claimed.
func TestConcludeUnclaimed(t *testing.T) {
	t.Parallel()

	var never time.Time

	untaken := created().Add(agents.TakeLimit)
	ended := workloads.StartEnded

	checkWithoutStatus(t, "", []endCase{
		{
			"nobody took it", startAt(ended, never, untaken), "", agents.TimedOut,
			"activity-not-started",
		},
		{
			"the stop before a claim got no answer",
			startAt(workloads.StartWaiting, never, never),
			"",
			agents.TimedOut,
			"activity-not-started-workload-may-still-run",
		},
		{
			"stopped before a claim by someone",
			startAt(ended, never, created()),
			"",
			agents.Failed,
			notStarted,
		},
		{"ended without a claim", startAt(ended, never, never), "", agents.Failed, notStarted},
	})
}

// What a claimed launch without an exit status says.
func TestConcludeClaimed(t *testing.T) {
	t.Parallel()

	var never time.Time

	claimed := created().Add(time.Minute)
	over := claimed.Add(work)
	ended, open := workloads.StartEnded, workloads.StartClaimed
	plain := startAt(ended, claimed, never)

	checkWithoutStatus(t, testWorker, []endCase{
		{"the work's time is over", startAt(ended, claimed, over), "", agents.TimedOut, timeLimit},
		{
			"the stop got no answer", startAt(open, claimed, over), "", agents.TimedOut,
			"time-limit-workload-may-still-run",
		},
		{
			"claimed, with no end and no stop", startAt(open, claimed, never), "", agents.TimedOut,
			"time-limit-workload-may-still-run",
		},
		{"no boot", plain, workloads.BootFailedReason, agents.Failed, notStarted},
		{"no start", plain, workloads.NotStartedReason, agents.Failed, notStarted},
		{"no image", plain, workloads.ImageReason, agents.Failed, notStarted},
		{"no input", plain, workloads.InputReason, agents.Failed, notStarted},
		{"a deadline", plain, workloads.DeadlineReason, agents.TimedOut, timeLimit},
		{"a time to live", plain, workloads.ExpiredReason, agents.TimedOut, timeLimit},
		{
			"stopped by someone", startAt(ended, claimed, claimed), "user-request", agents.Lost,
			"exit-unknown",
		},
	})
}

// A lost outcome of a start that hasn't ended says that its workload may still run.
func TestConcludeLostStart(t *testing.T) {
	t.Parallel()

	var never time.Time

	start := startAt(workloads.StartClaimed, created(), never)
	start.Outcome = workloads.OutcomeLost

	got := domain.Conclude(record(), start, domain.Report{
		Stdout: "", Stderr: "", Truncated: false, Unfinished: false,
	}, false)
	if got.Outcome != agents.Lost || got.Reason != "exit-unknown"+domain.MayStillRun {
		t.Errorf("%+v", got)
	}
}

// Only a refusal that another try can't get past ends a launch.
func TestRefusal(t *testing.T) {
	t.Parallel()

	for err, want := range map[error]string{
		nil:                                  "",
		errBusy:                              "",
		agents.ErrWorkloadInputUnsupported:   "workload-input-unsupported",
		workloads.ErrInvalidWorkload:         notStarted,
		workloads.ErrImageNotResolved:        notStarted,
		workloads.ErrWorkloadNameInUse:       notStarted,
		workloads.ErrWorkloadRequestConflict: notStarted,
	} {
		if got := domain.Refusal(err); got != want {
			t.Errorf("%v: %q, want %q", err, got, want)
		}
	}
}

// Each launch has a workflow of its own.
func TestWorkflowID(t *testing.T) {
	t.Parallel()

	if got := domain.WorkflowID("agent_launch_x"); got != "agent-launch/agent_launch_x" {
		t.Error(got)
	}
}
