// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/health"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

// operation is what the test reads of an operation in gen/openapi.json.
type operation struct {
	OperationID string      `json:"operationId"`
	Parameters  []parameter `json:"parameters"`
	Responses   map[string]struct {
		Content map[string]struct {
			Schema struct {
				Ref string `json:"$ref"`
			} `json:"schema"`
		} `json:"content"`
	} `json:"responses"`
}

// parameter is what the test reads of a parameter.
type parameter struct {
	Name     string `json:"name"`
	In       string `json:"in"`
	Required bool   `json:"required"`
	Schema   struct {
		Type string `json:"type"`
	} `json:"schema"`
}

// types returns the type of each answer, under its status and content type.
func (o operation) types() map[string]string {
	types := map[string]string{}

	for status, answer := range o.Responses {
		for media, body := range answer.Content {
			types[status+" "+media] = strings.TrimPrefix(body.Schema.Ref, "#/components/schemas/")
		}
	}

	return types
}

// asked is a request for one operation, and the state of the server that it meets.
type asked struct {
	query              string
	stranger, stopping bool
	fails              error // Of the service.
	status             int   // Without one, any success does.
}

// broken is an ID that does not parse.
const broken = "broken"

// otherAnswers has the requests that get each operation's answers beside its success.
func otherAnswers() map[string][]asked {
	const failed, down = http.StatusInternalServerError, http.StatusServiceUnavailable

	common := []asked{
		{"", true, false, nil, http.StatusForbidden},
		{"", false, false, errors.ErrUnsupported, failed},
		{"", false, false, context.Canceled, down},
		{"", false, true, nil, down},
		{"", false, false, context.DeadlineExceeded, http.StatusGatewayTimeout},
	}

	return map[string][]asked{
		"getWorkload": append([]asked{
			{"01kc000000e008000000000002", false, false, nil, http.StatusOK},
			{broken, false, false, nil, http.StatusBadRequest},
			{"worker_01kc000000e008000000000001", false, false, nil, http.StatusBadRequest},
			{"", false, false, workload.ErrNotFound, http.StatusNotFound},
		}, common...),
		"getWorkloadStart": append([]asked{
			{broken, false, false, nil, http.StatusBadRequest},
			{"/broken", false, false, nil, http.StatusBadRequest},
			{"", false, false, workload.ErrNotFound, http.StatusNotFound},
		}, common...),
		"stopWorkloadStart": append([]asked{
			{broken, false, false, nil, http.StatusBadRequest},
			{"/broken", false, false, nil, http.StatusBadRequest},
			{"", false, false, workload.ErrNotFound, http.StatusNotFound},
		}, common...),
		"listWorkers": common,
		"createWorkloadInput": append([]asked{
			{"?size=x&digest=" + emptyDigest, false, false, nil, http.StatusBadRequest},
			{
				"?size=8388609&digest=" + emptyDigest,
				false,
				false,
				nil,
				http.StatusRequestEntityTooLarge,
			},
			{"", false, false, workload.ErrContentBusy, http.StatusTooManyRequests},
			{"", false, false, workload.ErrContentStoreFull, http.StatusInsufficientStorage},
			{"", false, false, workload.ErrContentStoreUnavailable, down},
		}, common...),
		"readWorkloadOutput": append([]asked{
			{broken, false, false, nil, http.StatusBadRequest},
			{"", false, false, workload.ErrNotFound, http.StatusNotFound},
			{"", false, false, workload.ErrOutputOffset, http.StatusRequestedRangeNotSatisfiable},
			{"", false, false, workload.ErrContentDamaged, failed},
			{"", false, false, workload.ErrContentStoreUnavailable, down},
		}, common...),
		"listLLMProfiles": append([]asked{
			{"?secret_id=x", false, false, nil, http.StatusBadRequest},
		}, common...),
	}
}

// listing has one profile with every field, and fails with err. It keeps the secret that a
// request filters by.
type listing struct {
	LLMProfileService

	err    error
	filter string
}

func (l *listing) List(_ context.Context, _, secretID string) ([]llmprofile.View, error) {
	l.filter = secretID

	var view llmprofile.View

	view.State, view.Reason = llmprofile.StateReady, llmprofile.ReasonSecretRefused
	view.Record.SecretName = "work"
	view.Record.Profile.ID = "llm_profile_01kc000000e008000000000001"
	view.Record.Profile.SecretID = "secret_01kc000000e008000000000001"
	view.Record.Profile.Ref = llmprofile.Ref{Provider: llmprofile.ClaudeCode, Name: "primary"}
	view.Record.Profile.Revision = 1

	return []llmprofile.View{view}, l.err
}

type workloadFixture struct {
	command string
	fails   error
}

func (ask workloadFixture) Record(_ context.Context, _, id string) (workload.Record, error) {
	var record workload.Record

	record.ID, record.State = id, workload.Running
	if strings.HasSuffix(id, "2") {
		record.Name = "test"
	}

	record.Spec = `{"type":"job","resources":{"vcpus":4,"memory":"8GiB"},"containers":[{
			"name":"main","command":["true"],
			"image":"example@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}]}`

	return record, ask.fails
}

const (
	testProject = "project"
	parentID    = "workload_01kc000000e008000000000001"
	startID     = "workload_start_01kc000000e008000000000002"
)

func (ask workloadFixture) Start(
	_ context.Context,
	project, parent, identifier string,
) (workload.Start, error) {
	var start workload.Start

	if project != testProject || parent != parentID || identifier != startID {
		return start, workload.ErrNotFound
	}

	start.RequestKey, start.RequestDigest = "private-key", "private-digest"
	start.ID, start.WorkloadID = identifier, parent
	start.State = workload.StartWaiting

	start.Command = cmp.Or(ask.command, `["true"]`)
	if ask.command == "" {
		start.ActiveDeadline, start.Exclusive, start.ExclusiveText = time.Hour, true, new("build")
	}

	return start, ask.fails
}

// answer sends a request to the server's handler, as its own user on its socket does,
// unless the caller is a stranger. It also returns the filter that the service got.
func answer(t *testing.T, method, route string, ask asked) (*httptest.ResponseRecorder, string) {
	t.Helper()

	server := new(Server)
	profiles := &listing{nil, ask.fails, ""}
	server.Profiles = profiles
	server.Workers = workerFixture{ask.fails}
	server.ReadWorkload, server.Project = workloadFixture{"", ask.fails}, testProject
	server.Stops = &stopsFake{stops: nil, grace: 0, err: ask.fails}
	server.Content = contentOver(&contentFake{nil, nil, ask.fails, nil, 0})
	server.Requests, server.Checks = new(Requests), health.Checks{}
	server.Webhook, server.Version = http.NotFoundHandler(), "test"
	server.Web = func(_, version http.Handler) http.Handler { return version }
	recorder := httptest.NewRecorder()

	handler, err := server.routes(t.Context(), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)

		return recorder, ""
	}

	// Only the web UI's listener has this route.
	if route == "/api/v1/version" {
		handler = server.web(t.Context())
	}

	if ask.stopping {
		server.Requests.Drain(func() {})
	}

	uid := os.Geteuid()
	if ask.stranger {
		uid++
	}

	caller := context.WithValue(t.Context(), callerKey{}, uid)
	verb, target := strings.ToUpper(method), route+ask.query

	if strings.Contains(route, "{id}") {
		id, start, _ := strings.Cut(ask.query, "/")
		target = strings.Replace(route, "{id}", cmp.Or(id, parentID), 1)
		target = strings.Replace(target, "{start}", cmp.Or(start, startID), 1)

		if strings.Contains(target, "{stream}") {
			target = strings.Replace(target, "{stream}", "stdout", 1) + "?offset=0&size=1"
		}
	}

	if route == "/api/v1/workload-inputs" && ask.query == "" {
		target += "?size=0&digest=" + emptyDigest
	}

	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(caller, verb, target, nil))

	return recorder, profiles.filter
}

// matches checks a body against the type of this name. A plain text is a string.
func matches(checker *wirecheck.Checker, name, media, body string) error {
	var (
		value any
		err   error
	)

	if media == "text/plain" || media == "application/octet-stream" {
		value = body
	} else {
		err = json.Unmarshal([]byte(body), &value)
	}

	return errors.Join(err, checker.Validate(name, value))
}

// verify sends an operation's requests. Every answer needs a status that the contract lists,
// and a body of the type that it gives for that status and content type. Each listed answer
// has to come.
func verify(t *testing.T, checker *wirecheck.Checker, method, route string, contract operation) {
	t.Helper()

	types, got := contract.types(), map[string]bool{}
	success := asked{"", false, false, nil, 0}

	for _, ask := range append([]asked{success}, otherAnswers()[contract.OperationID]...) {
		recorder, _ := answer(t, method, route, ask)
		media, _, _ := mime.ParseMediaType(recorder.Header().Get("Content-Type"))
		status, body := recorder.Code, recorder.Body.String()
		kind := strconv.Itoa(status) + " " + media
		got[kind] = true

		wanted := status == ask.status || ask.status == 0 && status/100 == 2
		if !wanted || types[kind] == "" {
			t.Errorf("%s %s%s: got %s %q, want status %d (0 is a success) in the contract",
				method, route, ask.query, kind, body, ask.status)

			continue
		}

		err := matches(checker, types[kind], media, body)
		if err != nil {
			t.Errorf("%s %s%s: %q isn't a %s: %v",
				method, route, ask.query, body, types[kind], err)
		}
	}

	for _, kind := range slices.Sorted(maps.Keys(types)) {
		if !got[kind] {
			t.Errorf("%s %s: no request got the answer %s of the contract", method, route, kind)
		}
	}
}

// verifyQuery sends each query parameter under the name that the contract gives it. The
// service has to get its value, because the server ignores a name that it doesn't know.
func verifyQuery(t *testing.T, method, route string, contract operation) {
	t.Helper()

	const secretID = "secret_01kc000000e008000000000001"

	// The server reads the filter only as one optional string in the query.
	filter := parameter{"secret_id", "query", false, struct {
		Type string `json:"type"`
	}{"string"}}
	if contract.OperationID == "listLLMProfiles" && !slices.Contains(contract.Parameters, filter) {
		t.Errorf("%s %s: got the parameters %+v, want %+v among them",
			method, route, contract.Parameters, filter)
	}

	for _, given := range contract.Parameters {
		// The other query parameters have tests of their own routes.
		if given.In != "query" || given.Name != filter.Name {
			continue
		}

		ask := asked{"?" + given.Name + "=" + secretID, false, false, nil, http.StatusOK}

		recorder, got := answer(t, method, route, ask)
		if recorder.Code != ask.status || got != secretID {
			t.Errorf("%s %s%s: got %d, and the service got the filter %q",
				method, route, ask.query, recorder.Code, got)
		}
	}
}

// Each operation of the contract goes to the server's handler, which has to have it. The
// version goes to the handler of the web UI's listener, the only one with that route.
func TestContract(t *testing.T) {
	t.Parallel()

	var contract struct {
		Paths map[string]map[string]operation `json:"paths"`
	}

	// The build generates it from api/server/v1.
	data, err := fs.ReadFile(os.DirFS("../../../../api/server/v1/gen"), "openapi.json")
	if err == nil {
		err = json.Unmarshal(data, &contract)
	}

	if err != nil || len(contract.Paths) == 0 {
		t.Fatal("no contract with paths:", err)
	}

	checker, err := wirecheck.New(serverv1.Schemas)
	if err != nil {
		t.Fatal(err)

		return
	}

	for route, methods := range contract.Paths {
		for method, operation := range methods {
			verify(t, checker, method, route, operation)
			verifyQuery(t, method, route, operation)
		}
	}
}

// The web UI's listener answers about health in the same shape as the API: each name, also
// one that nobody knows, with true or false.
func TestWebHealth(t *testing.T) {
	t.Parallel()

	server := new(Server)
	server.Checks = health.Checks{"nameNobodyKnows": func(context.Context) bool { return false }}
	server.Web = func(health, _ http.Handler) http.Handler { return health }
	recorder := httptest.NewRecorder()
	server.web(t.Context()).ServeHTTP(recorder,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/health", nil))

	if body := recorder.Body.String(); body != `{"nameNobodyKnows":false}` {
		t.Error(recorder.Code, body)
	}
}

func TestWorkloadStart(t *testing.T) {
	t.Parallel()

	var logs strings.Builder

	server := new(Server)
	server.Project, server.ReadWorkload = testProject, workloadFixture{"", nil}
	mux := http.NewServeMux()

	err := server.registerWorkloads(mux, slog.New(slog.NewTextHandler(&logs, nil)), 0)
	if err != nil {
		t.Fatal(err)
	}

	get := func(parent, id string, status int) string {
		ctx := context.WithValue(t.Context(), callerKey{}, 0)
		recorder := httptest.NewRecorder()
		path := "/api/v1/workloads/" + parent + "/starts/" + id
		mux.ServeHTTP(recorder, httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))

		if recorder.Code != status {
			t.Errorf("got %d %s, want %d", recorder.Code, recorder.Body, status)
		}

		return recorder.Body.String()
	}

	checkStartBody(t, server, get)

	trace := regexp.MustCompile(`"trace_id":"[0-9a-f]+"`)
	missing := func(parent, id string) string {
		return trace.ReplaceAllString(get(parent, id, http.StatusNotFound), "")
	}
	want := missing(parentID, "01kc000000e008000000000003")
	other := missing("01kc000000e008000000000004", startID)
	server.Project = "other"

	if !strings.Contains(want, `"code":"not-found"`) || other != want ||
		missing(parentID, startID) != want {
		t.Error("a missing start, another workload and another project must look the same")
	}

	server.Project, server.ReadWorkload = testProject, workloadFixture{`["confidential",null]`, nil}

	body := get(parentID, startID, http.StatusInternalServerError)
	if !strings.Contains(body, "internal-error") || !strings.Contains(logs.String(), startID) ||
		strings.Contains(body+logs.String(), "confidential") {
		t.Errorf("invalid command: %s, log %s", body, logs.String())
	}
}

// storedWorkloads has workloads of testProject, each with its spec under its ID.
type storedWorkloads struct {
	workloadFixture

	specs map[string]string
}

func (s storedWorkloads) Record(
	_ context.Context, project, identifier string,
) (workload.Record, error) {
	var record workload.Record

	spec, found := s.specs[identifier]
	if project != testProject || !found {
		return record, workload.ErrNotFound
	}

	record.ID, record.Name, record.State = identifier, "build", workload.Waiting
	record.Spec = workload.StoredSpec(spec)

	return record, nil
}

// The route gives a workload as it's stored. A workload of another project looks like one that
// isn't there, and a stored spec that isn't valid stays out of the answer and of the log.
func TestWorkloadRead(t *testing.T) {
	t.Parallel()

	const (
		broken  = "workload_01kc000000e008000000000003"
		missing = "workload_01kc000000e008000000000009"
		spec    = `{"type":"job","resources":{"vcpus":4,"memory":"8GiB"},"containers":[{
			"name":"main","command":["echo","hi"],
			"image":"example@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}]}`
	)

	var logs strings.Builder

	server := new(Server)
	server.Project, server.ReadWorkload = testProject, storedWorkloads{
		workloadFixture{"", nil}, map[string]string{
			parentID: spec, broken: strings.Replace(spec, `"type"`, `"private-field":1,"type"`, 1),
		},
	}
	mux := http.NewServeMux()

	err := server.registerWorkloads(mux, slog.New(slog.NewTextHandler(&logs, nil)), 0)
	if err != nil {
		t.Fatal(err)
	}

	trace := regexp.MustCompile(`"trace_id":"[0-9a-f]+"`)
	get := func(id string, status int) string {
		ctx := context.WithValue(t.Context(), callerKey{}, 0)
		recorder := httptest.NewRecorder()
		path := "/api/v1/workloads/" + id
		mux.ServeHTTP(recorder, httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))

		if recorder.Code != status {
			t.Errorf("got %d %s, want %d", recorder.Code, recorder.Body, status)
		}

		return trace.ReplaceAllString(recorder.Body.String(), "")
	}

	checkStored(t, get(parentID, http.StatusOK),
		`{"id":"`+parentID+`","name":"build","state":"waiting","spec":`+spec+`}`)

	want := get(missing, http.StatusNotFound)
	server.Project = "other"

	if !strings.Contains(want, `"code":"not-found"`) || get(parentID, http.StatusNotFound) != want {
		t.Error("a missing workload and another project's one must look the same:", want)
	}

	server.Project = testProject

	body := get(broken, http.StatusInternalServerError)
	if !strings.Contains(body, "internal-error") || !strings.Contains(logs.String(), broken) ||
		strings.Contains(body+logs.String(), "private-field") {
		t.Errorf("invalid spec: %s, log %s", body, logs.String())
	}
}

// checkStored compares two JSON values, whatever their order and space.
func checkStored(t *testing.T, got, want string) {
	t.Helper()

	gotJSON, wantJSON := jsontext.Value(got), jsontext.Value(want)

	err := errors.Join(gotJSON.Canonicalize(), wantJSON.Canonicalize())
	if err != nil || string(gotJSON) != string(wantJSON) {
		t.Errorf("got %s, want %s: %v", got, want, err)
	}
}

func checkStartBody(t *testing.T, server *Server, get func(string, string, int) string) {
	t.Helper()

	body := get(parentID, startID, http.StatusOK)

	for _, field := range []string{`"active_deadline":"1h"`, `"command":["true"]`, `"exclusive_text":"build"`} {
		if !strings.Contains(body, field) || strings.Contains(body, "private") {
			t.Errorf("expected %s and no private data in %s", field, body)
		}
	}

	server.ReadWorkload = workloadFixture{"[]", nil}

	body = get(parentID, startID, http.StatusOK)
	if !strings.Contains(body, `"command":[]`) || strings.Contains(body, "active_deadline") ||
		strings.Contains(body, "exclusive_text") {
		t.Errorf("start without options: %s", body)
	}
}
