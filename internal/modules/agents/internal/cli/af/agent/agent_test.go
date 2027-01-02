// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/creack/pty"
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/agents/internal/cli/af/agent"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

const (
	launchID   = "agent_launch_01kc000000e008000000000001"
	agentID    = "agent_01kc000000e008000000000002"
	workloadID = "workload_01kc000000e008000000000002"
	workerID   = "worker_01kc000000e008000000000003"
	submitPath = "/api/v1/agent-launch-requests"
	resultPath = "/api/v1/agent-launches/" + launchID + "/result"
	digest     = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	invocation = "af-next --socket /run/s"
	readIt     = invocation + " agent result " + launchID

	succeeded = `"outcome":"Succeeded","reason":"","exitCode":0`
	// The words of the commands.
	group, runWord, resultWord = "agent", "run", "result"
)

// standIn is the two routes of the server.
type standIn struct {
	mu        sync.Mutex
	submitted [][]byte
	reads     int
	// submit answers a submission, or nil accepts it.
	submit http.HandlerFunc
	// read answers the nth read of the result, or nil answers with a success.
	read func(w http.ResponseWriter, nth int)
}

func (s *standIn) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	body, _ := io.ReadAll(request.Body)

	s.mu.Lock()

	switch {
	case request.Method == http.MethodPost && request.URL.Path == submitPath:
		s.submitted = append(s.submitted, body)
		answer := s.submit
		s.mu.Unlock()

		if answer == nil {
			answer = accept
		}

		answer(writer, request)
	case request.Method == http.MethodGet && request.URL.Path == resultPath:
		s.reads++
		nth, answer := s.reads, s.read
		s.mu.Unlock()

		if answer == nil {
			ended(writer, succeeded, "answer\n", "")

			return
		}

		answer(writer, nth)
	default:
		s.mu.Unlock()
		problem(writer, http.StatusNotFound, "LaunchNotFound")
	}
}

func (s *standIn) counts() (int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.submitted), s.reads
}

func (s *standIn) request(t *testing.T) map[string]any {
	t.Helper()

	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.submitted) != 1 {
		t.Fatalf("the server got %d submissions", len(s.submitted))
	}

	var body map[string]any

	err := json.Unmarshal(s.submitted[0], &body)
	if err != nil {
		t.Fatal(err)
	}

	return body
}

func respond(writer http.ResponseWriter, status int, body string) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_, _ = io.WriteString(writer, body)
}

func accept(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Location", resultPath)
	respond(writer, http.StatusAccepted, `{"agentID":"`+agentID+`","launchID":"`+launchID+`"}`)
}

func problem(writer http.ResponseWriter, status int, code string) {
	writer.Header().Set("Content-Type", "application/problem+json")
	writer.WriteHeader(status)
	_, _ = io.WriteString(writer, `{"type":"about:blank","title":"t","status":1,"code":"`+code+
		`","detail":"the server says `+code+`"}`)
}

func running(writer http.ResponseWriter) {
	respond(writer, http.StatusAccepted, `{"launchID":"`+launchID+`","outcome":"Running"}`)
}

func ended(writer http.ResponseWriter, how, stdout, stderr string) {
	respond(writer, http.StatusOK, `{"launchID":"`+launchID+`","worker":"`+workerID+
		`","workloadID":"`+workloadID+`",`+how+`,"stdout":`+quoted(stdout)+`,"stderr":`+
		quoted(stderr)+`}`)
}

// quoted writes text as a string of JSON.
func quoted(text string) string {
	written, err := json.Marshal(text)
	if err != nil {
		panic(err) // A string always has a form in JSON.
	}

	return string(written)
}

func serve(t *testing.T, server *standIn) string {
	t.Helper()

	answering := httptest.NewServer(server)
	t.Cleanup(answering.Close)

	return answering.URL
}

// line is one command line, with what it reads and where it writes.
type line struct {
	address string
	stdin   io.Reader
	out     io.Writer
	errOut  io.Writer
	env     map[string]string
}

// root builds the commands as af-next does.
func (l line) root(args []string) *cobra.Command {
	process := cli.Process{
		Args: args, Stdin: l.stdin, Stdout: l.out, Stderr: l.errOut, Version: "v1",
		LookupEnv: func(key string) (string, bool) {
			value, set := l.env[key]

			return value, set
		},
		Program: "af-next",
	}

	root := new(cobra.Command)
	root.Use = "af"
	root.SilenceErrors, root.SilenceUsage = true, true
	root.SetFlagErrorFunc(cli.FlagErrorFunc)
	root.SetArgs(args)
	root.SetIn(l.stdin)
	root.SetOut(l.out)
	root.SetErr(l.errOut)

	output := cli.RegisterOutputFlags(root, "AFAKT_NEXT_")
	root.AddCommand(agent.NewCmdAgent(agent.Options{
		Client: func() (*sdk.Client, error) {
			return sdk.New(sdk.Config{
				Address: l.address, Socket: "", CheckPeer: nil, Timeout: 0, MaxAnswer: 0,
			})
		},
		Process: process, Output: output,
		Invocation:       func() string { return invocation },
		SecretInvocation: func() string { return "afakt-next --socket /run/s" },
		Refused:          nil, LogRefusal: nil,
	}))

	return root
}

// status runs a built command line as af-next does, and returns its status.
func status(ctx context.Context, root *cobra.Command) int {
	return cli.Exit(
		root.ExecuteContext(ctx), root.ErrOrStderr(), cli.OutputMode{Format: "", Agent: false},
	)
}

// invoke runs a command line, and returns its status and its two streams.
func invoke(t *testing.T, address, stdin string, args ...string) (int, string, string) {
	t.Helper()

	var out, errOut strings.Builder

	command := line{
		address: address, stdin: strings.NewReader(stdin), out: &out, errOut: &errOut, env: nil,
	}.root(args)

	return status(t.Context(), command), out.String(), errOut.String()
}

// launch is the start of a command line of run with all that it needs.
func launch(more ...string) []string {
	return runWith("claude", "claude-code:primary", digest, more...)
}

// runWith is a command line of run that names a harness, a profile and an image. An
// empty one is left out.
func runWith(harness, profile, image string, more ...string) []string {
	args := []string{group, runWord}

	for option, value := range map[string]string{
		"--harness": harness, "--llm-profile": profile, "--image": image,
	} {
		if value != "" {
			args = append(args, option, value)
		}
	}

	return append(args, more...)
}

// asks is the command line of result.
func asks(more ...string) []string {
	return append([]string{group, resultWord}, more...)
}

// Run prints only the ID, and succeeds while the agent still runs.
func TestRunPrintsTheID(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		flags []string
		want  string
	}{
		"plain": {nil, launchID + "\n"},
		"json": {
			[]string{"--json"},
			`{"launch":{"agentID":"` + agentID + `","launchID":"` + launchID +
				`"},"schema_version":"v1"}` + "\n",
		},
	} {
		server := new(standIn)
		status, out, errOut := invoke(t, serve(t, server), "",
			launch(append(test.flags, "-p", "hello")...)...)

		submitted, reads := server.counts()
		if status != 0 || out != test.want || errOut != "" || submitted != 1 || reads != 0 {
			t.Errorf("%s: status %d, out %q, err %q, %d and %d",
				name, status, out, errOut, submitted, reads)
		}
	}
}

// The request has what the options say, and nothing that they leave out.
func TestRunRequest(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		args []string
		want string
	}{
		"the least": {
			launch("-p", "hello"),
			`{"harness":"claude","imageDigest":"` + digest +
				`","llmProfile":"claude-code:primary","prompt":"hello"}`,
		},
		"all": {
			runWith(
				"codex", "codex:work", digest, "--model", "gpt-5.5", "--effort", "high",
				"--timeout", "45m", "--repo", "tbhb-dev/afakt", "--ref", "main", "-p", "hello",
			),
			`{"effort":"high","harness":"codex","imageDigest":"` + digest +
				`","llmProfile":"codex:work","model":"gpt-5.5","prompt":"hello",` +
				`"timeLimitSeconds":2700,"workspace":{"git":{"ref":"main",` +
				`"repository":"https://github.com/tbhb-dev/afakt"}}}`,
		},
		"an address": {
			launch("--repo", "https://example.test/widgets.git", "-p", "hello"),
			`{"harness":"claude","imageDigest":"` + digest +
				`","llmProfile":"claude-code:primary","prompt":"hello",` +
				`"workspace":{"git":{"repository":"https://example.test/widgets.git"}}}`,
		},
	} {
		server := new(standIn)
		status, _, errOut := invoke(t, serve(t, server), "", test.args...)

		body, err := json.Marshal(server.request(t))
		if err != nil || status != 0 || string(body) != test.want {
			t.Errorf("%s: status %d, %s, %q", name, status, body, errOut)
		}
	}
}

// A prompt arrives unchanged as text, from a file, and from standard input.
func TestPromptUnchanged(t *testing.T) {
	t.Parallel()

	const prompt = "-p \"quoted\" 'text'\n\twith <tags> & a last line\r\n\n  "

	file := filepath.Join(t.TempDir(), "prompt")

	err := os.WriteFile(file, []byte(prompt), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	for name, args := range map[string][]string{
		"text":  {"-p", prompt},
		"long":  {"--prompt=" + prompt},
		"file":  {"-f", file},
		"stdin": {"-f", "-"},
	} {
		server := new(standIn)
		status, _, errOut := invoke(t, serve(t, server), prompt, launch(args...)...)

		if got := server.request(t)["prompt"]; status != 0 || got != prompt {
			t.Errorf("%s: status %d, %q, %q", name, status, got, errOut)
		}
	}
}

// pastedValue stands for a secret that someone pasted into the wrong place.
const pastedValue = "sk-made-up-value"

// refusal is a command line that says what's wrong with it.
type refusal struct {
	args  []string
	stdin string
	says  string
}

// refused checks that each command line says what's wrong, never repeats a value, and
// sends nothing.
func refused(t *testing.T, cases map[string]refusal) {
	t.Helper()

	for name, test := range cases {
		server := new(standIn)
		status, out, errOut := invoke(t, serve(t, server), test.stdin, test.args...)

		if submitted, _ := server.counts(); status != 1 || out != "" || submitted != 0 ||
			!strings.Contains(errOut, test.says) || strings.Contains(errOut, pastedValue) {
			t.Errorf("%s: status %d, out %q, err %.300q", name, status, out, errOut)
		}
	}
}

// A wrong command line says which option is wrong and what it accepts.
func TestRunRefusesOptions(t *testing.T) {
	t.Parallel()

	const (
		claude, profile = "claude", "claude-code:a"
		badTime         = "--timeout takes"
	)

	refused(t, map[string]refusal{
		"no harness": {runWith("", profile, digest, "-p", "x"), "", "--harness is required"},
		"no profile": {runWith(claude, "", digest, "-p", "x"), "", "--llm-profile is required"},
		"no image":   {runWith(claude, profile, "", "-p", "x"), "", "--image is required"},
		"a harness": {
			runWith(pastedValue, profile, digest, "-p", "x"), "",
			"--harness takes claude, codex, or agy",
		},
		"a profile": {
			runWith(claude, "codex:a", digest, "-p", "x"), "", "--llm-profile takes PROVIDER:NAME",
		},
		"a tag": {
			runWith(claude, profile, "ghcr.io/x/y:latest", "-p", "x"), "",
			"--image takes the image's digest",
		},
		"a model":          {launch("--model", "-"+pastedValue, "-p", "x"), "", "--model takes"},
		"an empty model":   {launch("--model=", "-p", "x"), "", "--model can't be empty"},
		"an effort":        {launch("--effort", pastedValue, "-p", "x"), "", "--effort takes low"},
		"no duration":      {launch("--timeout", pastedValue, "-p", "x"), "", badTime},
		"a short time":     {launch("--timeout", "59s", "-p", "x"), "", badTime},
		"a long time":      {launch("--timeout", "3h", "-p", "x"), "", badTime},
		"no time":          {launch("--timeout", "0", "-p", "x"), "", badTime},
		"part of a second": {launch("--timeout", "90500ms", "-p", "x"), "", badTime},
		"a path": {
			launch("--repo", "../"+pastedValue, "-p", "x"),
			"",
			"--repo takes OWNER/NAME",
		},
		"dots": {
			launch("--repo", "owner/..", "-p", "x"),
			"",
			"--repo takes OWNER/NAME",
		},
		"a password": {
			launch("--repo", "https://a:"+pastedValue+"@example.test/r", "-p", "x"), "",
			"--repo has a user name or a password",
		},
		"a ref alone": {launch("--ref", "main", "-p", "x"), "", "--ref needs --repo"},
		"a bad ref": {
			launch("--repo", "a/b", "--ref", "-"+pastedValue, "-p", "x"), "",
			"--ref can't start with a hyphen",
		},
		"an argument": {launch("-p", "x", pastedValue), "", "run takes no argument"},
	})
}

// A prompt that's missing, doubled, or outside its limits says so.
func TestRunRefusesPrompts(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("a", 256<<10+1)
	missing := filepath.Join(t.TempDir(), "missing")
	piped := func(harness, profile string) []string {
		return runWith(harness, profile, digest, "-f", "-")
	}
	claude := piped("claude", "claude-code:a")

	const text = "takes a prompt in UTF-8"

	refused(t, map[string]refusal{
		"no prompt":             {launch(), "", "give one prompt"},
		"two prompts":           {launch("-p", "x", "-f", missing), "", "give one prompt"},
		"the same prompt twice": {launch("-p", "x", "-p", "y"), "", "give --prompt only one time"},
		"a blank prompt":        {launch("-p", " \n"), "", "--prompt " + text},
		"a NUL byte":            {claude, "a\x00b", "--prompt-file " + text},
		"not UTF-8":             {claude, "a\xffb", "--prompt-file " + text},
		"a long prompt": {
			claude, long, "--prompt-file takes a prompt of up to 256 KiB (262144 bytes) for claude",
		},
		"a long prompt for agy": {
			piped("agy", "agy:a"),
			long,
			"up to 184 KiB (188416 bytes) for agy",
		},
		"no file": {
			launch("-f", missing),
			"",
			"Can't read the prompt of --prompt-file",
		},
	})
}

// The longest prompt goes, also one that JSON makes 6 times as long.
func TestRunLongestPrompt(t *testing.T) {
	t.Parallel()

	prompt := strings.Repeat("<", 256<<10)
	server := new(standIn)
	status, _, errOut := invoke(t, serve(t, server), prompt, launch("-f", "-")...)

	if got := server.request(t)["prompt"]; status != 0 || got != prompt {
		t.Errorf("status %d, %.200q", status, errOut)
	}
}

// With --json, result prints one object with the whole result.
func TestResultJSON(t *testing.T) {
	t.Parallel()

	const stdout = "the answer\x1b]52;c;aGk=\a"

	server := new(standIn)
	server.read = func(writer http.ResponseWriter, _ int) { ended(writer, succeeded, stdout, "") }

	status, out, _ := invoke(t, serve(t, server), "", asks(launchID, "--json")...)

	var shown map[string]any

	err := json.Unmarshal([]byte(out), &shown)
	launched, _ := shown["launch"].(map[string]any)

	if err != nil || status != 0 || shown["schema_version"] != "v1" ||
		launched["stdout"] != stdout ||
		launched["outcome"] != "Succeeded" ||
		launched["launchID"] != launchID ||
		strings.ContainsRune(out, 0x1b) {
		t.Errorf("status %d, %q, %v", status, out, err)
	}
}

// Only a success ends with status 0.
func TestStatus(t *testing.T) {
	t.Parallel()

	for how, code := range map[string]string{
		`"outcome":"Failed","reason":"HarnessFailed","exitCode":0`:  "launch-failed",
		`"outcome":"TimedOut","reason":"TimeLimit","exitCode":null`: "launch-timed-out",
		`"outcome":"Lost","reason":"ExitUnknown","exitCode":null`:   "launch-lost",
		succeeded: "",
	} {
		server := new(standIn)
		server.read = func(writer http.ResponseWriter, _ int) { ended(writer, how, "out", "err") }
		address := serve(t, server)

		want := 0
		if code != "" {
			want = 1
		}

		for _, args := range [][]string{asks(launchID)} {
			status, out, errOut := invoke(t, address, "", args...)
			said := strings.Contains(errOut, "err\nerror: "+code+": ")

			if status != want || out != "out" || said != (code != "") {
				t.Errorf("%s %v: status %d, out %q, err %q", how, args[1], status, out, errOut)
			}
		}
	}
}

// A launch that still runs gives no result, and result says so.
func TestResultRunning(t *testing.T) {
	t.Parallel()

	server := new(standIn)
	server.read = func(writer http.ResponseWriter, _ int) { running(writer) }
	address := serve(t, server)

	status, out, errOut := invoke(t, address, "", asks(launchID)...)
	if status != 1 || out != "" || errOut != "error: launch-running: The agent of the launch "+
		launchID+" hasn't finished. Read its result later: "+readIt+"\n" {
		t.Errorf("status %d, out %q, err %q", status, out, errOut)
	}

	status, out, errOut = invoke(t, address, "", asks(launchID, "--json")...)
	if status != 1 || out != "" || !strings.Contains(errOut, `"code":"launch-running"`) ||
		!strings.Contains(errOut, `"hint":"`+readIt+`"`) {
		t.Errorf("--json: status %d, out %q, err %q", status, out, errOut)
	}
}

// A server without a record of a launch says so, and nothing starts again.
func TestResultUnknown(t *testing.T) {
	t.Parallel()

	server := new(standIn)
	server.read = func(writer http.ResponseWriter, _ int) {
		problem(writer, http.StatusNotFound, "LaunchNotFound")
	}

	status, out, errOut := invoke(t, serve(t, server), "", asks(launchID)...)
	submitted, reads := server.counts()

	if status != 1 || out != "" || submitted != 0 || reads != 1 ||
		!strings.HasPrefix(errOut, "error: launch-not-found: The server has no record") ||
		!strings.Contains(errOut, "restart") {
		t.Errorf("status %d, out %q, err %q, %d reads", status, out, errOut, reads)
	}
}

// A command that the group doesn't have fails, and its argument isn't repeated.
func TestMistypedCommand(t *testing.T) {
	t.Parallel()

	server := new(standIn)
	status, out, errOut := invoke(t, serve(t, server), "", group, "resutl", launchID)
	submitted, reads := server.counts()

	if status != 1 || out != "" || submitted != 0 || reads != 0 ||
		!strings.HasPrefix(errOut, "error: usage: ") || !strings.Contains(errOut, "result, run") ||
		strings.Contains(errOut, "resutl") {
		t.Errorf("status %d, out %q, err %q", status, out, errOut)
	}
}

// An argument that no launch has as its ID goes nowhere, and isn't repeated.
func TestResultArgument(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{
		asks(), asks("made-up-secret"), asks(workloadID), asks(launchID, launchID),
	} {
		server := new(standIn)
		status, out, errOut := invoke(t, serve(t, server), "", args...)

		if _, reads := server.counts(); status != 1 || out != "" || reads != 0 ||
			!strings.HasPrefix(errOut, "error: usage: ") || strings.Contains(errOut, "made-up") {
			t.Errorf("%v: status %d, %q", args, status, errOut)
		}
	}
}

// located answers a submission and names the launch.
func located(status int, body string) http.HandlerFunc {
	return func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Location", resultPath)
		respond(writer, status, body)
	}
}

// cut sends the headers, and drops the connection before the body is whole.
func cut(status int, at string) http.HandlerFunc {
	return func(writer http.ResponseWriter, _ *http.Request) {
		if at != "" {
			writer.Header().Set("Location", at)
		}

		writer.Header().Set("Content-Length", "100")
		writer.WriteHeader(status)
		_, _ = io.WriteString(writer, "{")
		_ = http.NewResponseController(writer).Flush()

		panic(http.ErrAbortHandler)
	}
}

func coded(status int, code string) http.HandlerFunc {
	return func(writer http.ResponseWriter, _ *http.Request) { problem(writer, status, code) }
}

func lost(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }

// If nobody knows whether the launch started, run says so, with the ID that the server
// gave, and never sends the request again.
func TestRunUnsure(t *testing.T) {
	t.Parallel()

	const (
		known = "error: launch-unconfirmed: The agent of the launch " + launchID +
			" may be running"
		unknown = "error: launch-unknown: Nobody knows whether the launch started, so the " +
			"agent may be running"
		unavailable = `{"code":"TemporalUnavailable"}`
	)

	unnamed := func(w http.ResponseWriter, _ *http.Request) { respond(w, 202, `{}`) }
	wrongName := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "/api/v1/agent-launches/x;rm/result")
		respond(w, 503, unavailable)
	}

	for name, test := range map[string]struct {
		submit http.HandlerFunc
		says   string
	}{
		"not acknowledged":           {located(503, unavailable), known},
		"a cut refusal":              {cut(503, resultPath), known},
		"a cut answer without an ID": {cut(202, ""), unknown},
		"a lost connection":          {lost, unknown},
		"a fault of the server":      {coded(500, "Internal"), unknown},
		"an answer without an ID":    {unnamed, unknown},
		"an ID that's none":          {wrongName, "error: temporal-unavailable: "},
		"a refusal":                  {coded(404, "ProfileNotFound"), "error: profile-not-found: "},
		"not ready":                  {coded(422, "ProfileNotReady"), "error: profile-not-ready: "},
		"no secret store": {
			coded(503, "SecretStoreUnavailable"), "error: secret-store-unavailable: ",
		},
		"too slow": {coded(504, "Timeout"), "error: timeout: "},
	} {
		server := new(standIn)
		server.submit = test.submit

		status, out, errOut := invoke(t, serve(t, server), "", launch("-p", "x")...)
		submitted, reads := server.counts()
		commanded := strings.HasSuffix(errOut, "Read its result: "+readIt+"\n")

		if status != 1 || out != "" || submitted != 1 || reads != 0 ||
			!strings.HasPrefix(errOut, test.says) || commanded != (test.says == known) {
			t.Errorf("%s: status %d, out %q, err %q, %d", name, status, out, errOut, submitted)
		}
	}
}

// The Location header still gives the launch ID if the acceptance body is unusable.
func TestRunCutAcceptance(t *testing.T) {
	t.Parallel()

	const partial = `{"launch":{"agentID":"","launchID":"` + launchID + `"},"schema_version":"v1"}` + "\n"

	for name, test := range map[string]struct {
		submit http.HandlerFunc
		args   []string
		output string
	}{
		"cut plain": {cut(202, resultPath), launch("-p", "x"), launchID + "\n"},
		"cut JSON":  {cut(202, resultPath), launch("--json", "-p", "x"), partial},
		"wrong IDs": {
			located(202, `{"agentID":"`+workloadID+`","launchID":"`+agentID+`"}`),
			launch("--json", "-p", "x"), partial,
		},
	} {
		server := new(standIn)
		server.submit = test.submit

		status, out, errOut := invoke(t, serve(t, server), "", test.args...)
		if submitted, _ := server.counts(); status != 0 || out != test.output || submitted != 1 {
			t.Errorf(
				"%s: exit %d, out %q, err %q, submits %d",
				name,
				status,
				out,
				errOut,
				submitted,
			)
		}
	}
}

// Without a server, no launch started.
func TestNoServer(t *testing.T) {
	t.Parallel()

	answering := httptest.NewServer(http.NotFoundHandler())
	answering.Close()

	status, _, errOut := invoke(t, answering.URL, "", launch("-p", "x")...)
	if status != 1 || !strings.HasPrefix(errOut, "error: server-unreachable: No launch started: ") {
		t.Errorf("run: status %d, %q", status, errOut)
	}

	status, _, errOut = invoke(t, answering.URL, "", asks(launchID)...)
	if status != 1 || !strings.HasPrefix(errOut, "error: server-unreachable: ") {
		t.Errorf("result: status %d, %q", status, errOut)
	}
}

// A terminal shows what it would obey as text, from both streams of the agent.
func TestTerminal(t *testing.T) {
	t.Parallel()

	const (
		hostile = "\x1b]52;c;aGk=\a\x1b[31mred\x1b[0m \u202etext\n"
		visible = `\x1b]52;c;aGk=\a` + "\x1b[31mred\x1b[0m " + `\u202etext` + "\r\n"
	)

	server := new(standIn)
	server.read = func(writer http.ResponseWriter, _ int) {
		ended(writer, succeeded, "out "+hostile, "err "+hostile)
	}
	address := serve(t, server)

	for _, args := range [][]string{asks(launchID, "--plain")} {
		terminal, user, err := pty.Open()
		if errors.Is(err, pty.ErrUnsupported) {
			t.Skip("this system has no pseudo-terminal")
		}

		if err != nil {
			t.Fatal(err)
		}

		got := make(chan string, 1)

		go func() {
			data, _ := io.ReadAll(terminal)
			got <- string(data)
		}()

		command := line{
			address: address, stdin: strings.NewReader(""), out: user, errOut: user, env: nil,
		}.root(args)
		code := status(t.Context(), command)

		err = user.Close()
		if err != nil {
			t.Fatal(err)
		}

		shown := <-got
		_ = terminal.Close()

		if code != 0 || !strings.Contains(shown, "out "+visible+"err "+visible) ||
			strings.Contains(shown, "\x1b]52") || strings.ContainsRune(shown, '\u202e') {
			t.Errorf(
				"%v: status %d, %q, want %q",
				args,
				code,
				shown,
				"out "+visible+"err "+visible,
			)
		}
	}
}

// An interrupt before the server's answer says that the agent may be running.
func TestSubmitInterrupted(t *testing.T) {
	t.Parallel()

	ctx, interrupt := context.WithCancelCause(t.Context())
	defer interrupt(nil)

	release := make(chan struct{})
	server := new(standIn)
	server.submit = func(http.ResponseWriter, *http.Request) {
		interrupt(new(cli.CancelError))

		<-release
	}
	address := serve(t, server)
	t.Cleanup(func() { close(release) })

	var out, errOut strings.Builder

	command := line{
		address: address, stdin: strings.NewReader(""), out: &out, errOut: &errOut, env: nil,
	}.root(launch("-p", "x"))

	if status(ctx, command) != 2 || out.String() != "" ||
		!strings.HasPrefix(
			errOut.String(),
			"error: interrupted: Nobody knows whether the launch",
		) ||
		!strings.Contains(errOut.String(), invocation+" workload list") {
		t.Errorf("out %q, err %q", out.String(), errOut.String())
	}
}
