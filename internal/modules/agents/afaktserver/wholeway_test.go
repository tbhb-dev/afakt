// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.temporal.io/sdk/worker"

	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"

	agentshttp "go.tbhb.dev/afakt/internal/httpapi/agents"
	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/agents/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/store"
	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/telemetry"
	"go.tbhb.dev/afakt/internal/platform/temporalserver"
	"go.tbhb.dev/afakt/internal/platform/testutil/apitest"
	"go.tbhb.dev/afakt/internal/platform/testutil/otlptest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
	wire "go.tbhb.dev/afakt/sdk/go/agents"
)

const (
	project           = "project_01kc000000e008000000000001"
	workloadID        = "workload_01kc000000e008000000000002"
	instanceID        = "workload_instance_01kc000000e008000000000003"
	anotherInstanceID = "workload_instance_01kc000000e008000000000004"
	workerID          = "worker_01kc000000e008000000000004"
	queue             = "agents-test"
	prompt            = "say ready"
	answer            = "ready\n"
	// deadline is how long a launch of a test may take.
	deadline = 90 * time.Second
)

// ready is a profile that a launch can start with.
type ready struct{}

func (ready) Get(context.Context, string, models.Lookup) (models.View, error) {
	var view models.View

	view.State = models.StateReady

	return view, nil
}

// storedPatch is the empty patch of an instance that ends by itself. A run on a
// repository that stored no patch fails.
func storedPatch() *workloads.PatchRef {
	return &workloads.PatchRef{Size: 0, Digest: "sha256:" + strings.Repeat("b", 64)}
}

// fakeWorkloads stands in for the module of workloads. It has one workload, whose worker
// claimed it claimedAgo ago.
type fakeWorkloads struct {
	refusal    error
	failOnce   error
	claimedAgo time.Duration
	status     int // The exit status of an instance that ends by itself.
	instanceID string

	mu sync.Mutex
	// running keeps the instance from ending until a stop, or until it's released.
	running  bool
	stopped  time.Time
	attempts int
	requests []workloads.CreateWorkloadRequest
	input    []byte
	claimed  time.Time
}

func (f *fakeWorkloads) CreateWorkload(
	_ context.Context, request workloads.CreateWorkloadRequest, input []byte,
) (workloads.WorkloadRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	var record workloads.WorkloadRecord

	f.attempts++

	if f.refusal != nil {
		return record, f.refusal
	}

	if f.failOnce != nil {
		err := f.failOnce
		f.failOnce = nil

		return record, err
	}

	f.requests = append(f.requests, request)
	f.input = slices.Clone(input)
	f.claimed = time.Now().Add(-f.claimedAgo)
	record.ID, record.FirstInstanceID = workloadID, instanceID

	if f.instanceID != "" {
		record.FirstInstanceID = f.instanceID
	}

	return record, nil
}

func (f *fakeWorkloads) GetInstance(
	_ context.Context,
	_, instanceKey string,
) (workloads.Instance, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	var instance workloads.Instance

	instance.ID, instance.WorkloadID, instance.WorkerID = instanceKey, workloadID, workerID
	instance.ClaimedAt, instance.State = f.claimed, workloads.InstanceClaimed

	switch {
	case !f.stopped.IsZero():
		instance.State, instance.Outcome = workloads.InstanceEnded, workloads.OutcomeStopped
		instance.StopRequestedAt = f.stopped
	case !f.running:
		instance.State, instance.Outcome = workloads.InstanceEnded, workloads.OutcomeSucceeded
		instance.ExitCode, instance.Patch.Stored = new(f.status), storedPatch()
	}

	return instance, nil
}

func (f *fakeWorkloads) ReadOutput(
	_ context.Context, query workloads.OutputQuery,
) (workloads.OutputSlice, error) {
	whole := ""
	if query.Stream == workloads.Stdout {
		whole = answer
	}

	return workloads.OutputSlice{
		Data: []byte(whole[query.Offset:]), End: int64(len(whole)), State: workloads.StreamComplete,
	}, nil
}

func (f *fakeWorkloads) StopInstance(context.Context, string, string, time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.stopped = time.Now()

	return nil
}

func (*fakeWorkloads) ReadPatch(context.Context, string, string) ([]byte, error) {
	return nil, workloads.ErrNoPatch
}

func (f *fakeWorkloads) release() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.running = false
}

func (f *fakeWorkloads) seen() ([]workloads.CreateWorkloadRequest, []byte, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.requests), slices.Clone(f.input), !f.stopped.IsZero()
}

// server is the module on a database of its own, with an embedded Temporal.
type server struct {
	module   *afaktserver.Module
	saved    *database.DB
	temporal temporalserver.Running
}

func open(t *testing.T, work *fakeWorkloads) server {
	t.Helper()

	log := slog.New(slog.DiscardHandler)
	saved := sqlitetest.Open(t, afaktserver.Migrations())

	temporal, err := temporalserver.Open(t.Context(), "", "", "test", t.TempDir(), log)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		err := temporal.Stop()
		if err != nil {
			t.Error(err)
		}
	})

	module, err := afaktserver.New(afaktserver.Deps{
		DB: saved.For("agents"), Temporal: temporal.Client, TaskQueue: queue, Profiles: ready{},
		Workloads: work, ProjectID: project, Log: log, Telemetry: nil,
	})
	if err != nil {
		panic(err)
	}

	return server{module: module, saved: saved, temporal: temporal}
}

// startWorker runs the module's workflow until the returned function, which cancels
// running activities as a stop of the server does.
func (srv server) startWorker(t *testing.T) func() {
	t.Helper()

	activities, cancel := context.WithCancel(context.Background())

	var options worker.Options

	options.BackgroundActivityContext, options.WorkerStopTimeout = activities, 10*time.Second

	made := worker.New(srv.temporal.Client, queue, options)
	srv.module.RegisterTemporal(made)

	err := made.Start()
	if err != nil {
		cancel()
		t.Fatal(err)
	}

	stop := sync.OnceFunc(func() {
		cancel()
		made.Stop()
	})
	t.Cleanup(stop)

	return stop
}

func launch() agents.Launch {
	return agents.Launch{
		LaunchID: "", Harness: agents.Claude, LLMProfile: "claude-code:primary",
		ImageDigest: "sha256:" + strings.Repeat("a", 64), Prompt: prompt, TimeLimitSeconds: 0,
		Model: "hidden-model", Workspace: &workloads.JobWorkspace{Git: &workloads.JobGit{
			Repository: "https://example.test/hidden-owner/hidden-repo.git",
			Ref:        "", Branch: "", CreateBranch: false,
		}},
	}
}

func (srv server) submit(t *testing.T) string {
	t.Helper()

	launchID, err := srv.module.Submit(t.Context(), launch())
	if err != nil {
		t.Fatal(err)
	}

	return launchID
}

// await reads the launch's result until it has one.
func (srv server) await(t *testing.T, launchID string) agents.Result {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), deadline)
	defer cancel()

	for {
		result, err := srv.module.Result(ctx, launchID)

		switch {
		case err == nil:
			return result
		case !errors.Is(err, agents.ErrLaunchPending):
			t.Fatalf("read the result: %v", err)
		}
	}
}

// A submitted launch runs in a workload, and its result says that it succeeded.
func TestWholeLaunch(t *testing.T) {
	t.Parallel()

	work := new(fakeWorkloads)
	srv := open(t, work)
	srv.startWorker(t)

	launchID := srv.submit(t)
	result := srv.await(t, launchID)

	want := agents.Result{
		LaunchID: launchID, Worker: workerID, WorkloadID: workloadID,
		Outcome: agents.Succeeded, ExitCode: new(0), Stdout: answer, Stderr: "", Reason: "",
		Patch: storedPatch(),
	}
	if !reflect.DeepEqual(result, want) {
		t.Errorf("result %+v", result)
	}

	checkAsked(t, work, launchID)
	checkTask(t, srv, launchID)
	checkLaunchBinding(t, srv, launchID)
}

// checkTask checks that the launch's task ended as the launch did.
func checkTask(t *testing.T, srv server, launchID string) {
	t.Helper()

	saved := store.New(srv.saved.For("agents"))

	record, err := saved.GetLaunch(t.Context(), project, launchID)
	if err != nil {
		t.Fatal(err)
	}

	task, err := saved.GetTask(t.Context(), project, record.AgentID)
	if err != nil || task.State != agents.TaskEnded || task.Outcome != agents.Succeeded ||
		!reflect.DeepEqual(task.ExitCode, new(0)) || task.LaunchID != launchID {
		t.Errorf("task %+v, %v", task, err)
	}
}

func checkLaunchBinding(t *testing.T, srv server, launchID string) {
	t.Helper()

	record, err := store.New(srv.saved.For("agents")).GetLaunch(t.Context(), project, launchID)
	if err != nil {
		t.Fatal(err)
	}

	got, err := srv.module.LaunchForInstance(t.Context(), instanceID)
	if !strings.HasPrefix(got.AgentID, "agent_") || got.AgentID != record.AgentID ||
		got.LaunchID != launchID || err != nil {
		t.Errorf("ended launch binding: %+v, %v", got, err)
	}

	got, err = srv.module.LaunchForInstance(t.Context(), anotherInstanceID)

	var none agents.LaunchIdentity

	if got != none || !errors.Is(err, agents.ErrLaunchNotFound) {
		t.Errorf("unbound instance: %+v, %v", got, err)
	}
}

// checkAsked checks what the module asked of workloads for one launch.
func checkAsked(t *testing.T, work *fakeWorkloads, launchID string) {
	t.Helper()

	requests, input, stopped := work.seen()
	if len(requests) != 1 || string(input) != prompt || stopped {
		t.Fatalf("workloads got %+v, input %q, stopped %t", requests, input, stopped)

		return // nilaway doesn't see that t.Fatalf ends the test.
	}

	spec := requests[0].Spec
	if requests[0].RequestKey != launchID || spec.LLMProfile != "claude-code:primary" ||
		spec.Resources.VCPUs != 4 || len(spec.Containers) != 1 {
		t.Fatalf("request %+v", requests[0])

		return
	}

	main := spec.Containers[0]
	if main.Image != workloads.PrivateImage+"@"+launch().ImageDigest ||
		strings.Contains(strings.Join(main.Command, " "), prompt) {
		t.Errorf("container %+v", main)
	}
}

func (f *fakeWorkloads) tries() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.attempts
}

// A workload that workloads refuses ends the launch at once as failed, without retrying.
func TestRefusedLaunch(t *testing.T) {
	t.Parallel()

	const store = "afakt-next secret create github-packages-token NAME"

	image := workloads.PrivateImage + "@" + launch().ImageDigest
	refuse := func(cause error) error {
		return &workloads.RefusedImageError{Image: image, Cause: cause}
	}

	for reason, test := range map[string]struct {
		err     error
		needles []string
	}{
		"workload-not-started": {workloads.ErrInvalidWorkload, nil},
		"image-token-missing": {
			refuse(&workloads.ImageError{Kind: workloads.ErrNoImageToken, Reason: ""}),
			[]string{image, store},
		},
		"image-token-refused": {
			refuse(&workloads.ImageError{Kind: workloads.ErrImageRefused, Reason: ""}),
			[]string{image, store},
		},
		"image-not-found": {
			refuse(&workloads.ImageError{Kind: workloads.ErrImageNotFound, Reason: ""}),
			[]string{image},
		},
		"image-processor-mismatch": {
			refuse(&workloads.ProcessorError{Image: []string{"arm64"}, Workers: []string{"amd64"}}),
			[]string{image},
		},
	} {
		t.Run(reason, func(t *testing.T) {
			t.Parallel()

			work := new(fakeWorkloads)
			work.refusal = test.err
			srv := open(t, work)
			srv.startWorker(t)

			result := srv.await(t, srv.submit(t))
			if result.Outcome != agents.Failed || result.Reason != reason ||
				result.WorkloadID != "" || result.ExitCode != nil || work.tries() != 1 {
				t.Errorf("result %+v after %d tries", result, work.tries())
			}

			for _, needle := range test.needles {
				if !strings.Contains(result.Message, needle) {
					t.Errorf("message %q lacks %q", result.Message, needle)
				}
			}
		})
	}
}

// Liveness: an unreachable registry doesn't end the launch; the activity retries and
// succeeds once the registry answers.
func TestUnreachableImageRetries(t *testing.T) {
	t.Parallel()

	work := new(fakeWorkloads)
	work.failOnce = &workloads.RefusedImageError{
		Image: workloads.PrivateImage + "@" + launch().ImageDigest,
		Cause: &workloads.ImageError{Kind: workloads.ErrImageUnreachable, Reason: ""},
	}
	srv := open(t, work)
	srv.startWorker(t)

	result := srv.await(t, srv.submit(t))
	if result.Outcome != agents.Succeeded || work.tries() != 2 {
		t.Errorf("result %+v after %d tries", result, work.tries())
	}
}

// The server stops a workload whose work's time is over.
func TestOvertimeLaunch(t *testing.T) {
	t.Parallel()

	work := new(fakeWorkloads)
	work.claimedAgo, work.running = time.Hour, true
	srv := open(t, work)
	srv.startWorker(t)

	result := srv.await(t, srv.submit(t))
	if result.Outcome != agents.TimedOut || result.Reason != "time-limit" {
		t.Errorf("result %+v", result)
	}

	_, _, stopped := work.seen()
	if !stopped {
		t.Error("nothing stopped the instance")
	}
}

// Liveness: a launch that was recorded without a workflow gets one from the sweep.
func TestSweptLaunch(t *testing.T) {
	t.Parallel()

	srv := open(t, new(fakeWorkloads))
	srv.startWorker(t)

	left := launch()
	left.LaunchID, left.TimeLimitSeconds = "agent_launch_01kc000000e008000000000005", 60

	var task agents.Task

	task.AgentID, task.ProjectID = "agent_01kc000000e008000000000005", project
	task.LaunchID, task.CreatedAt = left.LaunchID, time.Now()

	handle := srv.saved.For("agents")
	saved := store.New(handle)

	err := handle.InTx(t.Context(), func(ctx context.Context) error {
		err := saved.InsertLaunch(ctx, agents.LaunchRecord{
			ProjectID: project, AgentID: task.AgentID, Launch: left, CreatedAt: task.CreatedAt,
			WorkloadID: "", InstanceID: "", TraceParent: "",
			Result: agents.Result{
				LaunchID: left.LaunchID, Worker: "", WorkloadID: "", Outcome: "", ExitCode: nil,
				Stdout: "", Stderr: "", Reason: "",
			},
		})

		return errors.Join(err, saved.InsertTask(ctx, task))
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	ran := make(chan error, 1)

	go func() { ran <- srv.module.Run(ctx) }()

	result := srv.await(t, left.LaunchID)
	if result.Outcome != agents.Succeeded {
		t.Errorf("result %+v", result)
	}

	cancel()

	err = <-ran
	if err != nil {
		t.Error(err)
	}
}

// Liveness: a launch goes on after a restart of the server's worker, and gets no second
// workload.
func TestLaunchAfterRestart(t *testing.T) {
	t.Parallel()

	work := new(fakeWorkloads)
	work.running = true
	srv := open(t, work)
	stop := srv.startWorker(t)

	launchID := srv.submit(t)

	_, err := srv.module.Result(t.Context(), launchID)
	if !errors.Is(err, agents.ErrLaunchPending) {
		t.Fatalf("a running launch: %v", err)
	}

	stop()
	work.release()
	srv.startWorker(t)

	result := srv.await(t, launchID)
	if requests, _, _ := work.seen(); result.Outcome != agents.Succeeded || len(requests) != 1 {
		t.Errorf("result %+v after %d creates", result, len(requests))
	}
}

// restarted is srv with a new module that records to got and log. The function that it
// returns stops its worker, and sends the rest.
func (srv server) restarted(
	t *testing.T, work *fakeWorkloads, got otlptest.Collector, log *bytes.Buffer,
) (server, *telemetry.HTTP, func()) {
	t.Helper()

	logger, providers, startErr := telemetry.Start(t.Context(), telemetry.Program{
		Service: "test", Version: "test", Stderr: log, Level: slog.LevelInfo, Format: "json",
		Lookup: func(name string) (string, bool) {
			return got.URL, name == "OTEL_EXPORTER_OTLP_ENDPOINT"
		},
	})
	module, newErr := afaktserver.New(afaktserver.Deps{
		DB: srv.saved.For("agents"), Temporal: srv.temporal.Client, TaskQueue: queue,
		Profiles: ready{}, Workloads: work, ProjectID: project,
		Log: logger, Telemetry: providers,
	})

	srv.module = module

	if startErr != nil || newErr != nil {
		panic(errors.Join(startErr, newErr))
	}

	stop := srv.startWorker(t)

	return srv, providers.Requests(), func() {
		stop()
		providers.Stop(t.Context(), deadline)
	}
}

func (srv server) submitHTTP(t *testing.T, recorder *telemetry.HTTP) (string, string) {
	t.Helper()

	log := slog.New(slog.DiscardHandler)

	handler, err := agentshttp.New(agentshttp.Deps{Log: log, Launches: srv.module})
	if err != nil {
		panic(err)
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)
	client := apitest.Serve(t, log, mux, httpserver.Options{Record: recorder})

	api, err := wire.NewClientWithResponses(client.URL(), wire.WithHTTPClient(client))
	if err != nil {
		panic(err)
	}

	body := `{"harness":"claude","llmProfile":"claude-code:primary","prompt":"` + prompt + `",` +
		`"imageDigest":"` + launch().ImageDigest + `","workspace":{"git":{"repository":"` +
		launch().Workspace.Git.Repository + `"}}}`
	input := strings.NewReader(body)
	got, err := api.SubmitAgentLaunchWithBodyWithResponse(t.Context(), "application/json", input)

	if err != nil || got == nil || got.JSON202 == nil {
		t.Fatalf("submit: %v, %v", got, err)

		return "", ""
	}

	return got.JSON202.LaunchID, got.HTTPResponse.Header.Get(telemetry.TraceHeader)
}

// A launch has its two spans and two log lines in one trace, also with a restart of the
// server between them, and without a workload. A launch through the API shares the request's
// trace. None of the launch records holds the prompt, the output,
// why it failed, a URL, the model's name, or the repository's path. The end of a failed launch has an error
// status and error.type, and the end of a successful one has neither. A refused workload
// also gets a warning with its reason, which doesn't hold the value that was refused.
func TestLaunchRecords(t *testing.T) {
	t.Parallel()

	var log bytes.Buffer

	got, work := otlptest.Start(t), new(fakeWorkloads)
	work.refusal = fmt.Errorf("%w: the password hunter2", workloads.ErrImageNotFound)
	first := open(t, work)
	srv, recorder, stop := first.restarted(t, work, got, &log)
	refused := srv.submit(t)
	result := srv.await(t, refused)
	work.refusal, work.status = nil, 1 // Nothing reads them now.
	failed := srv.submit(t)
	srv.await(t, failed)

	work.status, work.running, work.instanceID = 0, true, anotherInstanceID
	ran, requestTrace := srv.submitHTTP(t, recorder)

	stop()
	work.release()

	srv, _, stop = first.restarted(t, work, got, &log)
	srv.await(t, ran)
	stop()

	warned := regexp.MustCompile(`.*"msg":"no workload for an agent launch".*\n`)
	warning := warned.FindString(log.String())

	if !strings.Contains(warning, `"launch_id":"`+refused+`"`) ||
		!strings.Contains(warning, `"reason":"`+result.Reason+`"`) ||
		strings.Contains(warning, "hunter2") {
		t.Errorf("the warning: %q", warning)
	}

	spans, found, marked := spansOf(got)

	ids := bytes.Join(slices.Concat(found[agentshttp.SubmitRoute], found[ran]), nil)
	if hex.EncodeToString(ids) != strings.Repeat(requestTrace, 3) {
		t.Errorf("trace %s, request and launch spans %x", requestTrace, ids)
	}

	lines := warned.ReplaceAllString(log.String(), "")
	checkOneTrace(t, found, marked, lines,
		map[string]string{refused: "image-not-found", failed: "failed", ran: ""})

	for _, hidden := range []string{
		prompt, "ready", result.Message, "harness-failed", "https:", "hunter2", "hidden-",
	} {
		if strings.Contains(spans, hidden) || strings.Contains(log.String(), hidden) {
			t.Errorf("a record holds %q: %s", hidden, spans+lines)
		}
	}
}

// spansOf reads the spans that got has. It returns them as text, with the trace ID of each
// launch's spans, and with the status and error.type of those that have one.
func spansOf(got otlptest.Collector) (string, map[string][][]byte, map[string]string) {
	var text strings.Builder

	found, marked := map[string][][]byte{}, map[string]string{}

	for len(got.Traces) > 0 {
		sent := <-got.Traces
		text.WriteString(sent.String())

		for _, scope := range sent.GetResourceSpans()[0].GetScopeSpans() {
			for _, span := range scope.GetSpans() {
				launchID := agentshttp.SubmitRoute
				if span.GetName() != agentshttp.SubmitRoute {
					launchID = span.GetAttributes()[0].GetValue().GetStringValue()
				}

				found[launchID] = append(found[launchID], span.GetTraceId())
				marked[launchID] += spanMark(span)
			}
		}
	}

	return text.String(), found, marked
}

func spanMark(span *tracepb.Span) string {
	mark := []string{span.GetStatus().GetCode().String()}
	for _, field := range span.GetAttributes() {
		if field.GetKey() == "error.type" {
			mark = append(mark, field.GetValue().GetStringValue())
		}
	}

	if all := strings.Join(mark, " "); all != "STATUS_CODE_UNSET" {
		return span.GetName() + " " + all
	}

	return ""
}

// checkOneTrace looks for both spans and both lines of each launch in one trace, with the
// error.type of its failure on the end of each.
func checkOneTrace(
	t *testing.T, found map[string][][]byte, marked map[string]string,
	log string, launches map[string]string,
) {
	t.Helper()

	errorType := regexp.MustCompile(`"error\.type":"[^"]*"`)

	for launchID, failure := range launches {
		lines := slices.DeleteFunc(strings.Split(log, "\n"), func(line string) bool {
			return !strings.Contains(line, launchID)
		})

		ids, both := found[launchID], strings.Join(lines, "")
		if len(ids) != 2 || !slices.Equal(ids[0], ids[1]) || len(lines) != 2 ||
			strings.Count(both, `"trace_id":"`+hex.EncodeToString(ids[0])) != 2 ||
			strings.Count(both, `"afakt.repository.host":"example.test"`) != 2 {
			t.Errorf("the spans and lines of %s: %x and %q", launchID, ids, lines)
		}

		span, line := "", []string(nil)
		if failure != "" {
			span = "agent_launch.end STATUS_CODE_ERROR " + failure
			line = []string{`"error.type":"` + failure + `"`}
		}

		if marked[launchID] != span || !slices.Equal(errorType.FindAllString(both, -1), line) {
			t.Errorf("the failure of %s, want %q: %q and %q",
				launchID, failure, marked[launchID], lines)
		}
	}
}
