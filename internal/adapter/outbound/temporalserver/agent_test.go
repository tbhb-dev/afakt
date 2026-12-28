// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"pgregory.net/rapid"

	historypb "go.temporal.io/api/history/v1"
	workflowpb "go.temporal.io/api/workflow/v1"

	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/domain/agentrun"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

// errors.AsType matches the pointers.
var (
	_ error = (*serviceerror.DeadlineExceeded)(nil)
	_ error = (*temporal.WorkflowExecutionError)(nil)
)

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
	failed error        // How the workflow ended, if not with the result.
	past   *fakeHistory // Its events.
}

// fakeHistory has one event for each entry, true for the one that schedules the activity.
// After them it ends, or fails if it's cut.
type fakeHistory struct {
	events []bool
	cut    bool
}

func (h *fakeHistory) HasNext() bool { return len(h.events) > 0 || h.cut }

func (h *fakeHistory) Next() (*historypb.HistoryEvent, error) {
	if len(h.events) == 0 {
		h.cut = false

		return nil, errors.Join(serviceerror.NewUnavailable("the connection broke"))
	}

	var event historypb.HistoryEvent

	if h.events[0] {
		var scheduled historypb.HistoryEvent_ActivityTaskScheduledEventAttributes

		scheduled.ActivityTaskScheduledEventAttributes = new(
			historypb.ActivityTaskScheduledEventAttributes,
		)
		event.Attributes = &scheduled
	}

	h.events = h.events[1:]

	return &event, nil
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

//nolint:ireturn // The SDK's Client interface sets this method's return type.
func (f fakeTemporal) GetWorkflowHistory(
	_ context.Context, id, _ string, _ bool, _ enums.HistoryEventFilterType,
) client.HistoryEventIterator {
	return f.runs[id].past
}

func (r fakeRun) Get(ctx context.Context, out any) error {
	select {
	case <-ctx.Done():
		return errors.Join(serviceerror.NewDeadlineExceeded("the wait ran out"))
	case <-time.After(time.Until(r.ends)):
	}

	if r.failed != nil {
		return r.failed
	}

	if got, ok := out.(*workload.AgentResult); ok {
		*got = r.result
	}

	return nil
}

// result reads one launch, with the time limit that the use case sets.
func (f fakeTemporal) result(
	ctx context.Context, launchID string,
) (workload.AgentResult, error) {
	ctx, cancel := context.WithTimeout(ctx, readWait)
	defer cancel()

	result, err := temporalserver.AgentStarter{Client: f}.Result(ctx, launchID)

	return result, errors.Join(err)
}

// launched adds one launch to the fake, which ends after the given time.
func (f fakeTemporal) launched(after time.Duration, hung bool) (string, workload.AgentResult) {
	var result workload.AgentResult

	result.LaunchID = typeid.New("agent_launch", time.Now(), idbytes.New())
	result.Stdout, result.Outcome, result.ExitCode = result.LaunchID, agentrun.Succeeded, new(int)
	f.runs["agent-launch/"+result.LaunchID] = fakeRun{
		WorkflowRun: nil, ends: time.Now().Add(after), hung: hung, result: result,
		failed: nil, past: nil,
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

	got, err := fake.result(t.Context(), want.LaunchID)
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
			began := time.Now()
			got, err := fake.result(t.Context(), launchID)
			spent := time.Since(began)

			if !rightRead(after, spent, hung, reflect.DeepEqual(got, want), err) {
				t.Fatalf("after %v: %+v, %v in %v", after, got, err, spent)
			}

			time.Sleep(after)

			got, err = fake.result(t.Context(), launchID) // Repeating the read is safe.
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

// Only the whole history of a workflow that timed out can show that no worker got the
// launch. If reading it fails halfway, a workload may still run.
func TestAgentHistory(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		events := rapid.SliceOfN(rapid.Bool(), 0, 5).Draw(trial, "events that schedule")
		cut := rapid.Bool().Draw(trial, "reading fails after them")

		want := workload.ErrLaunchNotTaken
		if cut || slices.Contains(events, true) {
			want = workload.ErrLaunchOverran
		}

		fake := fakeTemporal{Client: nil, runs: map[string]fakeRun{}}
		launchID, _ := fake.launched(0, false)

		run := fake.runs["agent-launch/"+launchID]
		run.past = &fakeHistory{events: events, cut: cut}
		run.failed = errors.Join(new(temporal.WorkflowExecutionError),
			temporal.NewTimeoutError(enums.TIMEOUT_TYPE_START_TO_CLOSE, nil))
		fake.runs["agent-launch/"+launchID] = run

		_, err := temporalserver.AgentStarter{Client: fake}.Result(t.Context(), launchID)
		if !errors.Is(err, want) {
			trial.Fatalf("got %v, want %v", err, want)
		}
	})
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

// startRecorder keeps what a start sends to Temporal. Any other call panics.
type startRecorder struct {
	client.Client

	opts   *client.StartWorkflowOptions
	name   any
	passed []any
}

//nolint:ireturn // The SDK's Client interface sets this method's return type.
func (r *startRecorder) ExecuteWorkflow(
	_ context.Context, opts client.StartWorkflowOptions, workflow any, args ...any,
) (client.WorkflowRun, error) {
	r.opts, r.name, r.passed = &opts, workflow, args

	return nil, nil //nolint:nilnil // The starter only looks at the error.
}

// A launch starts one AgentLauncher on its worker's queue, that nobody retries or repeats,
// and that ends an hour and a minute later, a minute after the launcher gives up waiting.
func TestStartOptions(t *testing.T) {
	t.Parallel()

	var launch workload.AgentLaunch

	launch.LaunchID, launch.Worker = "agent_launch_01h", "beta"
	launch.Harness, launch.Prompt = "claude", "- Reply with READY"

	recorder := new(startRecorder)

	err := temporalserver.AgentStarter{Client: recorder}.Start(t.Context(), launch)
	if err != nil || recorder.opts == nil {
		t.Fatalf("start: %v, options %v", err, recorder.opts)

		return
	}

	var want client.StartWorkflowOptions

	want.ID, want.TaskQueue = "agent-launch/agent_launch_01h", "agents/beta"
	want.WorkflowExecutionTimeout = time.Hour + time.Minute
	want.WorkflowIDReusePolicy = enums.WORKFLOW_ID_REUSE_POLICY_REJECT_DUPLICATE
	want.WorkflowExecutionErrorWhenAlreadyStarted = true

	if !reflect.DeepEqual(*recorder.opts, want) {
		t.Errorf("start options %+v, want %+v", *recorder.opts, want)
	}

	if recorder.name != "AgentLauncher" || !reflect.DeepEqual(recorder.passed, []any{launch}) {
		t.Errorf("workflow %v with %v", recorder.name, recorder.passed)
	}
}
