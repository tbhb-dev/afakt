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

var now = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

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

func drawStart(run *rapid.T) domain.StartRecord {
	var start domain.StartRecord

	start.State = rapid.SampledFrom([]workloads.StartState{
		workloads.StartWaiting, workloads.StartReserved, workloads.StartClaimed,
		workloads.StartWithdrawn,
	}).Draw(run, "state")
	start.Stdout.Size = rapid.Int64Range(0, 2).Draw(run, "stored")

	return start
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

// Safety, over every way to end a start and whatever came before: the end has an
// outcome and seals both streams, an outcome that was known stays, what's missing
// is marked, and a second end changes nothing.
func TestEnd(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		start := drawStart(run)
		if start.State == workloads.StartClaimed && rapid.Bool().Draw(run, "recorded") {
			start, _ = domain.RecordOutcome(start, drawResult(run))
		}

		after, ended := domain.End(start, drawEnding(run), now)
		if !ended {
			if start.State == workloads.StartClaimed || after.State != start.State {
				run.Fatalf("not ended: %+v", after.Start)
			}

			return
		}

		if after.State != workloads.StartEnded || !after.EndedAt.Equal(now) || after.Outcome == "" ||
			!after.Stdout.Sealed || !after.Stderr.Sealed {
			run.Fatalf("ended as %+v", after.Start)
		}

		if start.Outcome != "" && (after.Outcome != start.Outcome || after.Reason != start.Reason) {
			run.Fatalf("%s became %s", start.Outcome, after.Outcome)
		}

		if after.Stdout.Missing || after.Stderr.Missing {
			if !after.OutputMissing {
				run.Fatal("missing output without its mark")
			}
		}

		again, changed := domain.End(after, drawEnding(run), now.Add(time.Hour))
		if changed || !again.EndedAt.Equal(now) || again.Outcome != after.Outcome {
			run.Fatalf("ended again as %+v", again.Start)
		}
	})
}

func claimed() domain.StartRecord {
	var start domain.StartRecord

	start.State = workloads.StartClaimed

	return start
}

// Each of the four ways to end a start leaves what a user saw before.
func TestEndings(t *testing.T) {
	t.Parallel()

	stopped, _ := domain.End(domain.StartRecord{}, domain.StopUnclaimed(time.Second), now)
	if stopped.Outcome != workloads.OutcomeStopped || stopped.Reason != "" ||
		stopped.StopReason != domain.RequestedStop || !stopped.StopRequestedAt.Equal(now) ||
		*stopped.Grace != time.Second || *stopped.CreationMarker ||
		stopped.Stdout.State() != workloads.StreamEmpty || stopped.OutputMissing {
		t.Errorf("a stop: %+v", stopped)
	}

	failed, _ := domain.End(domain.StartRecord{}, domain.FailUnclaimed("why"), now)
	if failed.Outcome != workloads.OutcomeFailed || failed.Reason != "why" || failed.StopReason != "" ||
		*failed.CreationMarker || failed.Stderr.State() != workloads.StreamEmpty {
		t.Errorf("a failure: %+v", failed)
	}

	lost, _ := domain.End(claimed(), domain.Lost("why"), now)
	if lost.Outcome != workloads.OutcomeLost || lost.Reason != "why" || lost.CreationMarker != nil ||
		lost.Stdout.State() != workloads.StreamMissing || lost.Stdout.Expected != nil ||
		!lost.OutputMissing {
		t.Errorf("a lost start: %+v", lost)
	}

	// An outcome before the end counts more bytes than the end does.
	code := 0
	recorded, changed := domain.RecordOutcome(claimed(), workloads.Result{
		ExitCode: &code, Stdout: workloads.ResultStream{Size: 5},
	})

	if !changed || recorded.State != workloads.StartClaimed || *recorded.Stdout.Expected != 5 ||
		recorded.OutputMissing {
		t.Errorf("an outcome: %+v", recorded)
	}

	if _, changed = domain.RecordOutcome(recorded, workloads.Result{}); changed {
		t.Error("a second outcome counts")
	}

	if _, changed = domain.RecordOutcome(stopped, workloads.Result{}); changed {
		t.Error("an ended start takes an outcome")
	}

	ended, _ := domain.End(recorded, domain.Confirmed(workloads.Result{}, true), now)
	if ended.Outcome != workloads.OutcomeSucceeded || *ended.Stdout.Expected != 5 ||
		ended.Stdout.State() != workloads.StreamMissing || ended.Stderr.State() != workloads.StreamEmpty ||
		!ended.OutputMissing || !*ended.CreationMarker {
		t.Errorf("a confirmed end: %+v", ended)
	}
}
