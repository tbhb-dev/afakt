// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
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
	app "go.tbhb.dev/afakt/internal/app/agent"
	"go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/idbytes"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const (
	postLaunch      = "POST /api/v1/agent-launch-requests"
	profileNotReady = "ProfileNotReady"
)

const launchBody = `{"worker":"alpha","harness":"claude","llmProfile":"claude-code:primary",` +
	`"imageDigest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","prompt":"- Reply"}`

// agyBody asks for what launchBody asks, from agy.
func agyBody() string {
	return strings.NewReplacer("claude-code", "agy", "claude", "agy").Replace(launchBody)
}

// launchFolder is the only folder that fakeGit can read.
const (
	launchFolder = "/plans"
	launchCommit = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	inRepository = `{"repository":{"folder":"` + launchFolder + `","commit":"` + launchCommit + `"},`
)

type fakeGit struct{}

func (fakeGit) Check(_ context.Context, folder, _ string) error {
	if folder != launchFolder {
		return errStorage
	}

	return nil
}

func (fakeGit) Bundle(
	context.Context, string, string,
) (workload.BundleInfo, io.ReadCloser, error) {
	return workload.BundleInfo{}, nil, errStorage
}

type launchStarter func(context.Context, agent.Launch) error

func (start launchStarter) Start(ctx context.Context, launch agent.Launch) error {
	return start(ctx, launch)
}

func (launchStarter) Result(context.Context, string) (agent.Result, error) {
	return agent.Result{}, agent.ErrLaunchNotFound
}

// launchReader answers every read with what it returns.
type launchReader func() (agent.Result, error)

func (launchReader) Start(context.Context, agent.Launch) error { return nil }

func (read launchReader) Result(context.Context, string) (agent.Result, error) {
	return read()
}

// register adds the routes for a test that submits nothing.
func (read launchReader) register(mux *http.ServeMux, log *slog.Logger, uid int) error {
	launches := app.Service{ProjectID: "", Profiles: nil, Launches: read, Repositories: nil}

	return errors.Join(httpapi.RegisterAgentLaunches(mux, log, launches, uid))
}

func TestLaunchResult(t *testing.T) {
	t.Parallel()

	checker, err := wirecheck.New(serverv1.Schemas)
	requireOK(t, err)

	var lost agent.Result // Nobody knows its exit status.

	launchID := typeid.New("agent_launch", time.Now(), idbytes.New())
	lost.LaunchID, lost.Outcome, lost.Reason = launchID, agent.Lost, "exit-unknown"
	lost.Worker, lost.WorkloadID, lost.Stdout, lost.Stderr = "alpha", "workload_1", "out", "err"

	done := lost // The agent ended with exit status 0, which isn't the same as null.
	done.Outcome, done.Reason, done.ExitCode = agent.Succeeded, "", new(int)

	unavailable := fmt.Errorf("%w: %w", agent.ErrLaunchUnavailable, errStorage)
	left := errors.Join(agent.ErrLaunchUnavailable, context.Canceled) // The caller went away.

	for _, test := range []struct {
		uid    int
		id     string
		sent   agent.Result
		err    error
		status int
		holds  string
	}{
		{os.Geteuid(), launchID, lost, nil, 200, `"exitCode":null`},
		{os.Geteuid(), launchID, done, nil, 200, `"exitCode":0`},
		{os.Geteuid(), launchID, lost, agent.ErrLaunchPending, 202, `"outcome":"Running"`},
		{os.Geteuid(), launchID, lost, agent.ErrLaunchNotFound, 404, "LaunchNotFound"},
		{os.Geteuid(), launchID, lost, unavailable, 503, "TemporalUnavailable"},
		{os.Geteuid(), launchID, lost, left, 503, "cancelled"},
		{os.Geteuid(), strings.ToUpper(launchID), lost, nil, 404, "LaunchNotFound"},
		{os.Geteuid() + 1, launchID, lost, nil, 403, "NotAllowed"},
	} {
		reader := launchReader(func() (agent.Result, error) { return test.sent, test.err })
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

		var got agent.Result // Its JSON has the same fields as the API's, with other values.

		if status == http.StatusOK && (json.Unmarshal([]byte(body), &got) != nil ||
			!reflect.DeepEqual(got, spelled(test.sent))) {
			t.Errorf("reading %s got %+v, want %+v", test.id, got, test.sent)
		}
	}
}

// spelled is a result with its outcome and reason as the API writes them.
func spelled(result agent.Result) agent.Result {
	result.Outcome = agent.Outcome(serverv1.Value(result.Outcome))
	result.Reason = serverv1.Value(result.Reason)

	return result
}

// The caller learns that Temporal didn't answer. Only the log has the cause.
func TestLaunchFailureText(t *testing.T) {
	t.Parallel()

	failed := fmt.Errorf("%w: %w", agent.ErrLaunchUnavailable, errStorage)
	reader := launchReader(func() (agent.Result, error) {
		return agent.Result{}, failed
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
		strings.Contains(body, agent.ErrLaunchUnavailable.Error()) {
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

		launches := app.Service{
			ProjectID: "project_1", Profiles: profiles, Launches: start,
			Repositories:  app.NewRepositories(fakeGit{}),
			CommandImages: []string{"sha256:" + strings.Repeat("a", 64)},
		}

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
			}, func(context.Context, agent.Launch) error { return nil })
		servers = append(servers, srv)
	}

	rapid.Check(t, func(trial *rapid.T) {
		peer := rapid.IntRange(0, len(servers)-1).Draw(trial, "peer")
		before := calls.Load()
		wantStatus, wantCalls := [4]int{202, 403, 403, 403}, [4]int32{1, 0, 0, 0}
		body := launchBody

		// Another caller also doesn't learn whether a folder has a repository.
		switch rapid.SampledFrom([]string{"none", "good", "bad"}).Draw(trial, "repository") {
		case "good":
			body = strings.Replace(body, "{", inRepository, 1)
		case "bad":
			body = strings.Replace(body, "{", strings.Replace(inRepository, "plans", "x", 1), 1)
			wantStatus[0], wantCalls[0] = 422, 0
		default:
		}

		status, _, _ := send(servers[peer].dial(t), postLaunch, len(body), body)

		if status != wantStatus[peer] || calls.Load()-before != wantCalls[peer] {
			trial.Fatalf("peer case %d got %d and %d lookups", peer, status, calls.Load()-before)
		}
	})
}

type refusedLaunch struct {
	from, to string
	state    llmprofile.State
	err      error
	status   int
	code     string
}

// longPrompt puts a prompt of so many bytes into a request.
func longPrompt(request string, size int) string {
	return strings.Replace(request, "- Reply", strings.Repeat("a", size), 1)
}

func refusedLaunches() []refusedLaunch {
	const ready = llmprofile.StateReady

	return []refusedLaunch{
		{`"worker":"alpha",`, "", ready, nil, 400, invalid},
		{`"alpha"`, `"Alpha"`, ready, nil, 400, `"field":"worker"`},
		{"{", `{"model":"--help",`, ready, nil, 400, `"field":"model"`},
		{"{", `{"model":"",`, ready, nil, 400, `"field":"model"`},
		{"{", `{"model":null,`, ready, nil, 400, invalid},
		{"{", `{"effort":"ultra",`, ready, nil, 400, `"field":"effort"`},
		{"{", `{"effort":"",`, ready, nil, 400, `"field":"effort"`},
		{"{", `{"effort":null,`, ready, nil, 400, invalid},
		{
			"{",
			strings.Replace(inRepository, "/plans", "plans", 1),
			ready,
			nil,
			400,
			`"field":"repository"`,
		},
		{`"worker":"alpha",`, `"worker":"alpha","worker":"beta",`, ready, nil, 400, invalid},
		{"{", `{"extra":true,`, ready, nil, 400, invalid},
		{"- Reply", strings.Repeat("a", 256<<10+1), ready, nil, 413, "PromptTooLarge"},
		{launchBody, longPrompt(agyBody(), 184<<10+1), ready, nil, 413, "184 KiB for agy"},
		{"sha256:", "sha512:", ready, nil, 400, invalid},
		{"claude-code:primary", "codex:primary", ready, nil, 400, invalid},
		{"}", "}" + strings.Repeat(" ", 1600<<10), ready, nil, 413, ""},
		{"{", strings.Replace(inRepository, launchCommit, "", 1), ready, nil, 400, invalid},
		{"{", strings.Replace(inRepository, launchCommit, "HEAD", 1), ready, nil, 400, invalid},
		{"{", strings.Replace(inRepository, "/plans", "plans", 1), ready, nil, 400, invalid},
		{"{", `{"repository":{"folder":"/plans"},`, ready, nil, 400, invalid},
		{
			"{",
			strings.Replace(inRepository, "plans", "x", 1),
			ready,
			nil,
			422,
			"UnsupportedRepository",
		},
		{"", "", llmprofile.StateUnavailable, nil, 422, profileNotReady},
		{"", "", "", llmprofile.ErrNotFound, 404, "ProfileNotFound"},
		{"", "", "", errStorage, 500, internal},
	}
}

func TestLaunchAdmission(t *testing.T) {
	t.Parallel()

	for _, test := range refusedLaunches() {
		srv := startLaunches(t, unixNetwork, os.Geteuid(), false,
			func(_ context.Context, _ string) (llmprofile.View, error) {
				var view llmprofile.View

				view.State = test.state

				return view, test.err
			}, func(context.Context, agent.Launch) error {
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

// Safety: a request with a name that the API doesn't have, such as an older one, starts
// nothing, also when all that it asks for is there, and the answer has that name.
func TestLaunchUnknownName(t *testing.T) {
	t.Parallel()

	srv := startLaunches(t, unixNetwork, os.Geteuid(), false,
		func(_ context.Context, call string) (llmprofile.View, error) {
			return profileView(call), nil
		}, func(context.Context, agent.Launch) error {
			t.Error("a launch with an unknown name reached Temporal")

			return nil
		})

	long := strings.Repeat("x", 100)

	for name, member := range map[string]string{
		"llm_profile":        `"llm_profile":"claude-code:primary",`,
		"image_digest":       `"image_digest":"sha256:` + strings.Repeat("a", 64) + `",`,
		"time_limit_seconds": `"time_limit_seconds":60,`,
		"harness_settings":   `"harness_settings":{},`,
		"allowed_commands":   `"harnessSettings":{"allowed_commands":[]},`,
		"refused_options": `"harnessSettings":{"allowedCommands":[` +
			`{"command":"cat","refused_options":["-v"]}]},`,
		long[:64]: `"` + long + `":1,`,
	} {
		asked := strings.Replace(launchBody, "{", "{"+member, 1)
		status, headers, body := send(srv.dial(t), postLaunch, len(asked), asked)

		if status != http.StatusBadRequest || headers.Get("Location") != "" ||
			!strings.Contains(body, `"field":"`+name+`"`) {
			t.Errorf("%s: got %d, %v, %s", name, status, headers, body)
		}
	}
}

// Safety: a list reaches the harness intact, and only on an image tested with the hook.
func TestLaunchCommands(t *testing.T) {
	t.Parallel()

	started := make(chan agent.Launch, 1)
	srv := startLaunches(t, unixNetwork, os.Geteuid(), false,
		func(_ context.Context, _ string) (llmprofile.View, error) {
			return profileView(""), nil
		}, func(_ context.Context, launch agent.Launch) error {
			started <- launch

			return nil
		})

	for _, test := range commandCases() {
		asked := test.request
		if test.settings != "" {
			asked = strings.Replace(asked, "{", "{"+test.settings+",", 1)
		}

		status, _, reply := send(srv.dial(t), postLaunch, len(asked), asked)
		if test.problem != "" {
			if status != 400 || len(started) != 0 || !strings.Contains(reply, test.problem) ||
				strings.Contains(reply, "cat") {
				t.Fatalf("%.80s got %d %s", asked, status, reply)
			}

			continue
		}

		if status != 202 || len(started) != 1 {
			t.Fatalf("%.80s got %d %s", asked, status, reply)
		}

		checkLaunchCommand(t, <-started, test.want)
	}
}

type commandCase struct{ request, settings, want, problem string }

func commandCases() []commandCase {
	const (
		list   = `[{"command":"git diff","refusedOptions":["--output"]},{"command":"cat"}]`
		field  = `"field":"harnessSettings.allowedCommands"`
		prefix = `"harnessSettings":{"allowedCommands":`
	)

	// Six bytes on the wire for each byte of both the longest prompt and the longest list.
	size := (8 << 10) - len(`[{"command":""}]`)
	long := `[{"command":"` + strings.Repeat(`\u0061`, size) + `"}]`
	big := strings.Replace(launchBody, "- Reply", strings.Repeat(`\u0061`, 256<<10), 1)
	other := strings.Replace(launchBody, "sha256:a", "sha256:b", 1)
	codex := strings.NewReplacer("claude-code", "codex", "claude", "codex").Replace(launchBody)

	return []commandCase{
		{other, "", "", ""},
		{other, prefix + "[]}", "", field},
		{other, prefix + list + "}", "", field},
		{launchBody, `"harnessSettings":null`, "", invalid},
		{launchBody, prefix + "null}", "", invalid},
		{launchBody, `"harnessSettings":{"other":[]}`, "", invalid},
		{launchBody, prefix + `[{"command":"cat","Other":1}]}`, "", invalid},
		{launchBody, prefix + `[{"command":"cat"},{"command":"cat"}]}`, "", field},
		{launchBody, prefix + `[{"command":"cat","refusedOptions":["bad"]}]}`, "", field},
		{launchBody, prefix + strings.Replace(long, "0061", "0061a", 1) + "}", "", field},
		{big, prefix + long + "}", strings.ReplaceAll(long, `\u0061`, "a"), ""},
		{launchBody, `"harnessSettings":{}`, "", ""},
		{launchBody, prefix + "[]}", "[]", ""},
		{launchBody, prefix + list + "}", list, ""},
		{codex, "", "", ""},
		{codex, prefix + "[]}", "[]", ""},
		{codex, prefix + list + "}", list, ""},
		{agyBody(), "", "", ""},
		{agyBody(), prefix + "[]}", "", field}, // Also on an image that takes a list.
		{agyBody(), prefix + list + "}", "", field},
	}
}

func checkLaunchCommand(t *testing.T, sent agent.Launch, list string) {
	t.Helper()

	stored, err := json.Marshal(sent)
	requireOK(t, err)

	var launch agent.Launch
	requireOK(t, json.Unmarshal(stored, &launch))
	requireOK(t, launch.Validate())

	if strings.Contains(string(stored), `"harnessSettings"`) != (list != "") {
		t.Fatalf("unexpected settings in %.300s", stored)
	}

	var got []string

	runner := app.Runner{View: func(context.Context, string) (workload.LocalView, error) {
		return workload.LocalView{}, fs.ErrNotExist
	}, Run: func(
		_ context.Context, _ workload.LocalOptions, _ *workload.BundleInfo, _ io.ReadSeeker,
		argv []string, _ io.Reader, _, _ io.Writer,
	) (string, int, error) {
		got = argv

		return "id", 0, nil
	}}
	runner.Launch(t.Context(), launch)

	if want := commandArguments(sent.Harness, list); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func commandArguments(harness, list string) []string {
	env := "AFAKT_ALLOWED_COMMANDS=" + list

	if harness == agent.Agy {
		return []string{
			"agy", "--dangerously-skip-permissions", "--sandbox=false",
			"--input-format", "stream-json", "--output-format", "stream-json",
		}
	}

	if harness == agent.Codex {
		args := []string{
			"codex", "exec", "--json", "--skip-git-repo-check",
			"--ignore-user-config", "--dangerously-bypass-approvals-and-sandbox",
		}

		if list != "" {
			args = append([]string{"env", env}, args...)
			args = append(
				args,
				"-c",
				`hooks.PreToolUse=[{matcher="Bash",hooks=[{type="command",`+
					`command="/usr/local/bin/af agent check-command || exit 2",timeout=10,onFailure="block"}]}]`,
				"-c",
				`projects={"/workspace"={trust_level="untrusted"}}`,
				"--dangerously-bypass-hook-trust",
			)
		}

		return append(args, "-")
	}

	args := []string{"env", "CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=0"}
	if list != "" {
		args = append(args, env)
	}

	args = append(args, "claude", "-p", "--dangerously-skip-permissions",
		"--strict-mcp-config", "--mcp-config", `{"mcpServers":{}}`)

	if list != "" {
		const hook = `[{"matcher":"Bash|PowerShell","hooks":[{"type":"command",` +
			`"command":"/usr/local/bin/af agent check-command || exit 2","timeout":10,"onFailure":"block"}]}]`

		args = append(
			args,
			"--setting-sources",
			"",
			"--settings",
			`{"disableAllHooks":false,"hooks":{"PreToolUse":`+hook+`,"PreSkillShellCommand":`+hook+`}}`,
		)
	}

	return args
}

func TestLaunchSubmission(t *testing.T) {
	t.Parallel()

	checker, err := wirecheck.New(serverv1.Schemas)
	requireOK(t, err)

	started := make(chan agent.Launch, 2)

	ready := func(_ context.Context, call string) (llmprofile.View, error) {
		return profileView(call), nil
	}

	var servers [2]*server

	for index, startErr := range []error{nil, errStorage} {
		servers[index] = startLaunches(t, unixNetwork, os.Geteuid(), false, ready,
			func(_ context.Context, launch agent.Launch) error {
				started <- launch

				return startErr
			})
	}

	rapid.Check(t, func(trial *rapid.T) {
		worker := rapid.SampledFrom([]string{"alpha", "beta", "alpha-1"}).Draw(trial, "worker")
		// A quotation mark takes two bytes in the request, so a long prompt needs 500 KiB.
		quotes := rapid.SampledFrom([]int{0, 250 << 10}).Draw(trial, "quotes")
		prompt := "- \"quoted\"\n" + rapid.StringMatching("[a-z]{1,30}").Draw(trial, "prompt") +
			strings.Repeat(`"`, quotes)
		peer := rapid.IntRange(0, 1).Draw(trial, "acknowledgement")
		asked := strings.Replace(launchBody, "alpha", worker, 1)
		asked = strings.Replace(asked, `"- Reply"`, strconv.Quote(prompt), 1)
		commit := rapid.SampledFrom([]string{"", launchCommit}).Draw(trial, "commit")
		asked = strings.Replace(
			asked,
			"{",
			map[string]string{"": "{", launchCommit: inRepository}[commit],
			1,
		)
		fields := rapid.SampledFrom([]string{
			"", `"model":"opus[1m]",`, `"effort":"max",`, `"model":"a","effort":"low",`,
		}).Draw(trial, "model and effort")
		asked = strings.Replace(asked, "{", "{"+fields, 1)
		status, headers, body := send(servers[peer].dial(t), postLaunch, len(asked), asked)

		if len(started) != 1 {
			trial.Fatalf("submission count = %d", len(started))
		}

		got := <-started
		if got.Validate() != nil || got.Worker != worker || got.Prompt != prompt ||
			got.RepositoryCommit+chosenFields(got) != commit+fields ||
			headers.Get("Location") != "/api/v1/agent-launches/"+got.LaunchID+"/result" ||
			strings.Contains(body, madeUp) || strings.Contains(body, "quoted") {
			trial.Fatalf("invalid submission or response: %v %d %s", headers, status, body)
		}

		expectLaunchReply(trial, checker, peer == 1, status, body, servers[peer].logs.String(), got)
	})
}

// chosenFields is how a request writes the model and effort of a launch.
func chosenFields(launch agent.Launch) string {
	var fields string

	if launch.Model != "" {
		fields = `"model":"` + launch.Model + `",`
	}

	if launch.Effort != "" {
		fields += `"effort":"` + launch.Effort + `",`
	}

	return fields
}

// Safety: a launch starts only with a limit from 60 to 7200 seconds, and one that names
// none gets 1800. A null or a number that isn't a whole one within them is refused.
func TestLaunchTimeLimit(t *testing.T) {
	t.Parallel()

	started := make(chan agent.Launch, 1)
	srv := startLaunches(t, unixNetwork, os.Geteuid(), false,
		func(_ context.Context, call string) (llmprofile.View, error) {
			return profileView(call), nil
		}, func(_ context.Context, launch agent.Launch) error {
			started <- launch

			return nil
		})

	rapid.Check(t, func(trial *rapid.T) {
		field := rapid.OneOf(
			rapid.SampledFrom([]string{
				"", "60", "7200", "0", "59", "7201", "-1", "null", "60.5", "1e30",
				"99999999999999999999", `"60"`,
			}),
			rapid.Map(rapid.IntRange(-9000, 9000), strconv.Itoa),
		).Draw(trial, "limit")

		for len(started) > 0 {
			<-started // A failed draw leaves its launch, which would block the next one.
		}

		asked := limitedBody(field)
		status, _, body := send(srv.dial(t), postLaunch, len(asked), asked)
		want, starts := startedLimit(field)

		switch {
		case !starts && status == http.StatusBadRequest && len(started) == 0:
		case starts && status == http.StatusAccepted && len(started) == 1:
			if got := <-started; got.TimeLimitSeconds != want {
				trial.Fatalf("%q started with %d", field, got.TimeLimitSeconds)
			}
		default:
			trial.Fatalf("%q got %d %s and %d starts", field, status, body, len(started))
		}
	})
}

// limitedBody is a request with this text as its time limit, or with none.
func limitedBody(field string) string {
	if field == "" {
		return launchBody
	}

	return strings.Replace(launchBody, "{", `{"timeLimitSeconds":`+field+",", 1)
}

// startedLimit returns the limit of the launch that a request with this field starts, and
// whether it starts one.
func startedLimit(field string) (int, bool) {
	if field == "" {
		return 1800, true
	}

	seconds, err := strconv.Atoi(field)

	return seconds, err == nil && seconds >= 60 && seconds <= 7200
}

func expectLaunchReply(
	trial *rapid.T, checker *wirecheck.Checker, lost bool, status int, body, logs string,
	launch agent.Launch,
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
	if lost || status != 202 || err != nil || accepted.LaunchID != launch.LaunchID {
		trial.Fatalf("reply got %d %s, %v", status, body, err)
	}
}

func TestLaunchResponse(t *testing.T) {
	t.Parallel()

	srv := startLaunches(t, unixNetwork, os.Geteuid(), false,
		func(ctx context.Context, call string) (llmprofile.View, error) {
			time.Sleep(6 * time.Second) // Longer than the listener's usual write deadline.

			return profileView(call), ctx.Err()
		}, func(ctx context.Context, _ agent.Launch) error {
			conn, err := new(net.Dialer).DialContext(ctx, tcpNetwork, "127.0.0.1:0")
			if err != nil {
				return fmt.Errorf("dial Temporal: %w", err)
			}

			_ = conn.Close()

			return nil
		})

	status, headers, body := send(srv.dial(t), postLaunch, len(launchBody), launchBody)
	if status != 503 || headers.Get("Location") == "" ||
		!strings.Contains(body, "TemporalUnavailable") {
		t.Errorf("delayed start returned %d, %v, %s", status, headers, body)
	}
}
