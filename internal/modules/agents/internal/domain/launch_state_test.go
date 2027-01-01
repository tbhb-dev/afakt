// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"errors"
	"reflect"
	"strings"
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
	answered   = "done"
	failedRun  = "harness-failed"
)

var errBusy = errors.New("the database is busy")

func created() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }

func record() agents.LaunchRecord {
	var launch agents.Launch

	launch.LaunchID, launch.TimeLimitSeconds = "agent_launch_x", int(work/time.Second)

	return agents.LaunchRecord{
		ProjectID: "", Launch: launch, CreatedAt: created(), WorkloadID: "workload_x",
		InstanceID: "workload_instance_x", TraceParent: "",
		Result: agents.Result{
			LaunchID: "", Worker: "", WorkloadID: "", Outcome: "", ExitCode: nil,
			Stdout: "", Stderr: "", Reason: "",
		},
	}
}

// instanceAt builds an instance of the launch. A zero time is none.
func instanceAt(state workloads.InstanceState, claimed, stopped time.Time) workloads.Instance {
	var instance workloads.Instance

	instance.State, instance.ClaimedAt, instance.StopRequestedAt = state, claimed, stopped
	instance.WorkerID = testWorker

	return instance
}

// Liveness: the server stops an instance whose time is over, and records a result after its
// cleanup's limit at the latest.
func TestNext(t *testing.T) {
	t.Parallel()

	var never time.Time

	claimed := created().Add(time.Minute)
	over := claimed.Add(work)
	untaken := created().Add(agents.TakeLimit)

	outcome := instanceAt(workloads.InstanceClaimed, claimed, never)
	outcome.Outcome = workloads.OutcomeSucceeded

	for _, test := range []struct {
		name      string
		instance  workloads.Instance
		seen, now time.Time
		want      domain.Action
	}{
		{"ended", instanceAt(workloads.InstanceEnded, never, never), never, created(), domain.Finish},
		{"outcome just seen", outcome, over, over, domain.Wait},
		{"outcome without removal", outcome, over, over.Add(agents.CleanupLimit), domain.Finish},
		{
			"waiting for a worker", instanceAt(workloads.InstanceWaiting, never, never), never,
			untaken.Add(-time.Second), domain.Wait,
		},
		{
			"nobody took it", instanceAt(workloads.InstanceWaiting, never, never), never, untaken,
			domain.Stop,
		},
		{
			"at work", instanceAt(workloads.InstanceClaimed, claimed, never), never,
			over.Add(-time.Second), domain.Wait,
		},
		{
			"claimed late", instanceAt(workloads.InstanceClaimed, untaken, never), never, untaken,
			domain.Wait,
		},
		{
			"work is over", instanceAt(workloads.InstanceClaimed, claimed, never), never, over,
			domain.Stop,
		},
		{"stopping", instanceAt(workloads.InstanceClaimed, claimed, over), never, over, domain.Wait},
		{
			"the stop got no answer", instanceAt(workloads.InstanceClaimed, claimed, over), never,
			over.Add(agents.CleanupLimit), domain.Finish,
		},
	} {
		if got := domain.Next(record(), test.instance, test.seen, test.now); got != test.want {
			t.Errorf("%s: %d, want %d", test.name, got, test.want)
		}
	}
}

// Only an answer that the harness finished succeeds.
func TestConcludeUnfinished(t *testing.T) {
	t.Parallel()

	var never time.Time

	instance := instanceAt(workloads.InstanceEnded, created(), never)
	instance.ExitCode = new(0)

	for unfinished, want := range map[bool]agents.Outcome{
		false: agents.Succeeded, true: agents.Failed,
	} {
		got := domain.Conclude(record(), instance, domain.Report{
			Stdout: answered, Stderr: "", Truncated: false, Unfinished: unfinished,
		}, false)
		if got.Outcome != want {
			t.Errorf("unfinished %t: %+v", unfinished, got)
		}
	}
}

// A harness that ends without an error and has a blank answer has failed.
func TestConcludeBlankAnswer(t *testing.T) {
	t.Parallel()

	var never time.Time

	instance := instanceAt(workloads.InstanceEnded, created(), never)
	instance.ExitCode = new(0)

	for _, answer := range []string{"", " \r\n\t"} {
		got := domain.Conclude(record(), instance, domain.Report{
			Stdout: answer, Stderr: "", Truncated: false, Unfinished: false,
		}, false)
		if got.Outcome != agents.Failed || got.Reason != "answer-missing" {
			t.Errorf("%q: %+v", answer, got)
		}
	}
}

// A run whose standard output didn't all reach the server has failed.
func TestConcludeOutputMissing(t *testing.T) {
	t.Parallel()

	var never time.Time

	instance := instanceAt(workloads.InstanceEnded, created(), never)
	instance.ExitCode = new(0)

	got := domain.Conclude(record(), instance, domain.Report{
		Stdout: answered, Stderr: "", Truncated: false, Unfinished: false,
	}, true)
	if got.Outcome != agents.Failed || got.Reason != "output-missing" {
		t.Errorf("%+v", got)
	}
}

// An exit status of 0 doesn't help a run whose answer is too long, whose workload isn't
// gone, or whose harness failed.
func TestConcludeFailedStatus(t *testing.T) {
	t.Parallel()

	var never time.Time

	ended, open := workloads.InstanceEnded, workloads.InstanceClaimed

	for _, test := range []struct {
		state     workloads.InstanceState
		code      int
		truncated bool
		reason    string
	}{
		{ended, 0, true, "output-too-large"},
		{open, 0, false, "workload-not-removed"},
		{ended, 1, false, failedRun},
	} {
		instance := instanceAt(test.state, created(), never)
		instance.ExitCode = &test.code

		got := domain.Conclude(record(), instance, domain.Report{
			Stdout: answered, Stderr: "", Truncated: test.truncated, Unfinished: false,
		}, false)
		if got.Outcome != agents.Failed || got.Reason != test.reason {
			t.Errorf("%s: %+v", test.reason, got)
		}
	}
}

// Safety: a launch succeeds only after exit status 0 of an ended instance whose whole answer
// arrived, fits, is a finished one, and isn't blank.
func TestConcludeStatus(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		code := rapid.IntRange(0, 2).Draw(trial, "code")
		truncated, unfinished := rapid.Bool().Draw(trial, "truncated"),
			rapid.Bool().Draw(trial, "unfinished")
		ended, missing := rapid.Bool().Draw(trial, "ended"), rapid.Bool().Draw(trial, "missing")

		answer := rapid.SampledFrom([]string{"out", "", " \t\r\n"}).Draw(trial, "answer")

		var never time.Time

		instance := instanceAt(workloads.InstanceClaimed, created(), never)
		if ended {
			instance.State = workloads.InstanceEnded
		}

		instance.ExitCode = &code
		got := domain.Conclude(record(), instance, domain.Report{
			Stdout: answer, Stderr: "err", Truncated: truncated, Unfinished: unfinished,
		}, missing)

		outcome, reason := agents.Succeeded, ""

		switch {
		case truncated:
			outcome, reason = agents.Failed, "output-too-large"
		case !ended:
			outcome, reason = agents.Failed, "workload-not-removed"
		case code != 0:
			outcome, reason = agents.Failed, failedRun
		case missing:
			outcome, reason = agents.Failed, "output-missing"
		case unfinished:
			outcome, reason = agents.Failed, failedRun
		case strings.TrimSpace(answer) == "":
			outcome, reason = agents.Failed, "answer-missing"
		}

		want := agents.Result{
			LaunchID: "agent_launch_x", Worker: testWorker, WorkloadID: "workload_x",
			Outcome: outcome, ExitCode: &code, Stdout: answer, Stderr: "err", Reason: reason,
		}
		if !reflect.DeepEqual(got, want) {
			trial.Fatalf("%+v, want %+v", got, want)
		}
	})
}

// endCase is an instance without an exit status, and what its launch then says.
type endCase struct {
	name     string
	instance workloads.Instance
	because  string
	outcome  agents.Outcome
	reason   string
}

func checkWithoutStatus(t *testing.T, worker string, cases []endCase) {
	t.Helper()

	for _, test := range cases {
		test.instance.Reason = test.because
		if test.instance.State == workloads.InstanceEnded {
			test.instance.Outcome = workloads.OutcomeFailed
		}

		got := domain.Conclude(record(), test.instance, domain.Report{
			Stdout: "", Stderr: "", Truncated: false, Unfinished: false,
		}, false)

		if got.Outcome != test.outcome || got.Reason != test.reason || got.Worker != worker {
			t.Errorf("%s: %+v", test.name, got)
		}
	}
}

// What a launch says whose instance no worker claimed.
func TestConcludeUnclaimed(t *testing.T) {
	t.Parallel()

	var never time.Time

	untaken := created().Add(agents.TakeLimit)
	ended := workloads.InstanceEnded

	checkWithoutStatus(t, "", []endCase{
		{
			"nobody took it", instanceAt(ended, never, untaken), "", agents.TimedOut,
			"activity-not-started",
		},
		{
			"the stop before a claim got no answer",
			instanceAt(workloads.InstanceWaiting, never, never),
			"",
			agents.TimedOut,
			"activity-not-started-workload-may-still-run",
		},
		{
			"stopped before a claim by someone",
			instanceAt(ended, never, created()),
			"",
			agents.Failed,
			notStarted,
		},
		{"ended without a claim", instanceAt(ended, never, never), "", agents.Failed, notStarted},
	})
}

// What a claimed launch without an exit status says.
func TestConcludeClaimed(t *testing.T) {
	t.Parallel()

	var never time.Time

	claimed := created().Add(time.Minute)
	over := claimed.Add(work)
	ended, open := workloads.InstanceEnded, workloads.InstanceClaimed
	plain := instanceAt(ended, claimed, never)

	checkWithoutStatus(t, testWorker, []endCase{
		{
			"the work's time is over",
			instanceAt(ended, claimed, over),
			"",
			agents.TimedOut,
			timeLimit,
		},
		{
			"the stop got no answer", instanceAt(open, claimed, over), "", agents.TimedOut,
			"time-limit-workload-may-still-run",
		},
		{
			"claimed, with no end and no stop",
			instanceAt(open, claimed, never),
			"",
			agents.TimedOut,
			"time-limit-workload-may-still-run",
		},
		{"no boot", plain, workloads.BootFailedReason, agents.Failed, notStarted},
		{"no start", plain, workloads.NotStartedReason, agents.Failed, notStarted},
		{"no image", plain, workloads.ImageReason, agents.Failed, notStarted},
		{"no input", plain, workloads.InputReason, agents.Failed, notStarted},
		{
			"a refused repository", plain, workloads.RepositoryRefusedReason,
			agents.Failed, "repository-refused",
		},
		{"no ref", plain, workloads.RefNotFoundReason, agents.Failed, "ref-not-found"},
		{"no branch", plain, workloads.BranchNotFoundReason, agents.Failed, "branch-not-found"},
		{"no commit", plain, workloads.CommitNotFoundReason, agents.Failed, "commit-not-found"},
		{"a full workspace", plain, workloads.WorkspaceFullReason, agents.Failed, "workspace-full"},
		{"a deadline", plain, workloads.DeadlineReason, agents.TimedOut, timeLimit},
		{"a time to live", plain, workloads.ExpiredReason, agents.TimedOut, timeLimit},
		{
			"stopped by someone", instanceAt(ended, claimed, claimed), "user-request", agents.Lost,
			"exit-unknown",
		},
	})
}

// A lost outcome of an instance that hasn't ended says that its workload may still run.
func TestConcludeLostStart(t *testing.T) {
	t.Parallel()

	var never time.Time

	instance := instanceAt(workloads.InstanceClaimed, created(), never)
	instance.Outcome = workloads.OutcomeLost

	got := domain.Conclude(record(), instance, domain.Report{
		Stdout: "", Stderr: "", Truncated: false, Unfinished: false,
	}, false)
	if got.Outcome != agents.Lost || got.Reason != "exit-unknown"+domain.MayStillRun {
		t.Errorf("%+v", got)
	}
}

// patchCase is a run, what became of its patch, and what its launch then says.
type patchCase struct {
	name     string
	instance workloads.Instance
	code     *int
	patch    workloads.InstancePatch
	outcome  agents.Outcome
	reason   string
	kept     *workloads.PatchRef
}

// A run on a repository succeeds only with a whole patch, which every other run keeps
// unless it's lost. None is final before the instance has ended.
func TestConcludePatch(t *testing.T) {
	t.Parallel()

	var never time.Time

	claimed := created().Add(time.Minute)
	over := instanceAt(workloads.InstanceEnded, claimed, claimed.Add(work))
	ended := instanceAt(workloads.InstanceEnded, claimed, never)
	open := instanceAt(workloads.InstanceClaimed, claimed, never)

	stored := workloads.InstancePatch{Stored: &workloads.PatchRef{Size: 4812, Digest: "d"}}
	empty := workloads.InstancePatch{Stored: &workloads.PatchRef{Size: 0, Digest: "d"}}
	tooLarge := workloads.InstancePatch{Failure: workloads.PatchTooLarge}
	missing := workloads.InstancePatch{Failure: workloads.PatchMissing}

	var none workloads.InstancePatch

	checkPatches(t, &workloads.JobWorkspace{Git: new(workloads.JobGit)}, []patchCase{
		{"patched", ended, new(0), stored, agents.Succeeded, "", stored.Stored},
		{"nothing changed", ended, new(0), empty, agents.Succeeded, "", empty.Stored},
		{"failure", ended, new(1), stored, agents.Failed, failedRun, stored.Stored},
		{"failure, too large", ended, new(1), tooLarge, agents.Failed, failedRun, nil},
		{"failure, missing", ended, new(1), missing, agents.Failed, failedRun, nil},
		{"time limit", over, nil, stored, agents.TimedOut, timeLimit, stored.Stored},
		{"time limit, missing", over, nil, missing, agents.TimedOut, timeLimit, nil},
		{"too large", ended, new(0), tooLarge, agents.Failed, domain.PatchTooLarge, nil},
		{"missing", ended, new(0), missing, agents.Failed, domain.PatchMissing, nil},
		{"no word of it", ended, new(0), none, agents.Failed, domain.PatchMissing, nil},
		{"lost", ended, nil, stored, agents.Lost, domain.ExitUnknown, nil},
		{
			"not removed", open, new(0), stored, agents.Failed,
			domain.PatchMissing + domain.MayStillRun, nil,
		},
		{
			"failure, not removed", open, new(1), stored, agents.Failed,
			domain.WorkloadNotRemoved, nil,
		},
	})
	checkPatches(t, nil, []patchCase{
		{"no repository", ended, new(0), missing, agents.Succeeded, "", nil},
		{
			"no repository, not removed", open, new(0), none, agents.Failed,
			domain.WorkloadNotRemoved, nil,
		},
	})
}

func checkPatches(t *testing.T, workspace *workloads.JobWorkspace, cases []patchCase) {
	t.Helper()

	launched := record()
	launched.Launch.Workspace = workspace

	for _, test := range cases {
		test.instance.ExitCode, test.instance.Patch = test.code, test.patch

		got := domain.Conclude(launched, test.instance, domain.Report{
			Stdout: answered, Stderr: "", Truncated: false, Unfinished: false,
		}, false)
		if got.Outcome != test.outcome || got.Reason != test.reason || got.Patch != test.kept {
			t.Errorf("%s: %+v", test.name, got)
		}
	}
}

// Only a refusal that another try can't get past ends a launch. The explanation has only
// fixed words and the image reference, and never any outside value from the error.
func TestRefusal(t *testing.T) {
	t.Parallel()

	const (
		image   = workloads.PrivateImage + "@sha256:0123"
		store   = "afakt-next secret create github-packages-token NAME"
		outside = "MADEUPoutsideValue0123456789"
	)

	wrap := func(cause error) error {
		return &workloads.RefusedImageError{Image: outside, Cause: cause}
	}
	imgErr := func(kind error) error {
		return wrap(&workloads.ImageError{Kind: kind, Reason: outside})
	}

	for name, test := range map[string]struct {
		err     error
		reason  string
		needles []string
	}{
		"nil":           {nil, "", nil},
		"store busy":    {errBusy, "", nil},
		"unreachable":   {imgErr(workloads.ErrImageUnreachable), "", nil},
		"pull failed":   {imgErr(workloads.ErrImagePull), "", nil},
		"not signed":    {imgErr(workloads.ErrImageUnsigned), "", nil},
		"credentials":   {workloads.ErrCredentialsUnavailable, "", nil},
		"invalid":       {workloads.ErrInvalidWorkload, notStarted, nil},
		"unresolved":    {workloads.ErrImageNotResolved, notStarted, nil},
		"name in use":   {workloads.ErrWorkloadNameInUse, notStarted, nil},
		"conflict":      {workloads.ErrWorkloadRequestConflict, notStarted, nil},
		"no token":      {imgErr(workloads.ErrNoImageToken), "image-token-missing", []string{image, store}},
		"token refused": {imgErr(workloads.ErrImageRefused), "image-token-refused", []string{image, store}},
		"not found":     {imgErr(workloads.ErrImageNotFound), "image-not-found", []string{image}},
		"processor": {
			wrap(&workloads.ProcessorError{Image: []string{outside}, Workers: []string{"amd64"}}),
			"image-processor-mismatch",
			[]string{image},
		},
	} {
		reason, message := domain.Refusal(image, test.err)
		if reason != test.reason || (len(test.needles) == 0 && message != "") {
			t.Errorf("%s: got %q / %q, want %q", name, reason, message, test.reason)
		}

		for _, needle := range test.needles {
			if !strings.Contains(message, needle) {
				t.Errorf("%s: message %q lacks %q", name, message, needle)
			}
		}

		if strings.Contains(reason+message, outside) {
			t.Errorf("%s: leaked outside value in %q / %q", name, reason, message)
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
