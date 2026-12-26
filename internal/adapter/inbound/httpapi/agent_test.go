// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"pgregory.net/rapid"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const (
	postLaunch      = "POST /api/v1/agent-launch-requests"
	profileNotReady = "profile-not-ready"
)

const (
	workerMember = `"worker":"alpha",`
	askedPrompt  = "- Reply"
)

const launchBody = `{"worker":"alpha","harness":"claude","llm_profile":"claude-code:primary",` +
	`"image_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","prompt":"- Reply"}`

type launchStarter func(context.Context, workload.AgentLaunch) error

func (start launchStarter) Start(ctx context.Context, launch workload.AgentLaunch) error {
	return start(ctx, launch)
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

		return httpapi.RegisterAgentLaunches(routes, log, "project_1", profiles, start, uid)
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
		{workerMember, "", ready, nil, 400, invalid},
		{workerMember, `"worker":"alpha","worker":"beta",`, ready, nil, 400, invalid},
		{"{", `{"extra":true,`, ready, nil, 400, invalid},
		{askedPrompt, strings.Repeat("é", 2049), ready, nil, 400, invalid},
		{"sha256:", "sha512:", ready, nil, 400, invalid},
		{"claude-code:primary", "codex:primary", ready, nil, 400, invalid},
		{"}", "}" + strings.Repeat(" ", 64<<10), ready, nil, 413, ""},
		{"", "", llmprofile.StateUnavailable, nil, 422, profileNotReady},
		{"", "", llmprofile.StateNeedsRotation, nil, 422, profileNotReady},
		{"", "", llmprofile.StateSecretDeleted, nil, 422, profileNotReady},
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
	}
}

// A refused field comes back by name with its limit, and without what it held.
func TestLaunchRefusalNamesTheField(t *testing.T) {
	t.Parallel()

	srv := startLaunches(t, unixNetwork, os.Geteuid(), false,
		func(_ context.Context, call string) (llmprofile.View, error) {
			return profileView(call), nil
		}, func(context.Context, workload.AgentLaunch) error {
			t.Error("a refused launch reached Temporal")

			return nil
		})

	for _, test := range []refusal{
		{workerMember, "", "worker", "1 to 63"},
		{"alpha", strings.Repeat("z", 64), "worker", "1 to 63"},
		{`"claude"`, `"codex"`, "harness", "claude"},
		{"claude-code:primary", "codex:primary", "llm_profile", "claude-code:NAME"},
		{"sha256:", "sha512:", "image_digest", "sha256: and 64 of"},
		{askedPrompt, strings.Repeat("z", 4097), "prompt", "at most 4096 bytes"},
		{askedPrompt, strings.Repeat("é", 2049), "prompt", "at most 4096 bytes"},
	} {
		expectRefusal(t, srv, test)
	}
}

// refusal replaces from by to in the launch's body, which makes field break limit.
type refusal struct{ from, to, field, limit string }

func expectRefusal(t *testing.T, srv *server, test refusal) {
	t.Helper()

	asked := strings.Replace(launchBody, test.from, test.to, 1)
	status, _, body := send(srv.dial(t), postLaunch, len(asked), asked)

	var got serverv1.Error

	requireOK(t, json.Unmarshal([]byte(strings.TrimSuffix(body, "<nil>")), &got))

	if status != 400 || got.Code != invalid || got.Errors == nil || len(*got.Errors) != 1 {
		t.Errorf("%s: got %d %s", test.field, status, body)

		return
	}

	named := (*got.Errors)[0]
	if named.Field != test.field || named.Detail != got.Detail ||
		!strings.HasPrefix(got.Detail, test.field+" must be "+test.limit) ||
		test.to != "" && strings.Contains(body, test.to) {
		t.Errorf("%s: got %s", test.field, body)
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

		expectLaunchReply(trial, checker, peer == 1, status, body, got.LaunchID)

		expectLaunchLog(trial, servers[peer].logs.String(), peer == 1, got)
	})
}

// Only a lost start logs Temporal's own error, with the launch ID and no prompt.
func expectLaunchLog(trial *rapid.T, logs string, lost bool, launch workload.AgentLaunch) {
	cause := `msg="agent launch not acknowledged" launch_id=` + launch.LaunchID +
		" worker=" + launch.Worker + ` error="` + errStorage.Error() + `"`

	if strings.Contains(logs, cause) != lost || strings.Contains(logs, "quoted") {
		trial.Fatalf("launch log: %s", logs)
	}
}

func expectLaunchReply(
	trial *rapid.T, checker *wirecheck.Checker, lost bool, status int, body, launchID string,
) {
	if lost && status == 503 && strings.Contains(body, "temporal-unavailable") &&
		strings.Contains(body, "may have started") {
		return
	}

	accepted, err := wirecheck.Decode[serverv1.AgentLaunchAccepted](
		checker, "AgentLaunchAccepted", []byte(strings.TrimSuffix(body, "<nil>")),
	)
	if lost || status != 202 || err != nil || accepted.LaunchId != launchID {
		trial.Fatalf("acceptance got %d %s, %v", status, body, err)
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
