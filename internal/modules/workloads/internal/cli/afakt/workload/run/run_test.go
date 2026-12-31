// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package run_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/run"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	testWorkloadID = "workload_0123456789abcdefghjkmnpqrs"
	testInstanceID = "workload_instance_0123456789abcdefghjkmnpqrs"
	testImage      = "example.test/agent@sha256:" +
		"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	testProfile    = "claude-code:primary"
	testSecretName = "work"
)

var (
	errBrokenPipe = errors.New("broken pipe")
	errNoWorker   = cli.NewCodeError("no-worker-fits", "no worker fits")
	errStopFailed = cli.NewCodeError("server-unreachable", "server unreachable")
)

type fakeServer struct {
	createErr       error
	createEmpty     bool
	onCreate        func()
	stdout          string
	stderr          string
	followErr       error
	followOpen      bool
	instances       []*workloads.WorkloadInstance
	instanceIdx     int
	readInstanceErr error
	stopErr         error

	logCalls    int
	stopCalls   int
	stopCtxLive bool
	stoppedID   string
	stoppedRun  string

	awaited     []string
	awaitLive   bool
	awaitErr    error
	inputErr    error
	inputEmpty  bool
	input       string
	inputSize   string
	inputDigest string
}

func newFakeServer() *fakeServer {
	return &fakeServer{
		createErr:   nil,
		createEmpty: false,
		onCreate:    nil,
		stdout:      "",
		stderr:      "",
		followErr:   nil,
		followOpen:  false,
		instances: []*workloads.WorkloadInstance{
			endedInstance(workloads.WorkloadInstanceOutcomeSucceeded, 0, ""),
		},
		instanceIdx:     0,
		readInstanceErr: nil,
		stopErr:         nil,
		logCalls:        0,
		stopCalls:       0,
		stopCtxLive:     false,
		stoppedID:       "",
		stoppedRun:      "",
		awaited:         nil,
		awaitLive:       false,
		awaitErr:        nil,
		inputErr:        nil,
		inputEmpty:      false,
		input:           "",
		inputSize:       "",
		inputDigest:     "",
	}
}

func endedInstance(
	outcome workloads.WorkloadInstanceOutcome, exitCode int, reason string,
) *workloads.WorkloadInstance {
	instance := new(workloads.WorkloadInstance)
	instance.Id = testInstanceID
	instance.WorkloadID = testWorkloadID
	instance.State = workloads.WorkloadInstanceStateEnded
	instance.Outcome = &outcome

	if exitCode >= 0 {
		code := exitCode
		instance.ExitCode = &code
	}

	if reason != "" {
		instance.Reason = &reason
	}

	return instance
}

func (f *fakeServer) CreateWorkloadInputWithBodyWithResponse(
	_ context.Context, params *workloads.CreateWorkloadInputParams, _ string, body io.Reader,
	_ ...workloads.RequestEditorFn,
) (*workloads.CreateWorkloadInputResponse, error) {
	if f.inputErr != nil {
		return nil, f.inputErr
	}

	data, err := io.ReadAll(body)
	if err != nil {
		return nil, errors.Join(err)
	}

	f.input, f.inputSize, f.inputDigest = string(data), params.Size, params.Digest

	response := new(workloads.CreateWorkloadInputResponse)
	if !f.inputEmpty {
		response.JSON201 = &workloads.WorkloadContentRef{
			Id: "workload_content_1", Size: len(data), Digest: params.Digest,
		}
	}

	return response, nil
}

func (f *fakeServer) CreateWorkloadWithResponse(
	_ context.Context, body workloads.CreateWorkloadJSONRequestBody, _ ...workloads.RequestEditorFn,
) (*workloads.CreateWorkloadResponse, error) {
	if f.createErr != nil {
		return nil, f.createErr
	}

	if f.onCreate != nil {
		f.onCreate()
	}

	resp := new(workloads.CreateWorkloadResponse)
	if !f.createEmpty {
		created := new(workloads.Workload)
		created.Id = testWorkloadID
		created.FirstInstanceID = testInstanceID
		created.Spec = body
		created.State = workloads.WorkloadStateWaiting
		resp.JSON201 = created
	}

	return resp, nil
}

func (*fakeServer) GetWorkloadWithResponse(
	context.Context, workloads.WorkloadID, ...workloads.RequestEditorFn,
) (*workloads.GetWorkloadResponse, error) {
	return new(workloads.GetWorkloadResponse), nil
}

func (f *fakeServer) ReadWorkloadOutput(
	context.Context, workloads.WorkloadID, workloads.InstanceID,
	workloads.ReadWorkloadOutputParamsStream, *workloads.ReadWorkloadOutputParams,
	...workloads.RequestEditorFn,
) (*http.Response, error) {
	return new(http.Response), nil
}

func (f *fakeServer) GetWorkloadInstanceWithResponse(
	context.Context, workloads.WorkloadID, workloads.InstanceID, ...workloads.RequestEditorFn,
) (*workloads.GetWorkloadInstanceResponse, error) {
	if f.readInstanceErr != nil {
		return nil, f.readInstanceErr
	}

	next := f.instances[f.instanceIdx]
	if f.instanceIdx+1 < len(f.instances) {
		f.instanceIdx++
	}

	resp := new(workloads.GetWorkloadInstanceResponse)
	resp.JSON200 = next

	return resp, nil
}

func (f *fakeServer) StopWorkloadInstanceWithResponse(
	ctx context.Context, id workloads.WorkloadID, instance workloads.InstanceID,
	_ workloads.StopWorkloadInstanceJSONRequestBody, _ ...workloads.RequestEditorFn,
) (*workloads.StopWorkloadInstanceResponse, error) {
	f.stopCalls++
	f.stopCtxLive = ctx.Err() == nil
	f.stoppedID = id
	f.stoppedRun = instance

	if f.stopErr != nil {
		return nil, f.stopErr
	}

	resp := new(workloads.StopWorkloadInstanceResponse)
	resp.JSON200 = endedInstance(workloads.WorkloadInstanceOutcomeStopped, -1, "StoppedByUser")

	return resp, nil
}

func fakeOps(fake *fakeServer) run.Operations {
	return run.Operations{
		CheckArgs:    nil,
		BindFlags:    nil,
		Create:       fakeCreate,
		Screen:       func(out io.Writer) (io.Writer, func() error) { return out, func() error { return nil } },
		Follow:       fakeFollow(fake),
		ReadInstance: fakeReadInstance,
		StopInstance: fakeStopInstance,
		PollInterval: time.Millisecond,
		AwaitDeleted: fake.awaitDeleted,
	}
}

func (f *fakeServer) awaitDeleted(ctx context.Context, _ run.Server, id string) error {
	f.awaited = append(f.awaited, id)
	f.awaitLive = ctx.Err() == nil

	return f.awaitErr
}

func fakeCreate(
	ctx context.Context, server run.Server, spec run.Spec,
) (*workloads.Workload, error) {
	resp, err := server.CreateWorkloadWithResponse(ctx, workloads.WorkloadSpec{
		Type:      workloads.WorkloadSpecTypeJob,
		Resources: workloads.WorkloadResources{Vcpus: spec.VCPUs, Memory: spec.Memory},
		Containers: []workloads.WorkloadContainer{
			{
				Name: "main", Image: spec.Image, Command: spec.Command,
				StdinContent: spec.StdinContent,
			},
		},
		LlmProfile:      nil,
		Credentials:     nil,
		DeleteWhenEnded: nil,
	})
	if err != nil {
		return nil, serverfailure.ServerError(err)
	}

	if resp.JSON201 == nil {
		return nil, serverfailure.AnswerError()
	}

	return resp.JSON201, nil
}

func fakeFollow(
	fake *fakeServer,
) func(context.Context, run.Server, string, string, time.Duration, io.Writer, io.Writer) error {
	return func(
		ctx context.Context, _ run.Server, _, _ string, _ time.Duration, out, errOut io.Writer,
	) error {
		fake.logCalls++

		err := writeFakeStreams(fake, out, errOut)
		if err != nil {
			return err
		}

		if fake.followOpen {
			<-ctx.Done()

			return errors.Join(context.Cause(ctx))
		}

		return fake.followErr
	}
}

func writeFakeStreams(fake *fakeServer, out, errOut io.Writer) error {
	if fake.stdout != "" {
		_, err := io.WriteString(out, fake.stdout)
		if err != nil {
			return errors.Join(err)
		}
	}

	if fake.stderr != "" {
		_, err := io.WriteString(errOut, fake.stderr)
		if err != nil {
			return errors.Join(err)
		}
	}

	return nil
}

func fakeReadInstance(
	ctx context.Context, server run.Server, workloadID, instanceID string,
) (*workloads.WorkloadInstance, error) {
	resp, err := server.GetWorkloadInstanceWithResponse(ctx, workloadID, instanceID)
	if err != nil {
		return nil, serverfailure.ServerError(err)
	}

	if resp.JSON200 == nil {
		return nil, serverfailure.AnswerError()
	}

	return resp.JSON200, nil
}

func fakeStopInstance(
	ctx context.Context, server run.Server, workloadID, instanceID string,
) (*workloads.WorkloadInstance, error) {
	resp, err := server.StopWorkloadInstanceWithResponse(
		ctx, workloadID, instanceID,
		workloads.StopWorkloadInstanceJSONRequestBody{TerminationGrace: nil},
	)
	if err != nil {
		return nil, serverfailure.ServerError(err)
	}

	if resp.JSON200 == nil {
		return nil, serverfailure.AnswerError()
	}

	return resp.JSON200, nil
}

func baseRequest(fake *fakeServer, out, errOut, errs io.Writer) run.Request {
	return run.Request{
		Spec: run.Spec{
			Image:       testImage,
			VCPUs:       2,
			Memory:      "4GiB",
			LLMProfile:  testProfile,
			GitHubToken: testSecretName,
			Command:     []string{"/bin/agent"},

			StdinContent: nil,
			Remove:       false,
		},
		Input:        nil,
		Ops:          fakeOps(fake),
		PollInterval: time.Millisecond,
		Out:          out,
		ErrOut:       errOut,
		Errors:       errs,
	}
}

func TestRunSuccessStreamsAndWaitsForEnd(t *testing.T) {
	t.Parallel()

	var stdout, stderr, errs strings.Builder

	claimed := new(workloads.WorkloadInstance)
	claimed.Id = testInstanceID
	claimed.WorkloadID = testWorkloadID
	claimed.State = workloads.WorkloadInstanceStateClaimed

	fake := newFakeServer()
	fake.stdout = "hello world\n"
	fake.stderr = "note\n"
	fake.instances = []*workloads.WorkloadInstance{
		claimed,
		endedInstance(workloads.WorkloadInstanceOutcomeSucceeded, 0, ""),
	}

	err := run.Run(t.Context(), fake, baseRequest(fake, &stdout, &stderr, &errs))
	code := cli.Exit(err, &errs, cli.OutputMode{Format: "", Agent: false})

	if code != 0 || stdout.String() != "hello world\n" || stderr.String() != "note\n" ||
		errs.String() != "" || fake.stopCalls != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q, errs %q, stops %d",
			code, stdout.String(), stderr.String(), errs.String(), fake.stopCalls)
	}
}

type outcomeCase struct {
	name     string
	instance *workloads.WorkloadInstance
	missing  bool
	wantCode int
	wantErr  string
}

func outcomeCases() []outcomeCase {
	return []outcomeCase{
		{
			name:     "child exit 7",
			instance: endedInstance(workloads.WorkloadInstanceOutcomeFailed, 7, ""),
			missing:  false,
			wantCode: 7,
			wantErr:  "",
		},
		{
			name:     "child exit 137 with missing output",
			instance: endedInstance(workloads.WorkloadInstanceOutcomeFailed, 137, ""),
			missing:  true,
			wantCode: 137,
			wantErr:  "error: output-missing: Some output from the workload was lost.\n",
		},
		{
			name:     "child exit 0 with missing output",
			instance: endedInstance(workloads.WorkloadInstanceOutcomeSucceeded, 0, ""),
			missing:  true,
			wantCode: 125,
			wantErr:  "error: output-missing: Some output from the workload was lost.\n",
		},
		{
			name:     "failed without exit code",
			instance: endedInstance(workloads.WorkloadInstanceOutcomeFailed, -1, "OutOfMemory"),
			missing:  false,
			wantCode: 125,
			wantErr:  "error: workload-failed: workload ended with outcome Failed (reason: OutOfMemory)\n",
		},
	}
}

func TestRunOutcomesAndExitCodes(t *testing.T) {
	t.Parallel()

	errMissing := cli.NewCodeError("output-missing", "Some output from the workload was lost.")

	for _, test := range outcomeCases() {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr, errs strings.Builder

			fake := newFakeServer()
			fake.instances = []*workloads.WorkloadInstance{test.instance}

			if test.missing {
				fake.followErr = errMissing
			}

			err := run.Run(t.Context(), fake, baseRequest(fake, &stdout, &stderr, &errs))
			code := cli.Exit(err, &errs, cli.OutputMode{Format: "", Agent: false})

			if code != test.wantCode || errs.String() != test.wantErr || fake.stopCalls != 0 {
				t.Errorf("code %d (want %d), errs %q (want %q), stops %d",
					code, test.wantCode, errs.String(), test.wantErr, fake.stopCalls)
			}
		})
	}
}

func TestRunCreateFailure(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name  string
		setup func(*fakeServer)
		want  string
	}{
		{
			name:  "server refused",
			setup: func(f *fakeServer) { f.createErr = errNoWorker },
			want:  "error: no-worker-fits: no worker fits\n",
		},
		{
			name:  "empty answer",
			setup: func(f *fakeServer) { f.createEmpty = true },
			want:  "error: server-answer: ",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr, errs strings.Builder

			fake := newFakeServer()
			test.setup(fake)

			err := run.Run(t.Context(), fake, baseRequest(fake, &stdout, &stderr, &errs))
			code := cli.Exit(err, &errs, cli.OutputMode{Format: "", Agent: false})

			if code != 125 || !strings.HasPrefix(errs.String(), test.want) ||
				fake.logCalls != 0 || fake.stopCalls != 0 {
				t.Errorf("code %d, errs %q, logs %d, stops %d",
					code, errs.String(), fake.logCalls, fake.stopCalls)
			}
		})
	}
}

func TestRunStopOnInterruptWhileStreaming(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var stdout, stderr, errs strings.Builder

	fake := newFakeServer()
	fake.followOpen = true

	done := make(chan error, 1)

	go func() {
		done <- run.Run(ctx, fake, baseRequest(fake, &stdout, &stderr, &errs))
	}()

	time.Sleep(15 * time.Millisecond)
	cancel()

	err := <-done
	code := cli.Exit(err, &errs, cli.OutputMode{Format: "", Agent: false})

	if code != 2 || fake.stopCalls != 1 || !fake.stopCtxLive ||
		fake.stoppedID != testWorkloadID || fake.stoppedRun != testInstanceID {
		t.Errorf("code %d, stops %d, live %t, id %q, instance %q, errs %q",
			code, fake.stopCalls, fake.stopCtxLive, fake.stoppedID, fake.stoppedRun, errs.String())
	}
}

func TestRunStopOnInterruptAfterCreate(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var stdout, stderr, errs strings.Builder

	fake := newFakeServer()
	fake.onCreate = cancel
	fake.stopErr = errStopFailed

	err := run.Run(ctx, fake, baseRequest(fake, &stdout, &stderr, &errs))
	code := cli.Exit(err, &errs, cli.OutputMode{Format: "", Agent: false})

	if code != 2 || fake.stopCalls != 1 || !fake.stopCtxLive || fake.logCalls != 0 ||
		!strings.Contains(errs.String(), "warning: could not stop workload "+testWorkloadID) {
		t.Errorf("code %d, stops %d, live %t, logs %d, errs %q",
			code, fake.stopCalls, fake.stopCtxLive, fake.logCalls, errs.String())
	}
}

// Only a create without an answer can have made a workload that nobody can stop.
func TestRunCreateWithoutAnswer(t *testing.T) {
	t.Parallel()

	const (
		unsure = "error: interrupted: the server may have created the workload; " +
			"check afakt-next workload list\n"
		refused = "error: no-worker-fits: no worker fits\n"
	)

	lost := fmt.Errorf("%w: %w", sdk.ErrUnknownResult, context.Canceled)

	for _, test := range []struct {
		name      string
		interrupt bool
		failure   error
		code      int
		want      string
	}{
		{"interrupted", true, lost, 2, unsure},
		{"refused during an interrupt", true, errNoWorker, 125, refused},
		{
			"lost without an interrupt", false, sdk.ErrUnknownResult, 125,
			"error: failure: " + sdk.ErrUnknownResult.Error() + "\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			var stdout, stderr, errs strings.Builder

			fake := newFakeServer()
			request := baseRequest(fake, &stdout, &stderr, &errs)
			request.Ops.Create = func(
				context.Context, run.Server, run.Spec,
			) (*workloads.Workload, error) {
				if test.interrupt {
					cancel()
				}

				return nil, test.failure
			}

			err := run.Run(ctx, fake, request)
			code := cli.Exit(err, &errs, cli.OutputMode{Format: "", Agent: false})

			if code != test.code || errs.String() != test.want || fake.stopCalls != 0 {
				t.Errorf("code %d, errs %q, stops %d", code, errs.String(), fake.stopCalls)
			}

			hinted := cli.Hint(err) == "afakt-next workload list"
			if hinted != (test.want == unsure) {
				t.Errorf("hint %q", cli.Hint(err))
			}
		})
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errBrokenPipe }

func TestRunStopOnLostOutput(t *testing.T) {
	t.Parallel()

	var stderr, errs strings.Builder

	fake := newFakeServer()
	fake.stdout = "hi"

	err := run.Run(t.Context(), fake, baseRequest(fake, failingWriter{}, &stderr, &errs))
	code := cli.Exit(err, &errs, cli.OutputMode{Format: "", Agent: false})

	if code != 125 || fake.stopCalls != 1 || !fake.stopCtxLive {
		t.Errorf("code %d, stops %d, live %t, errs %q",
			code, fake.stopCalls, fake.stopCtxLive, errs.String())
	}
}

func TestRunStopOnReadInstanceError(t *testing.T) {
	t.Parallel()

	var stdout, stderr, errs strings.Builder

	fake := newFakeServer()
	fake.readInstanceErr = errStopFailed

	err := run.Run(t.Context(), fake, baseRequest(fake, &stdout, &stderr, &errs))
	code := cli.Exit(err, &errs, cli.OutputMode{Format: "", Agent: false})

	if code != 125 || fake.stopCalls != 1 || !fake.stopCtxLive {
		t.Errorf("code %d, stops %d, live %t, errs %q",
			code, fake.stopCalls, fake.stopCtxLive, errs.String())
	}
}

// removeCase is one end of a run, with what has to follow.
type removeCase struct {
	name    string
	remove  bool
	set     func(*fakeServer, context.CancelFunc)
	code    int
	awaited int
	warns   bool
}

const filesStay = "files are left"

func removeCases() []removeCase {
	return []removeCase{
		{name: "kept", remove: false, set: nil, code: 0, awaited: 0, warns: false},
		{name: "succeeded", remove: true, set: nil, code: 0, awaited: 1, warns: false},
		{
			name: "failed with files left", remove: true,
			set: func(fake *fakeServer, _ context.CancelFunc) {
				fake.instances = []*workloads.WorkloadInstance{
					endedInstance(workloads.WorkloadInstanceOutcomeFailed, 7, ""),
				}
				fake.awaitErr = cli.NewCodeError("failure", filesStay)
			},
			code: 7, awaited: 1, warns: true,
		},
		{
			name: "interrupted", remove: true,
			set: func(fake *fakeServer, cancel context.CancelFunc) {
				fake.onCreate = cancel
			},
			code: 2, awaited: 1, warns: false,
		},
		{
			name: "not created", remove: true,
			set: func(fake *fakeServer, _ context.CancelFunc) {
				fake.createErr = errNoWorker
			},
			code: 125, awaited: 0, warns: false,
		},
	}
}

// With --rm, every end waits for the deletion, and keeps the command's status.
func TestRunAwaitsDeletion(t *testing.T) {
	t.Parallel()

	for _, test := range removeCases() {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			checkRemoveCase(t, test)
		})
	}
}

func checkRemoveCase(t *testing.T, test removeCase) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var stdout, stderr, errs strings.Builder

	fake := newFakeServer()
	if test.set != nil {
		test.set(fake, cancel)
	}

	request := baseRequest(fake, &stdout, &stderr, &errs)
	request.Spec.Remove = test.remove

	err := run.Run(ctx, fake, request)
	code := cli.Exit(err, &errs, cli.OutputMode{Format: "", Agent: false})

	if code != test.code || len(fake.awaited) != test.awaited ||
		test.awaited > 0 && !fake.awaitLive {
		t.Errorf("code %d, awaited %v, live %t, errs %q",
			code, fake.awaited, fake.awaitLive, errs.String())
	}

	if test.warns != strings.Contains(errs.String(), "warning: "+filesStay) {
		t.Errorf("errs %q", errs.String())
	}
}
