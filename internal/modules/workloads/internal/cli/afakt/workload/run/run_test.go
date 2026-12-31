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
	"sync"
	"sync/atomic"
	"testing"
	"time"

	module "go.tbhb.dev/afakt/internal/modules/workloads"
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

	mu      sync.Mutex // Guards what follows, and the counts of stops.
	stops   []workloads.StopWorkloadInstanceJSONRequestBody
	stopped chan struct{} // Closes at the first stop.
	alive   atomic.Int64  // The signs of life.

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
		mu:              sync.Mutex{},
		stops:           nil,
		stopped:         make(chan struct{}),
		alive:           atomic.Int64{},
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
	_ context.Context,
	_ *workloads.CreateWorkloadParams,
	body workloads.CreateWorkloadJSONRequestBody,
	_ ...workloads.RequestEditorFn,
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

func (f *fakeServer) ReadWorkloadOutput(
	context.Context, workloads.WorkloadID, workloads.InstanceID,
	workloads.ReadWorkloadOutputParamsStream, *workloads.ReadWorkloadOutputParams,
	...workloads.RequestEditorFn,
) (*http.Response, error) {
	return new(http.Response), nil
}

func (f *fakeServer) GetWorkloadInstanceWithResponse(
	_ context.Context, _ workloads.WorkloadID, _ workloads.InstanceID,
	params *workloads.GetWorkloadInstanceParams, _ ...workloads.RequestEditorFn,
) (*workloads.GetWorkloadInstanceResponse, error) {
	// A sign of life reads the state too, and takes none of the scripted answers.
	if params != nil && params.Attend != nil && *params.Attend {
		f.alive.Add(1)

		return new(workloads.GetWorkloadInstanceResponse), nil
	}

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
	ctx context.Context, workload workloads.WorkloadID, instance workloads.InstanceID,
	body workloads.StopWorkloadInstanceJSONRequestBody, _ ...workloads.RequestEditorFn,
) (*workloads.StopWorkloadInstanceResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.stops = append(f.stops, body)
	if len(f.stops) == 1 {
		close(f.stopped)
	}

	f.stopCalls++
	f.stopCtxLive = ctx.Err() == nil
	f.stoppedID = workload
	f.stoppedRun = instance

	if f.stopErr != nil {
		return nil, f.stopErr
	}

	resp := new(workloads.StopWorkloadInstanceResponse)
	resp.JSON200 = endedInstance(workloads.WorkloadInstanceOutcomeStopped, -1, "StoppedByUser")

	return resp, nil
}

// bodies returns what each stop so far has asked for.
func (f *fakeServer) bodies() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	asked := make([]string, 0, len(f.stops))

	for _, body := range f.stops {
		signal, grace := "", ""
		if body.Signal != nil {
			signal = string(*body.Signal)
		}

		if body.TerminationGrace != nil {
			grace = *body.TerminationGrace
		}

		asked = append(asked, signal+" "+grace)
	}

	return asked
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
	}
}

func fakeCreate(
	ctx context.Context, server run.Server, spec run.Spec,
) (*workloads.Workload, error) {
	resp, err := server.CreateWorkloadWithResponse(ctx, nil, workloads.WorkloadSpec{
		Type:      workloads.WorkloadSpecTypeJob,
		Resources: workloads.WorkloadResources{Vcpus: spec.VCPUs, Memory: spec.Memory},
		Containers: []workloads.WorkloadContainer{
			{
				Name: "main", Image: spec.Image, Command: spec.Command,
				StdinContent: spec.StdinContent,
			},
		},
		LlmProfile:  nil,
		Credentials: nil,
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
	resp, err := server.GetWorkloadInstanceWithResponse(ctx, workloadID, instanceID, nil)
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
	body workloads.StopWorkloadInstanceJSONRequestBody,
) error {
	resp, err := server.StopWorkloadInstanceWithResponse(ctx, workloadID, instanceID, body)
	if err != nil {
		return serverfailure.ServerError(err)
	}

	if resp.JSON200 == nil {
		return serverfailure.AnswerError()
	}

	return nil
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
		},
		Input:        nil,
		Ops:          fakeOps(fake),
		PollInterval: time.Millisecond,
		Patience:     10 * time.Millisecond,
		Signals:      run.Signals{Interrupts: nil, Gone: nil, TerminateMeansGone: false},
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

			var stdout, stderr, errs strings.Builder

			caught := make(chan module.Signal)
			fake := newFakeServer()
			request := baseRequest(fake, &stdout, &stderr, &errs)
			request.Signals.Interrupts = caught
			request.Ops.Create = func(
				context.Context, run.Server, run.Spec,
			) (*workloads.Workload, error) {
				if test.interrupt {
					caught <- module.Interrupt // Returns once the run has taken it.
				}

				return nil, test.failure
			}

			err := run.Run(t.Context(), fake, request)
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

// A lost server ends the run without a stop: the server stops the workload once it
// has heard nothing from the run.
func TestRunLostServerAsksNoStop(t *testing.T) {
	t.Parallel()

	for name, lose := range map[string]func(*fakeServer){
		"state":  func(f *fakeServer) { f.readInstanceErr = errStopFailed },
		"output": func(f *fakeServer) { f.followErr = errStopFailed },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr, errs strings.Builder

			fake := newFakeServer()
			lose(fake)

			err := run.Run(t.Context(), fake, baseRequest(fake, &stdout, &stderr, &errs))
			code := cli.Exit(err, &errs, cli.OutputMode{Format: "", Agent: false})

			if code != 125 || len(fake.bodies()) != 0 ||
				!strings.Contains(errs.String(), "which stops workload "+testWorkloadID) {
				t.Errorf("code %d, stops %q, errs %q", code, fake.bodies(), errs.String())
			}
		})
	}
}

// A run that was canceled before it subscribed creates nothing.
func TestRunCanceledBeforeCreate(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	var stdout, stderr, errs strings.Builder

	fake := newFakeServer()
	fake.createErr = errNoWorker

	err := run.Run(ctx, fake, baseRequest(fake, &stdout, &stderr, &errs))
	if code := cli.Exit(err, &errs, cli.OutputMode{Format: "", Agent: false}); code != 2 {
		t.Errorf("code %d, errs %q", code, errs.String())
	}
}
