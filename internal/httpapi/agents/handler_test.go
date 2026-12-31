// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agents_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	server "go.tbhb.dev/afakt/internal/httpapi/agents"
	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/testutil/apitest"
)

const (
	launchID = "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzz"
	requests = "/api/v1/agent-launch-requests"
	result   = "/api/v1/agent-launches/" + launchID + "/result"
	private  = "MADEUPforthistest0123456789"
)

// launches stands in for the module of agents.
type launches struct {
	got    agents.Launch
	id     string
	err    error
	result agents.Result
}

func (l *launches) Submit(_ context.Context, launch agents.Launch) (string, error) {
	l.got = launch

	return l.id, l.err
}

func (l *launches) Result(context.Context, string) (agents.Result, error) {
	return l.result, l.err
}

// api serves the routes on a Unix socket, as the server does.
type api struct {
	client *http.Client
	log    *apitest.Log
}

func serve(t *testing.T, module *launches) api {
	t.Helper()

	log := new(apitest.Log)

	handler, err := server.New(server.Deps{Log: log.Logger(), Launches: module})
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	// A socket's path has a short limit, which a test's own folder can pass.
	folder, err := os.MkdirTemp("/tmp", "agents")
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	socket := filepath.Join(folder, "s")
	served := httpserver.New(log.Logger(), mux, httpserver.Options{
		Socket:     socket,
		BodyLimits: map[string]int64{server.SubmitRoute: server.MaxLaunch},
	})

	err = served.Start(t.Context())
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() { done <- served.Run(ctx) }()

	t.Cleanup(func() {
		stop()

		err := <-done
		if err != nil {
			t.Error(err)
		}
	})

	var transport http.Transport

	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		var dialer net.Dialer

		return dialer.DialContext(ctx, "unix", socket)
	}
	t.Cleanup(transport.CloseIdleConnections)

	var client http.Client

	client.Transport = &transport

	return api{client: &client, log: log}
}

type answer struct {
	status         int
	location, body string
}

func (a api) call(t *testing.T, method, path, body string) answer {
	t.Helper()

	request, err := http.NewRequestWithContext(
		t.Context(), method, "http://afakt"+path, strings.NewReader(body),
	)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	request.Header.Set("Content-Type", "application/json")

	response, err := a.client.Do(request)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	defer func() { _ = response.Body.Close() }()

	read, err := io.ReadAll(response.Body)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return answer{
		status: response.StatusCode, location: response.Header.Get("Location"), body: string(read),
	}
}

// body is a launch request, with more members.
func body(more string) string {
	return `{"harness":"claude","llmProfile":"claude-code:primary","imageDigest":"sha256:x",` +
		`"prompt":"go"` + more + `}`
}

func (got answer) is(status int, code, field string) bool {
	var problem struct {
		Code   string `json:"code"`
		Errors []struct {
			Field string `json:"field"`
		} `json:"errors"`
	}

	if json.Unmarshal([]byte(got.body), &problem) != nil || got.status != status ||
		problem.Code != code {
		return false
	}

	if field == "" {
		return len(problem.Errors) == 0
	}

	return len(problem.Errors) == 1 && problem.Errors[0].Field == field
}

func TestSubmit(t *testing.T) {
	t.Parallel()

	module := &launches{id: launchID}
	served := serve(t, module)

	got := served.call(t, http.MethodPost, requests, body(`,"model":"big","effort":"max",`+
		`"timeLimitSeconds":90,"repository":{"folder":"/r","commit":"`+strings.Repeat("a", 40)+
		`"},"harnessSettings":{"allowedCommands":[{"command":"cat","refusedOptions":["-n"]}]}`))
	if got.status != http.StatusAccepted || got.location != result ||
		!strings.Contains(got.body, launchID) {
		t.Fatalf("accepted: %+v", got)
	}

	want := agents.Launch{
		Harness: "claude", LLMProfile: "claude-code:primary", ImageDigest: "sha256:x",
		Prompt: "go", TimeLimitSeconds: 90, RepositoryCommit: strings.Repeat("a", 40),
		Model: "big", Effort: "max",
		HarnessSettings: agents.HarnessSettings{AllowedCommands: []agents.AllowedCommand{
			{Command: "cat", RefusedOptions: []string{"-n"}},
		}},
	}
	if !reflect.DeepEqual(module.got, want) {
		t.Errorf("submitted %+v", module.got)
	}

	// An empty list allows no command, and no list allows each one.
	served.call(t, http.MethodPost, requests, body(`,"harnessSettings":{"allowedCommands":[]}`))

	if list := module.got.HarnessSettings.AllowedCommands; list == nil || len(list) != 0 {
		t.Errorf("an empty list: %#v", list)
	}

	served.call(t, http.MethodPost, requests, body(`,"harnessSettings":{}`))

	if list := module.got.HarnessSettings.AllowedCommands; list != nil {
		t.Errorf("no list: %#v", list)
	}
}

// Safety: a request that isn't what the route takes starts nothing. Nobody names a
// worker.
func TestSubmitRefusesRequests(t *testing.T) {
	t.Parallel()

	module := &launches{id: launchID}
	served := serve(t, module)

	for name, test := range map[string]struct {
		path, body, code, field string
		status                  int
	}{
		"a worker":     {requests, body(`,"worker":"alpha"`), "InvalidRequest", "worker", 400},
		"empty model":  {requests, body(`,"model":""`), "InvalidRequest", "model", 400},
		"empty effort": {requests, body(`,"effort":""`), "InvalidRequest", "effort", 400},
		"a null list": {
			requests, body(`,"harnessSettings":{"allowedCommands":null}`), "InvalidRequest", "", 400,
		},
		"no prompt": {requests, `{"harness":"claude"}`, "InvalidRequest", "", 400},
		"no body":   {requests, "", "InvalidRequest", "", 400},
		"a query":   {requests + "?dryRun=true", body(""), "InvalidRequest", "", 400},
		"too large": {
			requests, strings.Repeat(" ", server.MaxLaunch) + body(""), "RequestTooLarge", "", 413,
		},
	} {
		got := served.call(t, http.MethodPost, test.path, test.body)
		if !got.is(test.status, test.code, test.field) {
			t.Errorf("%s: %+v", name, got)
		}
	}

	if module.got.Prompt != "" {
		t.Errorf("submitted %+v", module.got)
	}
}

func TestSubmitErrors(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		err         error
		status      int
		code, field string
	}{
		{&agents.FieldError{Field: "harness"}, 400, "InvalidRequest", "harness"},
		{agents.ErrPromptTooLarge, 413, "PromptTooLarge", ""},
		{agents.ErrUnsupportedRepository, 422, "UnsupportedRepository", ""},
		{fmt.Errorf("read: %w", models.ErrNotFound), 404, "ProfileNotFound", ""},
		{models.ErrNotReady, 422, "ProfileNotReady", ""},
		{context.DeadlineExceeded, 504, "Timeout", ""},
		{errors.New(private), 500, "InternalError", ""},
	} {
		served := serve(t, &launches{err: test.err})

		got := served.call(t, http.MethodPost, requests, body(""))
		if !got.is(test.status, test.code, test.field) || got.location != "" ||
			strings.Contains(got.body+served.log.String(), private) {
			t.Errorf("%v: %+v, log %s", test.err, got, served.log)
		}
	}
}

// A launch that's recorded and not acknowledged says where its result will be.
func TestSubmitUnacknowledged(t *testing.T) {
	t.Parallel()

	served := serve(t, &launches{
		id: launchID, err: fmt.Errorf("start: %w", agents.ErrLaunchUnacknowledged),
	})

	got := served.call(t, http.MethodPost, requests, body(""))
	if !got.is(http.StatusServiceUnavailable, "TemporalUnavailable", "") || got.location != result {
		t.Errorf("%+v", got)
	}
}

func TestResult(t *testing.T) {
	t.Parallel()

	ended := agents.Result{
		LaunchID: launchID, Worker: "worker_x", WorkloadID: "workload_x", Outcome: agents.TimedOut,
		ExitCode: nil, Stdout: "out", Stderr: "err", Reason: "time-limit-workload-may-still-run",
	}

	got := serve(t, &launches{result: ended}).call(t, http.MethodGet, result, "")
	if want := `{"exitCode":null,"launchID":"` + launchID + `","outcome":"TimedOut",` +
		`"reason":"TimeLimitWorkloadMayStillRun","stderr":"err","stdout":"out",` +
		`"worker":"worker_x","workloadID":"workload_x"}`; got.status != http.StatusOK ||
		!sameJSON(got.body, want) {
		t.Errorf("an ended launch: %+v", got)
	}

	got = serve(t, &launches{err: agents.ErrLaunchPending}).call(t, http.MethodGet, result, "")
	if got.status != http.StatusAccepted ||
		!sameJSON(got.body, `{"launchID":"`+launchID+`","outcome":"Running"}`) {
		t.Errorf("a running launch: %+v", got)
	}

	got = serve(t, &launches{err: agents.ErrLaunchNotFound}).call(t, http.MethodGet, result, "")
	if !got.is(http.StatusNotFound, "LaunchNotFound", "") {
		t.Errorf("no launch: %+v", got)
	}
}

func sameJSON(got, want string) bool {
	var left, right any

	return json.Unmarshal([]byte(got), &left) == nil &&
		json.Unmarshal([]byte(want), &right) == nil && reflect.DeepEqual(left, right)
}

// Safety: a caller that the server doesn't know reaches no launch.
func TestUnknownCaller(t *testing.T) {
	t.Parallel()

	module := &launches{id: launchID}

	handler, err := server.New(server.Deps{Log: new(apitest.Log).Logger(), Launches: module})
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	for method, path := range map[string]string{http.MethodPost: requests, http.MethodGet: result} {
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, httptest.NewRequestWithContext(
			t.Context(), method, path, strings.NewReader(body("")),
		))

		if recorder.Code != http.StatusForbidden {
			t.Errorf("%s %s: %d", method, path, recorder.Code)
		}
	}

	if module.got.Prompt != "" {
		t.Errorf("submitted %+v", module.got)
	}
}
