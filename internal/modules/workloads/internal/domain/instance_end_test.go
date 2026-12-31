// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"reflect"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// now is when everything in these tests happens.
func now() time.Time { return time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC) }

func drawResult(run *rapid.T) workloads.Result {
	var result workloads.Result

	if rapid.Bool().Draw(run, "exited") {
		code := rapid.IntRange(0, 1).Draw(run, "code")
		result.ExitCode = &code
	} else {
		result.Reason = workloads.LostReason
	}

	if rapid.Bool().Draw(run, "started") {
		result.StartedAt = time.Unix(rapid.Int64Range(1, 9).Draw(run, "at"), 0)
		result.FinishedAt = result.StartedAt.Add(time.Second)
	}

	for _, stream := range []*workloads.ResultStream{&result.Stdout, &result.Stderr} {
		stream.Size = rapid.Int64Range(0, 3).Draw(run, "size")
		stream.Missing = rapid.Bool().Draw(run, "missing")
	}

	return result
}

func drawInstance(run *rapid.T) domain.InstanceRecord {
	var instance domain.InstanceRecord

	instance.State = rapid.SampledFrom([]workloads.InstanceState{
		workloads.InstanceWaiting, workloads.InstanceReserved, workloads.InstanceClaimed,
		workloads.InstanceWithdrawn,
	}).Draw(run, "state")
	instance.Stdout.Size = rapid.Int64Range(0, 2).Draw(run, "stored")

	return instance
}

func drawEnding(run *rapid.T) domain.Ending {
	switch rapid.IntRange(0, 3).Draw(run, "ending") {
	case 0:
		return domain.StopUnclaimed(time.Second)
	case 1:
		return domain.FailUnclaimed(domain.NoWorkerFits)
	case 2:
		return domain.Lost(domain.Unconfirmed)
	default:
		return domain.Confirmed(drawResult(run), rapid.Bool().Draw(run, "marker"))
	}
}

// Safety, over every way to end an instance and whatever came before: the end has an
// outcome and seals both streams, an outcome that was known stays, what's missing
// is marked, and a second end changes nothing.
func TestEnd(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		instance := drawInstance(run)
		if instance.State == workloads.InstanceClaimed && rapid.Bool().Draw(run, "recorded") {
			instance, _ = domain.RecordOutcome(instance, drawResult(run))
		}

		after, ended := domain.End(instance, drawEnding(run), now())
		if !ended {
			if instance.State == workloads.InstanceClaimed || after.State != instance.State {
				run.Fatalf("not ended: %+v", after.Instance)
			}

			return
		}

		checkEnd(run, instance, after)

		again, changed := domain.End(after, drawEnding(run), now().Add(time.Hour))
		if changed || !again.EndedAt.Equal(now()) || again.Outcome != after.Outcome {
			run.Fatalf("ended again as %+v", again.Instance)
		}
	})
}

func checkEnd(run *rapid.T, instance, after domain.InstanceRecord) {
	checkSealed(run, after)

	if instance.Outcome != "" &&
		(after.Outcome != instance.Outcome || after.Reason != instance.Reason) {
		run.Fatalf("%s became %s", instance.Outcome, after.Outcome)
	}

	missing := after.Stdout.Missing || after.Stderr.Missing
	if missing && !after.OutputMissing {
		run.Fatal("missing output without its mark")
	}
}

// checkSealed expects an ended instance with an outcome and two sealed streams.
func checkSealed(run *rapid.T, after domain.InstanceRecord) {
	ended := after.State == workloads.InstanceEnded && after.EndedAt.Equal(now())
	sealed := after.Stdout.Sealed && after.Stderr.Sealed

	if !ended || after.Outcome == "" || !sealed {
		run.Fatalf("ended as %+v", after.Instance)
	}
}

func claimed() domain.InstanceRecord {
	var instance domain.InstanceRecord

	instance.State = workloads.InstanceClaimed

	return instance
}

// endOf ends an instance, which the test expects to be open.
func endOf(
	t *testing.T,
	instance domain.InstanceRecord,
	ending domain.Ending,
) domain.InstanceRecord {
	t.Helper()

	after, ended := domain.End(instance, ending, now())
	if !ended {
		t.Fatalf("not ended: %+v", instance.Instance)
	}

	return after
}

// wantEnd compares what a user sees of an ended instance.
func wantEnd(t *testing.T, got domain.InstanceRecord, want end) {
	t.Helper()

	have := end{
		got.Outcome,
		got.Reason,
		got.StopReason,
		got.Stdout.State(),
		got.Stderr.State(),
		got.OutputMissing,
	}
	if have != want {
		t.Errorf("got %+v, want %+v", have, want)
	}
}

type end struct {
	outcome        workloads.Outcome
	reason, stop   string
	stdout, stderr workloads.StreamState
	missing        bool
}

// Each way to end an instance without its worker leaves what a user saw before.
func TestEndings(t *testing.T) {
	t.Parallel()

	var waiting domain.InstanceRecord

	waiting.State = workloads.InstanceWaiting

	if after, changed := domain.End(waiting, domain.Lost("why"), now()); changed ||
		!reflect.DeepEqual(after, waiting) {
		t.Errorf("lost end changed a waiting instance: %+v", after)
	}

	empty, gone := workloads.StreamEmpty, workloads.StreamMissing

	stopped := endOf(t, waiting, domain.StopUnclaimed(time.Second))
	wantEnd(
		t,
		stopped,
		end{workloads.OutcomeStopped, "", domain.RequestedStop, empty, empty, false},
	)

	if !stopped.StopRequestedAt.Equal(now()) || *stopped.Grace != time.Second ||
		*stopped.CreationMarker {
		t.Errorf("a stop: %+v", stopped)
	}

	failed := endOf(t, waiting, domain.FailUnclaimed("why"))
	wantEnd(t, failed, end{workloads.OutcomeFailed, "why", "", empty, empty, false})

	lost := endOf(t, claimed(), domain.Lost("why"))
	wantEnd(t, lost, end{workloads.OutcomeLost, "why", "", gone, gone, true})

	if *failed.CreationMarker || lost.CreationMarker != nil || lost.Stdout.Expected != nil {
		t.Errorf("markers: %+v and %+v", failed, lost)
	}

	sealedClaimed := claimed()
	sealedClaimed.Stdout.Sealed = true

	alreadySealed := endOf(t, sealedClaimed, domain.Lost("why"))
	if alreadySealed.Stdout.Missing {
		t.Errorf("sealed stream became missing: %+v", alreadySealed.Stdout)
	}
}

// recorded is a claimed instance with an outcome that counts five bytes of output.
func recorded(t *testing.T) domain.InstanceRecord {
	t.Helper()

	var result workloads.Result

	code := 0
	result.ExitCode, result.Stdout.Size = &code, 5

	instance, changed := domain.RecordOutcome(claimed(), result)
	if !changed || instance.State != workloads.InstanceClaimed || *instance.Stdout.Expected != 5 ||
		instance.OutputMissing {
		t.Errorf("an outcome: %+v", instance)
	}

	return instance
}

// The first outcome stays, and a confirmed end doesn't take the worker's word
// that nothing is missing.
func TestOutcomeAndConfirmedEnd(t *testing.T) {
	t.Parallel()

	var none workloads.Result

	instance := recorded(t)
	if _, changed := domain.RecordOutcome(instance, none); changed {
		t.Error("a second outcome counts")
	}

	// The outcome before the end counts more bytes than the end does.
	ended := endOf(t, instance, domain.Confirmed(none, true))
	wantEnd(t, ended, end{
		workloads.OutcomeSucceeded, "", "", workloads.StreamMissing, workloads.StreamEmpty, true,
	})

	if *ended.Stdout.Expected != 5 || !*ended.CreationMarker {
		t.Errorf("a confirmed end: %+v", ended)
	}

	if _, changed := domain.RecordOutcome(ended, none); changed {
		t.Error("an ended instance takes an outcome")
	}

	again, changed := domain.End(ended, domain.Confirmed(none, false), now().Add(time.Hour))
	if changed || !reflect.DeepEqual(again, ended) {
		t.Errorf("a second end changed the instance: %+v", again)
	}
}

func TestLostKeepsRecordedOutcome(t *testing.T) {
	t.Parallel()

	instance := recorded(t)

	instance.OutputMissing = true
	instance.Stdout.Size = 5
	instance.Stdout.Sealed, instance.Stderr.Sealed = true, true

	after := endOf(t, instance, domain.Lost("why"))
	wantEnd(t, after, end{
		workloads.OutcomeSucceeded, "", "", workloads.StreamComplete, workloads.StreamEmpty, true,
	})
}

func TestConfirmedEndWithoutOutcome(t *testing.T) {
	t.Parallel()

	var result workloads.Result

	code := 0
	result.ExitCode, result.Stdout.Missing = &code, true
	result.Stdout.Size = 3

	after := endOf(t, claimed(), domain.Confirmed(result, true))
	wantEnd(t, after, end{
		workloads.OutcomeSucceeded, "", "", workloads.StreamMissing, workloads.StreamEmpty, true,
	})

	if after.Stdout.Expected == nil || *after.Stdout.Expected != result.Stdout.Size {
		t.Errorf("a confirmed end lost the reported stdout size: %+v", after.Stdout)
	}
}

func TestRecordOutcomeKeepsMissing(t *testing.T) {
	t.Parallel()

	var none, stdoutMissing, stderrMissing workloads.Result

	missing := claimed()
	missing.OutputMissing, missing.Stdout.Missing = true, true

	afterMissing, changed := domain.RecordOutcome(missing, none)
	if !changed || !afterMissing.OutputMissing || !afterMissing.Stdout.Missing {
		t.Errorf("lost missing flag: %+v", afterMissing)
	}

	stdoutMissing.Stdout.Missing = true

	afterStdout, changed := domain.RecordOutcome(claimed(), stdoutMissing)
	if !changed || !afterStdout.OutputMissing || !afterStdout.Stdout.Missing {
		t.Errorf("lost stdout missing flag: %+v", afterStdout)
	}

	stderrMissing.Stderr.Missing = true

	afterStderr, changed := domain.RecordOutcome(claimed(), stderrMissing)
	if !changed || !afterStderr.OutputMissing || !afterStderr.Stderr.Missing {
		t.Errorf("lost stderr missing flag: %+v", afterStderr)
	}
}

func TestRecordOutcomeKeepsTimes(t *testing.T) {
	t.Parallel()

	instance := claimed()
	earlier := now().Add(-time.Minute)
	instance.StartedAt, instance.FinishedAt = earlier, earlier

	var later workloads.Result

	later.StartedAt, later.FinishedAt = now(), now()

	after, changed := domain.RecordOutcome(instance, later)
	if !changed || !after.StartedAt.Equal(earlier) || !after.FinishedAt.Equal(earlier) {
		t.Errorf("overwrote times: %+v", after)
	}
}
