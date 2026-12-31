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
	"strings"
	"sync"
	"testing"

	"github.com/creack/pty"
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/agents/internal/cli/afakt/agent"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

const (
	launchID   = "agent_launch_01kc000000e008000000000001"
	workloadID = "workload_01kc000000e008000000000002"
	workerID   = "worker_01kc000000e008000000000003"
	resultPath = "/api/v1/agent-launches/" + launchID + "/result"
	invocation = "afakt-next --socket /run/s"
	readIt     = invocation + " agent result " + launchID

	succeeded = `"outcome":"Succeeded","reason":"","exitCode":0`
	// The words of the commands.
	group, resultWord = "agent", "result"
)

// standIn is the routes of the server.
type standIn struct {
	mu        sync.Mutex
	submitted [][]byte
	reads     int
	// read answers the nth read of the result, or nil answers with a success.
	read func(w http.ResponseWriter, nth int)
}

func (s *standIn) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	s.mu.Lock()

	switch {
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

func respond(writer http.ResponseWriter, status int, body string) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_, _ = io.WriteString(writer, body)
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

// root builds the commands as afakt-next does.
func (l line) root(args []string) *cobra.Command {
	process := cli.Process{
		Args: args, Stdin: l.stdin, Stdout: l.out, Stderr: l.errOut, Version: "v1",
		LookupEnv: func(key string) (string, bool) {
			value, set := l.env[key]

			return value, set
		},
		Program: "afakt-next",
	}

	root := new(cobra.Command)
	root.Use = "afakt"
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
		Invocation: func() string { return invocation },
	}))

	return root
}

// status runs a built command line as afakt-next does, and returns its status.
func status(ctx context.Context, root *cobra.Command) int {
	return cli.Exit(
		root.ExecuteContext(ctx), root.ErrOrStderr(), cli.OutputMode{Format: "", Agent: false},
	)
}

// invoke runs a command line, and returns its status and its two streams.
func invoke(t *testing.T, address string, args ...string) (int, string, string) {
	t.Helper()

	var out, errOut strings.Builder

	command := line{
		address: address, stdin: strings.NewReader(""), out: &out, errOut: &errOut, env: nil,
	}.root(args)

	return status(t.Context(), command), out.String(), errOut.String()
}

// asks is the command line of result.
func asks(more ...string) []string {
	return append([]string{group, resultWord}, more...)
}

// With --json, result prints one object with the whole result.
func TestResultJSON(t *testing.T) {
	t.Parallel()

	const stdout = "the answer\x1b]52;c;aGk=\a"

	server := new(standIn)
	server.read = func(writer http.ResponseWriter, _ int) { ended(writer, succeeded, stdout, "") }

	status, out, _ := invoke(t, serve(t, server), asks(launchID, "--json")...)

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
			status, out, errOut := invoke(t, address, args...)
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

	status, out, errOut := invoke(t, address, asks(launchID)...)
	if status != 1 || out != "" || errOut != "error: launch-running: The agent of the launch "+
		launchID+" hasn't finished. Read its result later: "+readIt+"\n" {
		t.Errorf("status %d, out %q, err %q", status, out, errOut)
	}

	status, out, errOut = invoke(t, address, asks(launchID, "--json")...)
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

	status, out, errOut := invoke(t, serve(t, server), asks(launchID)...)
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
	status, out, errOut := invoke(t, serve(t, server), group, "resutl", launchID)
	submitted, reads := server.counts()

	if status != 1 || out != "" || submitted != 0 || reads != 0 ||
		!strings.HasPrefix(errOut, "error: usage: ") || !strings.Contains(errOut, "result") ||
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
		status, out, errOut := invoke(t, serve(t, server), args...)

		if _, reads := server.counts(); status != 1 || out != "" || reads != 0 ||
			!strings.HasPrefix(errOut, "error: usage: ") || strings.Contains(errOut, "made-up") {
			t.Errorf("%v: status %d, %q", args, status, errOut)
		}
	}
}

// Without a server, result says so.
func TestNoServer(t *testing.T) {
	t.Parallel()

	answering := httptest.NewServer(http.NotFoundHandler())
	answering.Close()

	status, _, errOut := invoke(t, answering.URL, asks(launchID)...)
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
