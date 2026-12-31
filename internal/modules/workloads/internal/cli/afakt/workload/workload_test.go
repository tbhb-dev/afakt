// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/creack/pty"
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/run"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

const (
	testWorkloadID = "workload_0123456789abcdefghjkmnpqrs"
	testInstanceID = "workload_instance_0123456789abcdefghjkmnpqrs"
	testImage      = "example.test/agent@sha256:" +
		"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	marker = "ghp_NOT_A_NAME_SECRET_VALUE"
)

func runWorkload(t *testing.T, serverURL string, args ...string) (int, string) {
	t.Helper()

	var out strings.Builder

	root := new(cobra.Command)
	root.SilenceErrors, root.SilenceUsage = true, true
	root.SetFlagErrorFunc(cli.FlagErrorFunc)

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }
	output := cli.RegisterOutputFlags(root, "AFAKT_NEXT_")

	root.AddCommand(workload.NewCmdWorkload(workload.Options{
		Client: func() (*sdk.Client, error) {
			return sdk.New(sdk.Config{
				Address: serverURL, Socket: "", CheckPeer: nil, Timeout: 0, MaxAnswer: 0,
			})
		},
		Process: process,
		Output:  output,
		// Nothing signals these runs.
		Subscribe: func() (run.Signals, func()) {
			return run.Signals{Interrupts: nil, Gone: nil, TerminateMeansGone: false}, func() {}
		},
	}))
	root.SetArgs(args)
	root.SetOut(&out)
	root.SetErr(&out)

	status := cli.Exit(root.ExecuteContext(t.Context()), &out,
		cli.OutputMode{Format: "", Agent: false})

	return status, out.String()
}

func TestRunUsageErrorsExit125(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ args, want string }{
		{"", "--image is required"},
		{"--unknown", "unknown flag"},
		{"--image example.test/agent:latest", "digest"},
		{"--image " + testImage + " --vcpus 0", "--vcpus"},
		{"--image " + testImage + " --memory 6GBx", "--memory"},
		{"--image " + testImage + " --llm-profile bad", "--llm-profile"},
		{"--image " + testImage + " --github-token " + marker, "--github-token"},
		{"--image " + testImage + " echo hi", "put -- before the command"},
	} {
		args := append([]string{"workload", "run"}, strings.Fields(test.args)...)
		status, out := runWorkload(t, "http://never.invalid", args...)

		if status != 125 || !strings.HasPrefix(out, "error: usage: ") ||
			!strings.Contains(out, test.want) || strings.Contains(out, marker) {
			t.Errorf("%s: exit %d, out %q", test.args, status, out)
		}
	}
}

func terminalServer(t *testing.T, text string) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(
		http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
			switch {
			case req.Method == http.MethodPost && req.URL.Path == "/api/v1/workloads":
				writer.Header().Set("Content-Type", "application/json")
				writer.WriteHeader(http.StatusCreated)
				_, _ = io.WriteString(writer, `{"id":"`+testWorkloadID+`","firstInstanceID":"`+
					testInstanceID+`","state":"Waiting"}`)
			case strings.HasSuffix(req.URL.Path, "/output/Stdout"),
				strings.HasSuffix(req.URL.Path, "/output/Stderr"):
				writer.Header().Set("Content-Type", "application/octet-stream")
				writer.Header().Set("Afakt-Output-End", strconv.Itoa(len(text)))
				writer.Header().Set("Afakt-Output-State", "Complete")

				body := text
				if req.URL.Query().Get("offset") != "0" {
					body = ""
				}

				_, _ = io.WriteString(writer, body)
			default:
				writer.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(writer, `{"id":"`+testInstanceID+`","workloadID":"`+
					testWorkloadID+`","state":"Ended","outcome":"Succeeded","exitCode":0,`+
					`"stdout":"Complete","stderr":"Complete","outputMissing":false}`)
			}
		}),
	)
	t.Cleanup(server.Close)

	return server
}

func executeWithStreams(t *testing.T, serverURL string, stdout, stderr io.Writer, args ...string) {
	t.Helper()

	root := new(cobra.Command)
	root.SilenceErrors, root.SilenceUsage = true, true
	root.SetFlagErrorFunc(cli.FlagErrorFunc)

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }
	output := cli.RegisterOutputFlags(root, "AFAKT_NEXT_")

	root.AddCommand(workload.NewCmdWorkload(workload.Options{
		Client: func() (*sdk.Client, error) {
			return sdk.New(sdk.Config{
				Address: serverURL, Socket: "", CheckPeer: nil, Timeout: 0, MaxAnswer: 0,
			})
		},
		Process: process,
		Output:  output,
		// Nothing signals these runs.
		Subscribe: func() (run.Signals, func()) {
			return run.Signals{Interrupts: nil, Gone: nil, TerminateMeansGone: false}, func() {}
		},
	}))
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)

	err := root.ExecuteContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
}

func TestRunTerminalEscaping(t *testing.T) {
	t.Parallel()

	const (
		hostile = "\x1b]52;c;aGk=\a\x1b[31mred\x1b[0m\n"
		visible = `\x1b]52;c;aGk=\a` + "\x1b[31mred\x1b[0m\r\n"
	)

	terminal, user, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = terminal.Close() })

	got := make(chan string, 1)

	go func() {
		data, _ := io.ReadAll(terminal)
		got <- string(data)
	}()

	file, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}

	server := terminalServer(t, hostile)
	executeWithStreams(
		t, server.URL, file, user, "workload", "run", "--image", testImage, "--", "agent",
	)

	for _, open := range []io.Closer{file, user} {
		err = open.Close()
		if err != nil {
			t.Fatal(err)
		}
	}

	written, err := os.ReadFile(file.Name())
	if err != nil || string(written) != hostile {
		t.Errorf("file got %q, want %q, err %v", written, hostile, err)
	}

	if shown := <-got; shown != visible {
		t.Errorf("terminal got %q, want %q", shown, visible)
	}
}

// afterSleep stands in for a server whose connections break, as after the computer
// slept, while the command runs on and the signs of life still arrive.
type afterSleep struct {
	mu sync.Mutex
	// How many requests for output and for the state still break.
	outputBreaks, stateBreaks int
	attended, stops           int
}

func (s *afterSleep) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	writer.Header().Set("Content-Type", "application/json")

	switch {
	case req.Method == http.MethodPost && req.URL.Path == "/api/v1/workloads":
		writer.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(writer, `{"id":"`+testWorkloadID+`","firstInstanceID":"`+
			testInstanceID+`","state":"Waiting"}`)
	case strings.HasSuffix(req.URL.Path, "/stop"):
		s.stops++

		writeState(writer, "Running")
	case strings.HasSuffix(req.URL.Path, "/output/Stdout"):
		s.stdout(writer, req.URL.Query().Get("offset"))
	case strings.HasSuffix(req.URL.Path, "/output/Stderr"):
		writeOutput(writer, "", 0, "Complete")
	case req.URL.Query().Get("attend") == "true":
		s.attended++

		writeState(writer, "Running")
	case s.stateBreaks > 0:
		s.stateBreaks--

		panic(http.ErrAbortHandler)
	default:
		writeState(writer, "Ended")
	}
}

// stdout gives the first line, and the second one only after the breaks, which
// start once the run has given a sign of life.
func (s *afterSleep) stdout(writer http.ResponseWriter, offset string) {
	const first, second = "before\n", "after\n"

	switch {
	case offset == "0":
		writeOutput(writer, first, len(first), "Open")
	case offset != strconv.Itoa(len(first)):
		writeOutput(writer, "", len(first)+len(second), "Complete")
	case s.attended == 0:
		writeOutput(writer, "", len(first), "Open")
	case s.outputBreaks > 0:
		s.outputBreaks--

		panic(http.ErrAbortHandler)
	default:
		writeOutput(writer, second, len(first)+len(second), "Complete")
	}
}

func writeOutput(writer http.ResponseWriter, body string, end int, state string) {
	writer.Header().Set("Content-Type", "application/octet-stream")
	writer.Header().Set("Afakt-Output-End", strconv.Itoa(end))
	writer.Header().Set("Afakt-Output-State", state)
	_, _ = io.WriteString(writer, body)
}

func writeState(writer http.ResponseWriter, state string) {
	ended := ""
	if state == "Ended" {
		ended = `,"outcome":"Succeeded","exitCode":0`
	}

	_, _ = io.WriteString(writer, `{"id":"`+testInstanceID+`","workloadID":"`+testWorkloadID+
		`","state":"`+state+`"`+ended+`,"stdout":"Complete","stderr":"Complete",`+
		`"outputMissing":false}`)
}

// Requests for the output and the state that break don't end a run: it asks again
// from where it stopped, so every byte shows once, and it stops nothing.
func TestRunGoesOnAfterBrokenRequests(t *testing.T) {
	t.Parallel()

	// The client itself sends a read twice, so this is several tries of each.
	const breaks = 6

	stand := &afterSleep{
		mu: sync.Mutex{}, outputBreaks: breaks, stateBreaks: breaks, attended: 0, stops: 0,
	}
	server := httptest.NewServer(stand)
	t.Cleanup(server.Close)

	status, out := runWorkload(
		t,
		server.URL,
		"workload",
		"run",
		"--image",
		testImage,
		"--",
		"agent",
	)

	stand.mu.Lock()
	defer stand.mu.Unlock()

	if status != 0 || out != "before\nafter\n" || stand.stops != 0 || stand.attended == 0 ||
		stand.outputBreaks != 0 || stand.stateBreaks != 0 {
		t.Errorf("exit %d, output %q, %d stops, %d signs of life, %d and %d breaks left",
			status, out, stand.stops, stand.attended, stand.outputBreaks, stand.stateBreaks)
	}
}
