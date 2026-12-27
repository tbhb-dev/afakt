// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver_test

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
	"pgregory.net/rapid"

	workflowpb "go.temporal.io/api/workflow/v1"

	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/domain/agentrun"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

var _ error = (*serviceerror.DeadlineExceeded)(nil) // errors.AsType matches the pointer.

const readWait = 2 * time.Second

// fakeTemporal answers the reads of a result. Any other call, such as a start, panics.
type fakeTemporal struct {
	client.Client

	runs map[string]fakeRun // By workflow ID.
}

type fakeRun struct {
	client.WorkflowRun

	ends   time.Time
	hung   bool // The service never answers.
	result workload.AgentResult
}

func (f fakeTemporal) DescribeWorkflowExecution(
	ctx context.Context, id, _ string,
) (*workflowservice.DescribeWorkflowExecutionResponse, error) {
	run, known := f.runs[id]
	if !known {
		return nil, errors.Join(serviceerror.NewNotFound(id))
	}

	if run.hung {
		<-ctx.Done()

		return nil, errors.Join(serviceerror.NewDeadlineExceeded("no answer"))
	}

	var info workflowpb.WorkflowExecutionInfo

	var reply workflowservice.DescribeWorkflowExecutionResponse

	info.Status, reply.WorkflowExecutionInfo = enums.WORKFLOW_EXECUTION_STATUS_COMPLETED, &info
	if time.Now().Before(run.ends) {
		info.Status = enums.WORKFLOW_EXECUTION_STATUS_RUNNING
	}

	return &reply, nil
}

//nolint:ireturn // The SDK's Client interface sets this method's return type.
func (f fakeTemporal) GetWorkflow(_ context.Context, id, _ string) client.WorkflowRun {
	return f.runs[id]
}

func (r fakeRun) Get(ctx context.Context, out any) error {
	select {
	case <-ctx.Done():
		return errors.Join(serviceerror.NewDeadlineExceeded("the wait ran out"))
	case <-time.After(time.Until(r.ends)):
	}

	if got, ok := out.(*workload.AgentResult); ok {
		*got = r.result
	}

	return nil
}

// launched adds one launch to the fake, which ends after the given time.
func (f fakeTemporal) launched(after time.Duration, hung bool) (string, workload.AgentResult) {
	var result workload.AgentResult

	result.LaunchID = typeid.New("agent_launch", time.Now(), idbytes.New())
	result.Stdout, result.Outcome, result.ExitCode = result.LaunchID, agentrun.Succeeded, new(int)
	f.runs["agent-launch/"+result.LaunchID] = fakeRun{
		WorkflowRun: nil, ends: time.Now().Add(after), hung: hung, result: result,
	}

	return result.LaunchID, result
}

func TestAgentResultIdentity(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		ends := rapid.SliceOfN(rapid.IntRange(0, 6), 2, 5).Draw(trial, "seconds to completion")
		reads := rapid.SliceOfN(rapid.IntRange(0, len(ends)), 1, 10).Draw(trial, "reads")

		synctest.Test(t, func(t *testing.T) {
			fake := fakeTemporal{Client: nil, runs: map[string]fakeRun{}}
			wants := make([]workload.AgentResult, len(ends)+1) // The last launch is unknown.

			for i, seconds := range ends {
				_, wants[i] = fake.launched(time.Duration(seconds)*time.Second, false)
			}

			var group sync.WaitGroup

			for _, pick := range reads {
				group.Go(func() { checkRead(t, fake, wants[pick], pick == len(ends)) })
				time.Sleep(time.Second)
			}

			group.Wait()
		})
	})
}

// checkRead expects a read to say that want's launch runs, or to return want itself.
func checkRead(t *testing.T, fake fakeTemporal, want workload.AgentResult, unknown bool) {
	t.Helper()

	got, err := temporalserver.AgentStarter{Client: fake}.Result(t.Context(), want.LaunchID)
	pending := errors.Is(err, workload.ErrLaunchPending) &&
		!time.Now().After(fake.runs["agent-launch/"+want.LaunchID].ends)

	switch {
	case unknown && errors.Is(err, workload.ErrLaunchNotFound), !unknown && pending:
	case unknown || err != nil || !reflect.DeepEqual(got, want):
		t.Errorf("read of %q got %+v, %v", want.LaunchID, got, err)
	}
}

func TestAgentResultWait(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		after := rapid.SampledFrom([]time.Duration{
			0, time.Second, readWait - 1, readWait, readWait + 1, time.Hour,
		}).Draw(trial, "completion")
		hung := rapid.Bool().Draw(trial, "no answer")

		synctest.Test(t, func(t *testing.T) {
			fake := fakeTemporal{Client: nil, runs: map[string]fakeRun{}}
			launchID, want := fake.launched(after, hung)
			starter := temporalserver.AgentStarter{Client: fake}
			began := time.Now()
			got, err := starter.Result(t.Context(), launchID)
			spent := time.Since(began)

			if !rightRead(after, spent, hung, reflect.DeepEqual(got, want), err) {
				t.Fatalf("after %v: %+v, %v in %v", after, got, err, spent)
			}

			time.Sleep(after)

			got, err = starter.Result(t.Context(), launchID) // Repeating the read is safe.
			if !hung && (err != nil || !reflect.DeepEqual(got, want)) {
				t.Fatalf("repeated read: %+v, %v", got, err)
			}
		})
	})
}

// A failed read says that Temporal didn't answer, and why. Callers also find the
// domain's error, the cause, and whether the caller left.
func TestLaunchFailureText(t *testing.T) {
	t.Parallel()

	fake := fakeTemporal{Client: nil, runs: map[string]fakeRun{}}
	launchID, _ := fake.launched(0, true)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := temporalserver.AgentStarter{Client: fake}.Result(ctx, launchID)
	if err == nil || err.Error() != "Temporal didn't answer: no answer\ncontext canceled" {
		t.Errorf("got the text %q", err)
	}

	_, caused := errors.AsType[*serviceerror.DeadlineExceeded](err)
	if !errors.Is(err, workload.ErrLaunchUnavailable) || !errors.Is(err, context.Canceled) ||
		!caused {
		t.Errorf("%v doesn't wrap the domain's error, the cause, and the caller's end", err)
	}
}

// rightRead judges the first read of a launch that ends after the given time.
func rightRead(after, spent time.Duration, hung, same bool, err error) bool {
	switch {
	case hung:
		return errors.Is(err, workload.ErrLaunchUnavailable) && spent == readWait
	case errors.Is(err, workload.ErrLaunchPending):
		return spent == readWait && after >= readWait
	}

	return err == nil && same && spent == after && after <= readWait
}

// The worker's stand-ins cover output, exit statuses and cleanup. This covers what the
// server takes from a workflow that completed.
func TestAgentResultOutcome(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		fake := fakeTemporal{Client: nil, runs: map[string]fakeRun{}}
		launchID, sent := fake.launched(0, false)
		sent.Outcome = rapid.SampledFrom([]agentrun.Outcome{
			agentrun.Succeeded, agentrun.Failed, agentrun.TimedOut, agentrun.Lost,
			agentrun.Cancelled, "",
		}).Draw(trial, "outcome")
		sent.ExitCode = rapid.SampledFrom([]*int{nil, new(int), new(1)}).Draw(trial, "exit")
		sent.Reason = rapid.SampledFrom([]string{"", "harness-failed"}).Draw(trial, "reason")
		sent.LaunchID = rapid.SampledFrom([]string{launchID, "another"}).Draw(trial, "ID")

		fake.runs["agent-launch/"+launchID] = fakeRun{
			WorkflowRun: nil, ends: time.Time{}, hung: false, result: sent,
		}
		got, err := temporalserver.AgentStarter{Client: fake}.Result(t.Context(), launchID)

		valid := sent.Outcome != "" && sent.Outcome != agentrun.Cancelled
		if sent.Outcome == agentrun.Succeeded {
			valid = sent.ExitCode != nil && *sent.ExitCode == 0 && sent.Reason == ""
		}

		var want workload.AgentResult // Without a valid result, nobody knows the rest.

		want.LaunchID, want.Outcome = launchID, agentrun.Lost
		want.Reason = "result-invalid-workload-may-still-run"

		if valid && sent.LaunchID == launchID {
			want = sent
		}

		if err != nil || !reflect.DeepEqual(got, want) {
			trial.Fatalf("sent %+v, got %+v, %v", sent, got, err)
		}
	})
}
