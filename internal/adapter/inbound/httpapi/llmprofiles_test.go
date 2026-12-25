// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const (
	suffix      = "01kc000000e008000000000001"
	profileID   = "llm_profile_" + suffix
	secretID    = "secret_" + suffix
	primary     = "claude-code:primary"
	location    = "[/api/v1/llm-profiles/" + primary + "]"
	postProfile = "POST /api/v1/llm-profiles"
	listProfile = "GET /api/v1/llm-profiles"
	viewProfile = listProfile + "/"
	created     = "create project_1 claude-code primary " + secretID
	viewed      = "get project_1 "
	viewedID    = viewed + profileID
	notAllowed  = "not-allowed"
	wrongSecret = `"field":"secret_id"`
	internal    = `"code":"internal-error"`
	good        = `{"provider":"claude-code","name":"primary","secret_id":"` + suffix + `"}`
)

var errStorage = errors.New("the store says " + madeUp)

// fakeProfiles answers every call, which it gets as text.
type fakeProfiles func(ctx context.Context, call string) (llmprofile.View, error)

func (f fakeProfiles) Create(ctx context.Context, a, b, c, d string) (llmprofile.View, error) {
	return f(ctx, strings.Join([]string{"create", a, b, c, d}, " "))
}

// List has one profile, or none if the view has no state.
func (f fakeProfiles) List(ctx context.Context, project, id string) ([]llmprofile.View, error) {
	view, err := f(ctx, "list "+project+" "+id)
	if view.State == "" {
		return nil, err
	}

	return []llmprofile.View{view}, err
}

func (f fakeProfiles) Get(
	ctx context.Context, project string, key llmprofile.Lookup,
) (llmprofile.View, error) {
	return f(ctx, "get "+project+" "+key.ID+strings.Trim(key.Ref.String(), ":"))
}

// profileView has the state and the reason that the name of a codex profile asks for.
func profileView(call string) llmprofile.View {
	var view llmprofile.View

	_, name, _ := strings.Cut(call, "codex:")
	state, reason, _ := strings.Cut(name, "--")
	view.State, view.Reason = llmprofile.State(cmp.Or(state, "ready")), llmprofile.Reason(reason)
	view.Record.Profile.ID, view.Record.Profile.SecretID = profileID, secretID
	view.Record.Profile.Ref = llmprofile.Ref{Provider: llmprofile.ClaudeCode, Name: "primary"}
	view.Record.Profile.Revision = 1

	return view
}

// startProfiles serves the routes. Two queries ask for a broken connection.
func startProfiles(t *testing.T, network string, uid int, service fakeProfiles) *server {
	t.Helper()

	return serve(t, network, func(ctx context.Context, mux *http.ServeMux, log *slog.Logger) error {
		routes := http.NewServeMux()

		mux.HandleFunc("/", func(writer http.ResponseWriter, request *http.Request) {
			switch request.URL.RawQuery {
			case "no-deadline":
				writer = struct{ http.ResponseWriter }{writer}
			case "no-peer":
				request = request.WithContext(ctx)
			}

			routes.ServeHTTP(writer, request)
		})

		return httpapi.RegisterLLMProfiles(ctx, routes, log, "project_1", service, uid)
	})
}

type profileTest struct {
	target, body string
	err          error // Of the first call.
	status       int
	want, calls  string
}

func profileTests() []profileTest {
	tests := []profileTest{
		{postProfile, good, nil, 201, `"ref":"claude-code:primary"`, created},
		{postProfile, good + strings.Repeat(" ", 64<<10-len(good)), nil, 201, profileID, created},
		{postProfile, good + strings.Repeat(" ", 64<<10), nil, 413, "request-too-large", ""},
		{postProfile, `{"provider":"codex"}`, nil, 400, invalid, ""},
		{postProfile + "?dry_run=true", good, nil, 400, invalid, ""},
		{postProfile + "?no-peer", good, nil, 403, notAllowed, ""},
		{postProfile, strings.Replace(good, "01", "", 1), nil, 400, wrongSecret, ""},
		{postProfile, good, llmprofile.ErrInvalidName, 400, `"field":"name"`, created},
		{postProfile, good, llmprofile.ErrUnknownProvider, 422, "unknown-provider", created},
		{postProfile, good, llmprofile.ErrUnknownProvider, 422, `"field":"provider"`, created},
		{postProfile, good, llmprofile.ErrSecretTypeMismatch, 422, "secret-type-mismatch", created},
		{postProfile, good, llmprofile.ErrSecretTypeMismatch, 422, wrongSecret, created},
		{postProfile, good, llmprofile.ErrExists, 409, "profile-exists", created},
		{postProfile, good, secret.ErrNotFound, 404, "secret-not-found", created},
		{postProfile, good, errStorage, 500, internal, created},
		{viewProfile + primary, "", nil, 200, `"state":"ready","updated_at"`, viewed + primary},
		{viewProfile + profileID, "", nil, 200, profileID, viewedID},
		{viewProfile + suffix, "", nil, 200, profileID, viewedID},
		{viewProfile + secretID, "", nil, 404, "id-prefix-mismatch", ""},
		{viewProfile + "other:primary", "", nil, 400, invalid, ""},
		{viewProfile + "codex:Bad", "", nil, 400, invalid, ""},
		{viewProfile + suffix + "?no-peer", "", nil, 403, notAllowed, ""},
		{viewProfile + suffix + "?no-deadline", "", nil, 500, internal, ""},
		{viewProfile + suffix, "", llmprofile.ErrNotFound, 404, "profile-not-found", viewedID},
		{viewProfile + suffix, "", errStorage, 500, internal, viewedID},
		// Somebody changes the secret and the profile during the first call.
		{viewProfile + suffix, "", secret.ErrNotFound, 200, "ready", viewedID + viewedID},
		{viewProfile + suffix, "", secrets.ErrUnusable, 200, "ready", viewedID + viewedID},
	}

	for name := range strings.FieldsSeq(`not-loaded unavailable--secret-store-locked
		unavailable--secret-store-denied unavailable--secret-store-unavailable
		unavailable--audit-unavailable needs-rotation--secret-needs-rotation
		needs-rotation--secret-missing secret-deleted--secret-deleted
		ready--secret-refused not-loaded--secret-refused`) {
		want := strings.ReplaceAll(`"state":"`+name+`"`, "--", `","state_reason":"`)
		tests = append(tests, profileTest{
			viewProfile + "codex:" + name, "", nil, 200, want, viewed + "codex:" + name,
		})
	}

	return tests
}

func TestLLMProfileAnswers(t *testing.T) {
	t.Parallel()

	fails, calls := error(nil), ""
	checker, err := wirecheck.New(serverv1.Schemas)
	requireOK(t, err)

	const tagged = `[no-store] [application/json] ["` + profileID + `:1"] `

	headers := map[int]string{200: tagged + "[]", 201: tagged + location}
	traces := map[int][]string{}
	srv := startProfiles(t, "unix", os.Geteuid(),
		func(_ context.Context, call string) (llmprofile.View, error) {
			calls += call

			defer func() { fails = nil }()

			return profileView(call), fails
		})

	for _, test := range profileTests() {
		fails, calls = test.err, ""
		status, header, body := send(srv.dial(t), test.target, len(test.body), test.body)
		got := fmt.Sprint(
			header["Cache-Control"], header["Content-Type"], header["Etag"], header["Location"],
		)

		if status != test.status || calls != test.calls ||
			!strings.Contains(body, test.want) ||
			got != cmp.Or(headers[status], "[no-store] [application/problem+json] [] []") {
			t.Errorf("%+v: got %d %s %s after %q", test, status, got, body, calls)
		}

		trace := checkAnswer(t, checker, "LLMProfile", status, strings.TrimSuffix(body, "<nil>"))
		traces[status] = append(traces[status], trace)
	}

	status, _, _ := send(srv.dial(t), "PUT /api/v1/llm-profiles", 0, "")
	requireOK(t, srv.stop())

	logs := srv.logs.String()
	for _, want := range append(traces[500], "create LLM profile", "view LLM profile") {
		if strings.Count(logs, want) != 1 {
			t.Errorf("want %s once in the log: %s", want, logs)
		}
	}

	if status != http.StatusMethodNotAllowed || strings.Contains(logs, madeUp) {
		t.Errorf("got %d for PUT, and the log %s", status, logs)
	}
}

func TestLLMProfileList(t *testing.T) {
	t.Parallel()

	const all, one = "list project_1 ", "list project_1 " + secretID

	var (
		none, view llmprofile.View
		fails      error
		calls      string
	)

	checker, err := wirecheck.New(serverv1.Schemas)
	requireOK(t, err)

	srv := startProfiles(t, "unix", os.Geteuid(),
		func(_ context.Context, call string) (llmprofile.View, error) {
			calls += call

			return view, fails
		})

	for _, test := range []struct {
		query  string
		view   llmprofile.View
		err    error
		status int
		want   string
		calls  string
	}{
		{"", none, nil, 200, `{"profiles":[]}`, all},
		{"", profileView("codex:not-loaded"), nil, 200, `"state":"not-loaded"`, all},
		{"?secret_id=", profileView(""), nil, 200, `{"profiles":[{`, all},
		{"?secret_id=" + secretID, profileView(""), nil, 200, profileID, one},
		{"?secret_id=" + suffix, profileView(""), nil, 200, profileID, one},
		{"?secret_id=" + profileID, profileView(""), nil, 400, wrongSecret, ""},
		{"?secret_id=" + suffix + "&secret_id=" + suffix, profileView(""), nil, 400, invalid, ""},
		{"?secret_id=&secret_id=", profileView(""), nil, 400, invalid, ""},
		{"?secret_id=%zz", profileView(""), nil, 400, invalid, ""},
		{"", none, errStorage, 500, internal, all},
	} {
		view, fails, calls = test.view, test.err, ""

		status, _, body := send(srv.dial(t), listProfile+test.query, 0, "")
		checkAnswer(t, checker, "LLMProfileList", status, strings.TrimSuffix(body, "<nil>"))

		if status != test.status || calls != test.calls || !strings.Contains(body, test.want) {
			t.Errorf("%+v: got %d %s after %q", test, status, body, calls)
		}
	}

	requireOK(t, srv.stop())

	logs := srv.logs.String()
	if strings.Count(logs, "list LLM profiles") != 1 || strings.Contains(logs, madeUp) {
		t.Errorf("want one failed list and no cause in the log: %s", logs)
	}
}

// checkAnswer holds an answer against the definition of its schema, or against the one
// for errors, and returns the trace ID.
func checkAnswer(
	t *testing.T, checker *wirecheck.Checker, definition string, status int, body string,
) string {
	t.Helper()

	failed := status >= http.StatusBadRequest
	if failed {
		definition = "Error"
	}

	answer, err := wirecheck.Decode[map[string]any](checker, definition, []byte(body))
	if err != nil || strings.Contains(body, madeUp) ||
		failed && answer["status"] != float64(status) {
		t.Errorf("status %d: got %s: %v", status, body, err)
	}

	return fmt.Sprint(answer["trace_id"])
}

// A call of the service would panic here, because it's nil.
func TestLLMProfilesRefuseOthers(t *testing.T) {
	t.Parallel()

	for _, srv := range []*server{
		startProfiles(t, "tcp", os.Geteuid(), nil), startProfiles(t, "unix", os.Geteuid()+1, nil),
	} {
		for _, target := range []string{postProfile, listProfile, viewProfile + primary} {
			status, _, body := send(srv.dial(t), target, 0, "")
			if status != http.StatusForbidden || !strings.Contains(body, notAllowed) {
				t.Errorf("%s over %s: got %d %s", target, srv.network, status, body)
			}
		}

		requireOK(t, srv.stop())
	}
}

// ServeListener's own limits are 5 seconds, also for the requests that are open when
// the server stops.
func TestLLMProfileViewWaits(t *testing.T) {
	t.Parallel()

	for _, wait := range []time.Duration{6 * time.Second, 0} {
		srv, stopped := new(server), make(chan error, 1)
		srv = startProfiles(t, "unix", os.Geteuid(),
			func(ctx context.Context, call string) (llmprofile.View, error) {
				end, _ := ctx.Deadline()
				if left := time.Until(end); left < 30*time.Second || left > 35*time.Second {
					t.Errorf("the service has %s", left)
				}

				<-time.After(wait)

				go func() { stopped <- srv.stop() }()

				if wait == 0 {
					<-ctx.Done()
				}

				return profileView(call), nil
			})

		status, _, body := send(srv.dial(t), viewProfile+primary, 0, "")
		if status != http.StatusOK || !strings.Contains(body, profileID) {
			t.Errorf("wait of %s: got %d %s", wait, status, body)
		}

		requireOK(t, <-stopped)
	}
}
