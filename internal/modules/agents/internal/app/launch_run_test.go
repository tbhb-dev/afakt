// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const (
	launchID   = "agent_launch_01kc000000e008000000000002"
	workloadID = "workload_01kc000000e008000000000003"
	instanceID = "workload_instance_01kc000000e008000000000004"
	workerID   = "worker_01kc000000e008000000000005"
	// page is how much of a stream one read of work returns.
	page = 3
	// diagnostics is the standard error of most runs.
	diagnostics = "warned"
)

// ended is a workload whose main process has ended with exit status 0, and whose output
// comes in pages.
type ended struct {
	createErr      error
	lookupErr      error
	stdout, stderr string
	broken         failure
	// gone is a stream whose end the server never got.
	gone workloads.Stream
	// The offsets of the reads of each stream.
	stdoutReads, stderrReads []int64
}

// failure fails each read of one stream from the offset at on. None has no error.
type failure struct {
	stream workloads.Stream
	at     int64
	err    error
}

func work(stdout, stderr string) *ended {
	return &ended{
		createErr: errOutside, lookupErr: nil, stdout: stdout, stderr: stderr,
		broken: failure{stream: "", at: 0, err: nil},
		gone:   "", stdoutReads: nil, stderrReads: nil,
	}
}

func (e *ended) CreateWorkload(
	context.Context, workloads.CreateWorkloadRequest, []byte,
) (workloads.WorkloadRecord, error) {
	return workloads.WorkloadRecord{}, e.createErr
}

func (e *ended) GetInstance(context.Context, string, string) (workloads.Instance, error) {
	var instance workloads.Instance

	instance.State, instance.Outcome = workloads.InstanceEnded, workloads.OutcomeSucceeded
	instance.WorkerID, instance.ClaimedAt = workerID, time.Now()
	instance.ExitCode = new(0)

	return instance, e.lookupErr
}

func (e *ended) ReadOutput(
	_ context.Context, query workloads.OutputQuery,
) (workloads.OutputSlice, error) {
	if query.Stream == e.broken.stream && query.Offset >= e.broken.at {
		return workloads.OutputSlice{}, e.broken.err
	}

	whole := e.stdout
	if query.Stream == workloads.Stderr {
		whole, e.stderrReads = e.stderr, append(e.stderrReads, query.Offset)
	} else {
		e.stdoutReads = append(e.stdoutReads, query.Offset)
	}

	state := workloads.StreamComplete
	if query.Stream == e.gone {
		state = workloads.StreamMissing
	}

	end := min(query.Offset+page, int64(len(whole)))

	return workloads.OutputSlice{Data: []byte(whole[query.Offset:end]), End: end, State: state}, nil
}

func (*ended) StopInstance(context.Context, string, string, time.Duration) error { return nil }

func (*ended) ReadPatch(context.Context, string, string) ([]byte, error) { return nil, nil }

// follow takes a launch that has a workload through [app.Runner.Follow], and returns its
// record.
func follow(t *testing.T, fake *ended) (agents.LaunchRecord, error) {
	t.Helper()

	var record agents.LaunchRecord

	record.Launch = asked()
	record.Launch.LaunchID, record.Launch.TimeLimitSeconds = launchID, agents.MinTimeLimit
	record.WorkloadID, record.InstanceID, record.CreatedAt = workloadID, instanceID, time.Now()

	store := newMemory(record)
	runner := app.Runner{
		ProjectID: project, Store: store, Workloads: fake, Records: records(),
		Log: slog.New(slog.DiscardHandler),
	}

	err := runner.Follow(t.Context(), launchID, func() {})

	return store.records[launchID], err
}

func succeeded(stdout, stderr string) agents.Result {
	return agents.Result{
		LaunchID: launchID, Worker: workerID, WorkloadID: workloadID,
		Outcome: agents.Succeeded, ExitCode: new(0), Stdout: stdout, Stderr: stderr, Reason: "",
	}
}

// A workload that the server no longer has ends the launch as lost.
func TestFollowWorkloadNotFound(t *testing.T) {
	t.Parallel()

	fake := work("", "")
	fake.lookupErr = workloads.ErrWorkloadNotFound

	record, err := follow(t, fake)

	want := agents.Result{
		LaunchID: launchID, Worker: "", WorkloadID: workloadID, Outcome: agents.Lost,
		ExitCode: nil, Stdout: "", Stderr: "", Reason: "exit-unknown-workload-may-still-run",
	}
	if err != nil || !reflect.DeepEqual(record.Result, want) {
		t.Errorf("%+v, %v", record.Result, err)
	}
}

// The result has the whole of each stream, however many reads it takes.
func TestFollowPages(t *testing.T) {
	t.Parallel()

	fake := work("an answer", diagnostics)

	record, err := follow(t, fake)
	if err != nil || !reflect.DeepEqual(record.Result, succeeded("an answer", diagnostics)) {
		t.Errorf("%+v, %v", record.Result, err)
	}

	if !slices.Equal(fake.stdoutReads, []int64{0, 3, 6, 9}) ||
		!slices.Equal(fake.stderrReads, []int64{0, 3, 6}) {
		t.Errorf("read at %v and %v", fake.stdoutReads, fake.stderrReads)
	}
}

// Safety: after exit status 0, an answer that didn't all reach the server, or that's
// damaged, or gone, fails the launch. Diagnostics don't change the outcome.
func TestFollowDamaged(t *testing.T) {
	t.Parallel()

	const missing = "output-missing"

	none := failure{stream: "", at: 0, err: nil}

	for _, test := range []struct {
		name           string
		broken         failure
		gone           workloads.Stream
		stdout, stderr string
		outcome        agents.Outcome
		reason         string
	}{
		{
			"a damaged first page",
			failure{workloads.Stdout, 0, workloads.ErrContentDamaged},
			"", "", diagnostics, agents.Failed, missing,
		},
		{
			"a damaged later page",
			failure{workloads.Stdout, page, workloads.ErrContentDamaged},
			"", "an ", diagnostics, agents.Failed, missing,
		},
		{
			"a workload deleted during the read",
			failure{workloads.Stdout, page, workloads.ErrWorkloadNotFound},
			"", "an ", diagnostics, agents.Failed, missing,
		},
		{
			"a stream without its end", none, workloads.Stdout,
			"an answer", diagnostics, agents.Failed, missing,
		},
		{
			"damaged diagnostics",
			failure{workloads.Stderr, page, workloads.ErrContentDamaged},
			"", "an answer", "war", agents.Succeeded, "",
		},
	} {
		fake := work("an answer", diagnostics)
		fake.broken, fake.gone = test.broken, test.gone

		record, err := follow(t, fake)

		want := succeeded(test.stdout, test.stderr)
		want.Outcome, want.Reason = test.outcome, test.reason

		if err != nil || !reflect.DeepEqual(record.Result, want) {
			t.Errorf("%s: %+v, %v", test.name, record.Result, err)
		}
	}
}

// An error that another read may get past leaves the launch without a result.
func TestFollowReadError(t *testing.T) {
	t.Parallel()

	for _, stream := range []workloads.Stream{workloads.Stdout, workloads.Stderr} {
		fake := work("an answer", diagnostics)
		fake.broken = failure{stream: stream, at: page, err: errStore}

		record, err := follow(t, fake)
		if !errors.Is(err, errStore) || record.Ended() {
			t.Errorf("%s: %+v, %v", stream, record.Result, err)
		}
	}
}

// create runs [app.Runner.Create] for a new launch against fake, and returns its record.
func create(t *testing.T, fake *ended, logs *strings.Builder) (agents.LaunchRecord, error) {
	t.Helper()

	var record agents.LaunchRecord

	record.Launch = asked()
	record.Launch.LaunchID, record.Launch.TimeLimitSeconds = launchID, agents.MinTimeLimit
	record.CreatedAt = time.Now()

	store := newMemory(record)
	runner := app.Runner{
		ProjectID: project, Store: store, Workloads: fake, Records: records(),
		Log: slog.New(slog.NewTextHandler(logs, nil)),
	}

	err := runner.Create(t.Context(), launchID)

	return store.records[launchID], err
}

// Safety: a permanent refusal of the private image ends the launch at once as failed, with
// the reason, the image reference, and the fix command, and never leaks outside values,
// into the result or into the log.
func TestCreateImageRefusal(t *testing.T) {
	t.Parallel()

	const (
		store   = "afakt-next secret create github-packages-token NAME"
		outside = "MADEUPoutsideValue0123456789"
	)

	image := workloads.PrivateImage + "@" + asked().ImageDigest
	refuse := func(cause error) error {
		return &workloads.RefusedImageError{Image: image, Cause: cause}
	}
	imgErr := func(kind error) error {
		return refuse(&workloads.ImageError{Kind: kind, Reason: outside})
	}

	for name, test := range map[string]struct {
		err     error
		reason  string
		needles []string
	}{
		"no packages token": {imgErr(workloads.ErrNoImageToken), "image-token-missing", []string{image, store}},
		"refused token":     {imgErr(workloads.ErrImageRefused), "image-token-refused", []string{image, store}},
		"image not found":   {imgErr(workloads.ErrImageNotFound), "image-not-found", []string{image}},
		"processor mismatch": {
			refuse(&workloads.ProcessorError{Image: []string{outside}, Workers: []string{"amd64"}}),
			"image-processor-mismatch",
			[]string{image},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fake := work("", "")
			fake.createErr = test.err

			logs := new(strings.Builder)

			record, err := create(t, fake, logs)
			if err != nil || record.Result.Outcome != agents.Failed ||
				record.Result.Reason != test.reason || record.WorkloadID != "" ||
				!strings.Contains(logs.String(), "reason="+test.reason) {
				t.Fatalf("%+v, %v", record.Result, err)
			}

			for _, needle := range test.needles {
				if !strings.Contains(record.Result.Message, needle) {
					t.Errorf("message %q lacks %q", record.Result.Message, needle)
				}
			}

			if strings.Contains(record.Result.Reason+record.Result.Message+logs.String(), outside) {
				t.Errorf("leaked outside value in %+v or %s", record.Result, logs)
			}
		})
	}
}

// Liveness: an unreachable registry or temporary pull failure leaves the launch open so
// the activity retries.
func TestCreateUnreachableRetries(t *testing.T) {
	t.Parallel()

	image := workloads.PrivateImage + "@" + asked().ImageDigest

	for name, kind := range map[string]error{
		"unreachable registry": workloads.ErrImageUnreachable,
		"temporary pull error": workloads.ErrImagePull,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fake := work("", "")
			fake.createErr = &workloads.RefusedImageError{
				Image: image, Cause: &workloads.ImageError{Kind: kind, Reason: ""},
			}

			record, err := create(t, fake, new(strings.Builder))
			if !errors.Is(err, kind) || record.Ended() {
				t.Errorf("%+v, %v", record.Result, err)
			}
		})
	}
}
