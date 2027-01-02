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
	"strconv"
	"strings"
	"testing"

	server "go.tbhb.dev/afakt/internal/httpapi/agents"
	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/testutil/apitest"
)

const (
	launchID = "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzz"
	agentID  = "agent_01jzzzzzzzzzzzzzzzzzzzzzzz"
	requests = "/api/v1/agent-launch-requests"
	result   = "/api/v1/agent-launches/" + launchID + "/result"
	patch    = "/api/v1/agent-launches/" + launchID + "/patch"
	private  = "MADEUPforthistest0123456789"
	invalid  = "InvalidRequest"
	idKey    = "Idempotency-Key"
)

var errPrivate = errors.New(private)

// launches stands in for the module of agents.
type launches struct {
	got    agents.Launch
	key    agents.SubmitKey
	id     string
	err    error
	result agents.Result
	patch  []byte
	asked  int // How often a patch was read.
}

func (l *launches) Submit(
	_ context.Context, launch agents.Launch, key agents.SubmitKey,
) (agents.Submitted, error) {
	l.got, l.key = launch, key

	if l.id == "" {
		return agents.Submitted{}, l.err
	}

	return agents.Submitted{AgentID: agentID, LaunchID: l.id}, l.err
}

func (l *launches) Result(context.Context, string) (agents.Result, error) {
	return l.result, l.err
}

func (l *launches) Patch(context.Context, string) ([]byte, error) {
	l.asked++

	return l.patch, l.err
}

// accepts stands in for a module that takes each launch.
func accepts() *launches {
	module := new(launches)
	module.id = launchID

	return module
}

// fails stands in for a module whose calls fail with err, after the ID that it gave.
func fails(id string, err error) *launches {
	module := new(launches)
	module.id, module.err = id, err

	return module
}

// ends stands in for a module whose launch ended with result.
func ends(result agents.Result) *launches {
	module := new(launches)
	module.result = result

	return module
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

	folder, err := shortFolder()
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

// shortFolder is a folder for a socket, whose path has a short limit that a test's own
// folder is over.
func shortFolder() (string, error) { return os.MkdirTemp("/tmp", "agents") }

type answer struct {
	status         int
	location, body string
	kind, length   string
}

func (a api) call(t *testing.T, method, path, body string, key ...string) answer {
	t.Helper()

	request, err := http.NewRequestWithContext(
		t.Context(), method, "http://afakt"+path, strings.NewReader(body),
	)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	request.Header.Set("Content-Type", "application/json")

	for _, value := range key {
		request.Header.Add(idKey, value)
	}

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
		kind: response.Header.Get("Content-Type"), length: response.Header.Get("Content-Length"),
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

	module := accepts()
	served := serve(t, module)

	got := served.call(t, http.MethodPost, requests, body(`,"model":"big","effort":"max",`+
		`"timeLimitSeconds":90,"workspace":{"git":{"repository":"https://example.test/w.git",`+
		`"ref":"v1","branch":"agent/fix","createBranch":true}},`+
		`"harnessSettings":{"allowedCommands":[{"command":"cat","refusedOptions":["-n"]}]}`))
	if got.status != http.StatusAccepted || got.location != result ||
		!sameJSON(got.body, `{"agentID":"`+agentID+`","launchID":"`+launchID+`"}`) {
		t.Fatalf("accepted: %+v", got)
	}

	want := agents.Launch{
		LaunchID: "", Harness: "claude", LLMProfile: "claude-code:primary", ImageDigest: "sha256:x",
		Prompt: "go", TimeLimitSeconds: 90,
		Workspace: &workloads.JobWorkspace{Git: &workloads.JobGit{
			Repository: "https://example.test/w.git", Ref: "v1", Branch: "agent/fix",
			CreateBranch: true,
		}},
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

func TestSubmitKey(t *testing.T) {
	t.Parallel()

	module := accepts()
	served := serve(t, module)
	got := served.call(t, http.MethodPost, requests, body(""), "req-1")
	empty := served.call(t, http.MethodPost, requests, body(""), "")
	dup := served.call(t, http.MethodPost, requests, body(""), "a", "b")

	if got.status != http.StatusAccepted || module.key.Key != "req-1" || module.key.Caller == "" ||
		!empty.is(400, invalid, idKey) || !dup.is(400, invalid, "") {
		t.Fatalf("key=%+v got=%+v empty=%+v dup=%+v", module.key, got, empty, dup)
	}
}

// Safety: a request that isn't what the route takes starts nothing. Nobody names a
// worker.
func TestSubmitRefusesRequests(t *testing.T) {
	t.Parallel()

	module := accepts()
	served := serve(t, module)

	for name, test := range map[string]struct {
		path, body, code, field string
		status                  int
	}{
		"a worker":     {requests, body(`,"worker":"alpha"`), invalid, "worker", 400},
		"empty model":  {requests, body(`,"model":""`), invalid, "model", 400},
		"empty effort": {requests, body(`,"effort":""`), invalid, "effort", 400},
		"an empty ref": {
			requests, body(`,"workspace":{"git":{"repository":"https://example.test/w","ref":""}}`),
			invalid, "", 400,
		},
		"a repository of the old form": {
			requests, body(`,"repository":{"folder":"/r"}`), invalid, "repository", 400,
		},
		"a null list": {
			requests, body(`,"harnessSettings":{"allowedCommands":null}`), invalid, "", 400,
		},
		"no prompt": {requests, `{"harness":"claude"}`, invalid, "", 400},
		"no body":   {requests, "", invalid, "", 400},
		"a query":   {requests + "?dryRun=true", body(""), invalid, "", 400},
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
		{&agents.FieldError{Field: "harness"}, 400, invalid, "harness"},
		{agents.ErrPromptTooLarge, 413, "PromptTooLarge", ""},
		{
			&agents.FieldError{Field: "workspace.git.ref", Detail: "has a part that no name has"},
			400, invalid, "workspace.git.ref",
		},
		{fmt.Errorf("read: %w", models.ErrNotFound), 404, "ProfileNotFound", ""},
		{models.ErrNotReady, 422, "ProfileNotReady", ""},
		{agents.ErrIdempotencyConflict, 422, "IdempotencyConflict", ""},
		{context.DeadlineExceeded, 504, "Timeout", ""},
		{errPrivate, 500, "InternalError", ""},
	} {
		served := serve(t, fails("", test.err))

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

	served := serve(t, fails(launchID, fmt.Errorf("start: %w", agents.ErrLaunchUnacknowledged)))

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

	got := serve(t, ends(ended)).call(t, http.MethodGet, result, "")
	if want := `{"exitCode":null,"launchID":"` + launchID + `","outcome":"TimedOut",` +
		`"reason":"TimeLimitWorkloadMayStillRun","stderr":"err","stdout":"out",` +
		`"worker":"worker_x","workloadID":"workload_x"}`; got.status != http.StatusOK ||
		!sameJSON(got.body, want) {
		t.Errorf("an ended launch: %+v", got)
	}

	refused := agents.Result{
		LaunchID: launchID, Worker: "", WorkloadID: "", Outcome: agents.Failed,
		ExitCode: nil, Stdout: "", Stderr: "", Reason: "image-token-missing",
		Message: "store a token with afakt-next secret create github-packages-token NAME",
	}

	got = serve(t, ends(refused)).call(t, http.MethodGet, result, "")
	if want := `{"exitCode":null,"launchID":"` + launchID + `","message":"` + refused.Message +
		`","outcome":"Failed","reason":"ImageTokenMissing","stderr":"","stdout":"",` +
		`"worker":"","workloadID":""}`; got.status != http.StatusOK || !sameJSON(got.body, want) {
		t.Errorf("a refused launch: %+v", got)
	}

	continued := ended
	continued.ContinuedBy = "agent_launch_01kc000000e008000000000002"

	got = serve(t, ends(continued)).call(t, http.MethodGet, result, "")
	if !strings.Contains(got.body, `"continuedBy":"`+continued.ContinuedBy+`"`) {
		t.Errorf("a continued launch: %+v", got)
	}

	got = serve(t, fails("", agents.ErrLaunchPending)).call(t, http.MethodGet, result, "")
	if got.status != http.StatusAccepted ||
		!sameJSON(got.body, `{"launchID":"`+launchID+`","outcome":"Running"}`) {
		t.Errorf("a running launch: %+v", got)
	}

	got = serve(t, fails("", agents.ErrLaunchNotFound)).call(t, http.MethodGet, result, "")
	if !got.is(http.StatusNotFound, "LaunchNotFound", "") {
		t.Errorf("no launch: %+v", got)
	}
}

// A launch with a patch gives its size and digest, also an empty one.
func TestResultPatch(t *testing.T) {
	t.Parallel()

	digest := strings.Repeat("a", 64)

	for _, size := range []int{4812, 0} {
		ended := agents.Result{
			LaunchID: launchID, Worker: "", WorkloadID: "", Outcome: agents.Succeeded,
			ExitCode: new(0), Stdout: "out", Stderr: "", Reason: "",
			Patch: &workloads.PatchRef{Size: int64(size), Digest: "sha256:" + digest},
		}

		got := serve(t, ends(ended)).call(t, http.MethodGet, result, "")
		if want := `{"exitCode":0,"launchID":"` + launchID + `","outcome":"Succeeded",` +
			`"patch":{"size":` + strconv.Itoa(size) + `,"sha256":"` + digest + `"},"reason":"",` +
			`"stderr":"","stdout":"out","worker":"","workloadID":""}`; got.status != http.StatusOK ||
			!sameJSON(got.body, want) {
			t.Errorf("a patch of %d bytes: %+v", size, got)
		}
	}
}

// A stored patch comes back byte for byte, also an empty one and one that isn't text.
func TestPatch(t *testing.T) {
	t.Parallel()

	for _, stored := range []string{"", "diff --git a/f b/f\r\n\x00\xff", strings.Repeat("+", 8<<20)} {
		module := new(launches)
		module.patch = []byte(stored)

		got := serve(t, module).call(t, http.MethodGet, patch, "")
		if got.status != http.StatusOK || got.body != stored ||
			got.kind != "application/octet-stream" || got.length != strconv.Itoa(len(stored)) {
			t.Errorf("a patch of %d bytes: %d %s %s", len(stored), got.status, got.kind, got.length)
		}
	}
}

// Each reason for no patch has its own answer.
func TestPatchRefusals(t *testing.T) {
	t.Parallel()

	const missing = "PatchMissing"

	for _, test := range []struct {
		err    error
		status int
		code   string
	}{
		{agents.ErrLaunchNotFound, 404, "LaunchNotFound"},
		{agents.ErrNoRepository, 404, "NoRepository"},
		{agents.ErrPatchPending, 404, "PatchPending"},
		{agents.ErrPatchTooLarge, 404, missing},
		{agents.ErrPatchMissing, 404, missing},
		{agents.ErrPatchLost, 404, missing},
		{workloads.ErrContentDamaged, 500, "ContentDamaged"},
		{workloads.ErrContentStoreUnavailable, 503, "ContentStoreUnavailable"},
		{workloads.ErrNoPatch, 500, "InternalError"}, // A result names a patch that's gone.
	} {
		got := serve(t, fails("", test.err)).call(t, http.MethodGet, patch, "")
		if !got.is(test.status, test.code, "") ||
			test.status == 404 && !strings.Contains(got.body, test.err.Error()) {
			t.Errorf("%v: %+v", test.err, got)
		}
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

	module := accepts()

	handler, err := server.New(server.Deps{Log: new(apitest.Log).Logger(), Launches: module})
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	for path, method := range map[string]string{
		requests: http.MethodPost, result: http.MethodGet, patch: http.MethodGet,
	} {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(), method, path, strings.NewReader(body("")),
		)
		req.Header.Set(idKey, "unauth-key")
		mux.ServeHTTP(recorder, req)

		if recorder.Code != http.StatusForbidden {
			t.Errorf("%s %s: %d", method, path, recorder.Code)
		}
	}

	if module.asked != 0 {
		t.Error("read a patch for an unknown caller")
	}

	if module.got.Prompt != "" {
		t.Errorf("submitted %+v", module.got)
	}
}
