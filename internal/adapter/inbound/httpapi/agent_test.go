// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"pgregory.net/rapid"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/app/launch"
	"go.tbhb.dev/afakt/internal/domain/agentrun"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/idbytes"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const (
	postLaunch      = "POST /api/v1/agent-launch-requests"
	profileNotReady = "profile-not-ready"
)

const launchBody = `{"worker":"alpha","harness":"claude","llm_profile":"claude-code:primary",` +
	`"image_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","prompt":"- Reply"}`

type launchStarter func(context.Context, workload.AgentLaunch) error

func (start launchStarter) Start(ctx context.Context, launch workload.AgentLaunch) error {
	return start(ctx, launch)
}

func (launchStarter) Result(context.Context, string) (workload.AgentResult, error) {
	return workload.AgentResult{}, workload.ErrLaunchNotFound
}

// launchReader answers every read with what it returns.
type launchReader func() (workload.AgentResult, error)

func (launchReader) Start(context.Context, workload.AgentLaunch) error { return nil }

func (read launchReader) Result(context.Context, string) (workload.AgentResult, error) {
	return read()
}

// register adds the routes for a test that submits nothing.
func (read launchReader) register(mux *http.ServeMux, log *slog.Logger, uid int) error {
	launches := launch.Service{ProjectID: "", Profiles: nil, Launches: read}

	return errors.Join(httpapi.RegisterAgentLaunches(mux, log, launches, uid))
}

func TestLaunchResult(t *testing.T) {
	t.Parallel()

	checker, err := wirecheck.New(serverv1.Schemas)
	requireOK(t, err)

	var lost workload.AgentResult // Nobody knows its exit status.

	launchID := typeid.New("agent_launch", time.Now(), idbytes.New())
	lost.LaunchID, lost.Outcome, lost.Reason = launchID, agentrun.Lost, "exit-unknown"
	lost.Worker, lost.WorkloadID, lost.Stdout, lost.Stderr = "alpha", "workload_1", "out", "err"

	done := lost // The agent ended with exit status 0, which isn't the same as null.
	done.Outcome, done.Reason, done.ExitCode = agentrun.Succeeded, "", new(int)

	unavailable := fmt.Errorf("%w: %w", workload.ErrLaunchUnavailable, errStorage)
	left := errors.Join(workload.ErrLaunchUnavailable, context.Canceled) // The caller went away.

	for _, test := range []struct {
		uid    int
		id     string
		sent   workload.AgentResult
		err    error
		status int
		holds  string
	}{
		{os.Geteuid(), launchID, lost, nil, 200, `"exit_code":null`},
		{os.Geteuid(), launchID, done, nil, 200, `"exit_code":0`},
		{os.Geteuid(), launchID, lost, workload.ErrLaunchPending, 202, `"outcome":"running"`},
		{os.Geteuid(), launchID, lost, workload.ErrLaunchNotFound, 404, "launch-not-found"},
		{os.Geteuid(), launchID, lost, unavailable, 503, "temporal-unavailable"},
		{os.Geteuid(), launchID, lost, left, 503, "cancelled"},
		{os.Geteuid(), strings.ToUpper(launchID), lost, nil, 404, "launch-not-found"},
		{os.Geteuid() + 1, launchID, lost, nil, 403, "not-allowed"},
	} {
		reader := launchReader(func() (workload.AgentResult, error) { return test.sent, test.err })
		register := func(_ context.Context, mux *http.ServeMux, log *slog.Logger) error {
			return reader.register(mux, log, test.uid)
		}
		srv := serve(t, unixNetwork, register)
		status, _, body := send(srv.dial(t), "GET /api/v1/agent-launches/"+test.id+"/result", 0, "")
		requireOK(t, srv.stop())

		answers := map[int]string{200: "AgentLaunchResult", 202: "AgentLaunchPending"}
		if definition := answers[status]; definition != "" {
			body = strings.TrimSuffix(body, "<nil>")
			_, err = wirecheck.Decode[any](checker, definition, []byte(body))
		}

		if status != test.status || err != nil || !strings.Contains(body, test.holds) ||
			strings.Contains(body, errStorage.Error()) {
			t.Errorf("reading %s got %d %s, %v", test.id, status, body, err)
		}

		var got workload.AgentResult // Its JSON has the same fields as the API's.

		if status == http.StatusOK &&
			(json.Unmarshal([]byte(body), &got) != nil || !reflect.DeepEqual(got, test.sent)) {
			t.Errorf("reading %s got %+v, want %+v", test.id, got, test.sent)
		}
	}
}

// The caller learns that Temporal didn't answer. Only the log has the cause.
func TestLaunchFailureText(t *testing.T) {
	t.Parallel()

	failed := fmt.Errorf("%w: %w", workload.ErrLaunchUnavailable, errStorage)
	reader := launchReader(func() (workload.AgentResult, error) {
		return workload.AgentResult{}, failed
	})
	srv := serve(
		t,
		unixNetwork,
		func(_ context.Context, mux *http.ServeMux, log *slog.Logger) error {
			return reader.register(mux, log, os.Geteuid())
		},
	)
	path := "/api/v1/agent-launches/" + typeid.New(
		"agent_launch",
		time.Now(),
		idbytes.New(),
	) + "/result"
	status, _, body := send(srv.dial(t), "GET "+path, 0, "")
	requireOK(t, srv.stop())

	if status != http.StatusServiceUnavailable ||
		!strings.Contains(body, `"detail":"Temporal didn't answer"`) ||
		strings.Contains(body, workload.ErrLaunchUnavailable.Error()) {
		t.Errorf("got %d %s", status, body)
	}

	if !strings.Contains(
		srv.logs.String(),
		fmt.Sprintf("msg=\"request failed\" error=%q", failed.Error()),
	) {
		t.Errorf("the log has no cause: %s", srv.logs.String())
	}
}

func startLaunches(
	t *testing.T, network string, uid int, hidePeer bool,
	profiles fakeProfiles, start launchStarter,
) *server {
	t.Helper()

	srv := serve(t, network, func(ctx context.Context, mux *http.ServeMux, log *slog.Logger) error {
		routes := mux
		if hidePeer {
			routes = http.NewServeMux()

			mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
				routes.ServeHTTP(w, r.WithContext(ctx))
			})
		}

		launches := launch.Service{ProjectID: "project_1", Profiles: profiles, Launches: start}

		return httpapi.RegisterAgentLaunches(routes, log, launches, uid)
	})
	t.Cleanup(func() { requireOK(t, srv.stop()) })

	return srv
}

func TestLaunchCaller(t *testing.T) {
	t.Parallel()

	networks := []string{unixNetwork, unixNetwork, unixNetwork, tcpNetwork}
	uids := []int{os.Geteuid(), os.Geteuid() + 1, os.Geteuid(), os.Geteuid()}

	var calls atomic.Int32

	servers := make([]*server, 0, len(networks))
	for i, network := range networks {
		srv := startLaunches(t, network, uids[i], i == 2,
			func(_ context.Context, call string) (llmprofile.View, error) {
				calls.Add(1)

				return profileView(call), nil
			}, func(context.Context, workload.AgentLaunch) error { return nil })
		servers = append(servers, srv)
	}

	rapid.Check(t, func(trial *rapid.T) {
		peer := rapid.IntRange(0, len(servers)-1).Draw(trial, "peer")
		before := calls.Load()
		status, _, _ := send(servers[peer].dial(t), postLaunch, len(launchBody), launchBody)
		wantStatus, wantCalls := [4]int{202, 403, 403, 403}, [4]int32{1, 0, 0, 0}

		if status != wantStatus[peer] || calls.Load()-before != wantCalls[peer] {
			trial.Fatalf("peer case %d got %d and %d lookups", peer, status, calls.Load()-before)
		}
	})
}

func TestLaunchAdmission(t *testing.T) {
	t.Parallel()

	const ready = llmprofile.StateReady

	cases := []struct {
		from, to string
		state    llmprofile.State
		err      error
		status   int
		code     string
	}{
		{`"worker":"alpha",`, "", ready, nil, 400, invalid},
		{`"worker":"alpha",`, `"worker":"alpha","worker":"beta",`, ready, nil, 400, invalid},
		{"{", `{"extra":true,`, ready, nil, 400, invalid},
		{"- Reply", strings.Repeat("é", 2049), ready, nil, 400, invalid},
		{"sha256:", "sha512:", ready, nil, 400, invalid},
		{"claude-code:primary", "codex:primary", ready, nil, 400, invalid},
		{"}", "}" + strings.Repeat(" ", 64<<10), ready, nil, 413, ""},
		{"", "", llmprofile.StateUnavailable, nil, 422, profileNotReady},
		{"", "", "", llmprofile.ErrNotFound, 404, "profile-not-found"},
		{"", "", "", errStorage, 500, internal},
	}

	for _, test := range cases {
		srv := startLaunches(t, unixNetwork, os.Geteuid(), false,
			func(_ context.Context, _ string) (llmprofile.View, error) {
				var view llmprofile.View

				view.State = test.state

				return view, test.err
			}, func(context.Context, workload.AgentLaunch) error {
				t.Error("an inadmissible launch reached Temporal")

				return nil
			})

		rapid.Check(t, func(trial *rapid.T) {
			spaces := rapid.IntRange(0, 64).Draw(trial, "padding")
			asked := strings.Replace(launchBody, test.from, test.to, 1)
			asked += strings.Repeat(" ", spaces)
			status, headers, body := send(srv.dial(t), postLaunch, len(asked), asked)

			if status != test.status || headers.Get("Location") != "" ||
				!strings.Contains(body, test.code) || strings.Contains(body, madeUp) {
				trial.Fatalf("admission got %d, %v, %s", status, headers, body)
			}
		})

		// The log says that the launch failed, and nothing that the store said.
		logs := srv.logs.String()
		logged := strings.Contains(logs, "submit agent launch")

		if logged != (test.status == http.StatusInternalServerError) ||
			strings.Contains(logs, madeUp) {
			t.Errorf("log after %d: %s", test.status, logs)
		}
	}
}

func TestLaunchSubmission(t *testing.T) {
	t.Parallel()

	checker, err := wirecheck.New(serverv1.Schemas)
	requireOK(t, err)

	started := make(chan workload.AgentLaunch, 2)

	ready := func(_ context.Context, call string) (llmprofile.View, error) {
		return profileView(call), nil
	}

	var servers [2]*server

	for index, startErr := range []error{nil, errStorage} {
		servers[index] = startLaunches(t, unixNetwork, os.Geteuid(), false, ready,
			func(_ context.Context, launch workload.AgentLaunch) error {
				started <- launch

				return startErr
			})
	}

	rapid.Check(t, func(trial *rapid.T) {
		worker := rapid.SampledFrom([]string{"alpha", "beta", "alpha-1"}).Draw(trial, "worker")
		prompt := "- \"quoted\"\n" + rapid.StringMatching("[a-z]{1,30}").Draw(trial, "prompt")
		peer := rapid.IntRange(0, 1).Draw(trial, "acknowledgement")
		asked := strings.Replace(launchBody, "alpha", worker, 1)
		asked = strings.Replace(asked, `"- Reply"`, strconv.Quote(prompt), 1)
		status, headers, body := send(servers[peer].dial(t), postLaunch, len(asked), asked)

		if len(started) != 1 {
			trial.Fatalf("submission count = %d", len(started))
		}

		got := <-started
		if got.Validate() != nil || got.Worker != worker || got.Prompt != prompt ||
			headers.Get("Location") != "/api/v1/agent-launches/"+got.LaunchID+"/result" ||
			strings.Contains(body, madeUp) || strings.Contains(body, "quoted") {
			trial.Fatalf("invalid submission or response: %v %d %s", headers, status, body)
		}

		expectLaunchReply(trial, checker, peer == 1, status, body, servers[peer].logs.String(), got)
	})
}

func expectLaunchReply(
	trial *rapid.T, checker *wirecheck.Checker, lost bool, status int, body, logs string,
	launch workload.AgentLaunch,
) {
	// A lost start logs Temporal's own error with the launch ID, and never the prompt.
	cause := "agent launch " + launch.LaunchID + ": launch start was not acknowledged: " + errStorage.Error()
	if lost && status == 503 && strings.Contains(body, "may have started") &&
		strings.Contains(logs, cause) && !strings.Contains(logs, "quoted") {
		return
	}

	accepted, err := wirecheck.Decode[serverv1.AgentLaunchAccepted](
		checker, "AgentLaunchAccepted", []byte(strings.TrimSuffix(body, "<nil>")),
	)
	if lost || status != 202 || err != nil || accepted.LaunchId != launch.LaunchID {
		trial.Fatalf("reply got %d %s, %v", status, body, err)
	}
}

func TestLaunchResponse(t *testing.T) {
	t.Parallel()

	srv := startLaunches(t, unixNetwork, os.Geteuid(), false,
		func(ctx context.Context, call string) (llmprofile.View, error) {
			time.Sleep(6 * time.Second) // Longer than the listener's usual write deadline.

			return profileView(call), ctx.Err()
		}, func(ctx context.Context, _ workload.AgentLaunch) error {
			conn, err := new(net.Dialer).DialContext(ctx, tcpNetwork, "127.0.0.1:0")
			if err != nil {
				return fmt.Errorf("dial Temporal: %w", err)
			}

			_ = conn.Close()

			return nil
		})

	status, headers, body := send(srv.dial(t), postLaunch, len(launchBody), launchBody)
	if status != 503 || headers.Get("Location") == "" ||
		!strings.Contains(body, "temporal-unavailable") {
		t.Errorf("delayed start returned %d, %v, %s", status, headers, body)
	}
}
