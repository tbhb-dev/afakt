// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"cmp"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders/folderstest"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

const (
	variable = "AFAKT_TEST_WORKER_FOLDER"
	address  = "https://worker-api.example.com:8443"
	domain   = "prod.example.com"
	planted  = "not-a-real-join-token"
	noun     = "worker"
	joining  = "join"
	leaving  = "leave"
	asJSON   = "--json"
	ahead    = "--yes"
	asPlain  = "--plain"
	byFormat = "--format"
	release  = "dev"
	// The codes of the failures at the question. An interrupt has no code of its own.
	refused     = "not-confirmed"
	interrupted = "interrupted"
	// The marks that the prompt has the terminal put around a paste.
	marksOn  = "\x1b[?2004h"
	question = marksOn + "Join it? [y/N] "
	limit    = 30 * time.Second
)

var errNoTerminal = errors.New("no terminal")

func pasted(t *testing.T) string {
	t.Helper()

	text, err := workloads.JoinString{
		Address: address, TrustDomain: domain,
		TrustBundle: jsontext.Value(`{"keys":[{"kty":"EC"}]}`),
		JoinToken:   workloads.NewCredentialToken(planted),
	}.Encode()
	if err != nil {
		t.Fatal(err)
	}

	return text
}

// standIn answers for a worker on its socket, and notes every request.
type standIn struct {
	folder string
	// leaveStatus answers a leave instead of 204, if it isn't 0, with an empty object.
	leaveStatus int
	// joins, if it isn't nil, closes once a join arrives, which then gets no answer.
	joins chan struct{}

	mu       sync.Mutex
	requests []string // Each as "METHOD path body".
}

func (s *standIn) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	body, _ := io.ReadAll(request.Body)

	s.mu.Lock()
	s.requests = append(s.requests,
		strings.TrimSpace(request.Method+" "+request.URL.Path+" "+string(body)))
	s.mu.Unlock()

	server := `{"address":"` + address + `","trustDomain":"` + domain + `"}`

	writer.Header().Set("Content-Type", "application/json")

	switch request.URL.Path {
	case "/api/v1/admin/server":
		_, _ = io.WriteString(writer, `{"server":`+server+`}`)
	case "/api/v1/admin/join":
		if s.joins != nil {
			close(s.joins)
			<-request.Context().Done() // The command went away.

			return
		}

		_, _ = io.WriteString(writer, server)
	default:
		writer.WriteHeader(cmp.Or(s.leaveStatus, http.StatusNoContent))

		if s.leaveStatus != 0 {
			_, _ = io.WriteString(writer, "{}")
		}
	}
}

func (s *standIn) got() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]string(nil), s.requests...)
}

// shortFolder is a folder whose path is short enough for a socket, also on macOS.
func shortFolder(t *testing.T) string {
	t.Helper()

	folder, err := folderstest.Absolute()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	return folder
}

func start(t *testing.T) *standIn {
	t.Helper()

	stand := new(standIn)
	stand.folder = shortFolder(t)

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix",
		filepath.Join(stand.folder, workloads.WorkerSocket))
	if err != nil {
		t.Fatal(err)
	}

	server := httptest.NewUnstartedServer(stand)
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)

	return stand
}

// client is what the program passes to the commands, with check for the other end.
func client(check func(*net.UnixConn) error) func(string) (*sdk.Client, error) {
	return func(folder string) (*sdk.Client, error) {
		return sdk.New(sdk.Config{
			Address: "", Socket: filepath.Join(folder, workloads.WorkerSocket), CheckPeer: check,
			Timeout: 0, MaxAnswer: 0,
		})
	}
}

func trusted(*net.UnixConn) error { return nil }

// command is the program's worker commands, as somebody types them.
func command(
	process cli.Process, check func(*net.UnixConn) error,
	terminal func() (*os.File, *os.File, error),
) *cobra.Command {
	root := new(cobra.Command)
	root.Use, root.SilenceErrors, root.SilenceUsage = "afakt", true, true
	root.SetArgs(process.Args)
	root.SetOut(process.Stdout)
	root.SetErr(process.Stderr)
	output := cli.RegisterOutputFlags(root, "AFAKT_TEST_")
	root.AddCommand(worker.NewCmdWorker(worker.Options{
		Client: nil, Process: process, Output: output, Worker: client(check),
		FolderVariable: variable, Terminal: terminal, ServerFlags: nil,
	}))

	return root
}

// person sits at a terminal of their own.
type person struct {
	keyboard, terminal *os.File

	mu     sync.Mutex
	screen strings.Builder
	read   chan struct{} // Closed once the screen ends.
}

func sit(t *testing.T) *person {
	t.Helper()

	keyboard, terminal, err := pty.Open()
	if errors.Is(err, pty.ErrUnsupported) {
		t.Skip("this system has no pseudo-terminal")
	}

	if err != nil {
		t.Fatal(err)
	}

	seat := new(person)
	seat.keyboard, seat.terminal, seat.read = keyboard, terminal, make(chan struct{})

	go func() {
		defer close(seat.read)

		buf := make([]byte, 1000)

		for {
			count, err := keyboard.Read(buf)

			seat.mu.Lock()
			seat.screen.Write(buf[:count])
			seat.mu.Unlock()

			if err != nil {
				return
			}
		}
	}()

	// On macOS, closing the keyboard first would wait for its pending read.
	t.Cleanup(func() {
		_ = terminal.Close()
		_ = keyboard.Close()

		<-seat.read
	})

	return seat
}

func (p *person) sees() string {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.screen.String()
}

func (p *person) waitFor(t *testing.T, text string) {
	t.Helper()

	for deadline := time.Now().Add(limit); !strings.Contains(p.sees(), text); {
		if time.Now().After(deadline) {
			t.Fatalf("%q never showed. The screen has %q", text, p.sees())
		}

		time.Sleep(time.Millisecond)
	}
}

func (p *person) types(t *testing.T, keys string) {
	t.Helper()

	_, err := p.keyboard.WriteString(keys)
	if err != nil {
		t.Fatal(err)
	}
}

// open gives the command a terminal of the person's own to open, which it closes.
func (p *person) open() (*os.File, *os.File, error) {
	file, err := os.OpenFile(p.terminal.Name(), os.O_RDWR, 0)

	return file, file, err
}

// ran is one run of a command.
type ran struct {
	out, stderr strings.Builder
	done        chan error
	interrupt   context.CancelFunc
}

func run(
	t *testing.T, stand *standIn, env map[string]string, stdin string,
	terminal func() (*os.File, *os.File, error), args ...string,
) *ran {
	t.Helper()

	result := new(ran)
	result.done = make(chan error, 1)
	process := cli.Process{
		Args: args, Stdin: strings.NewReader(stdin), Stdout: &result.out, Stderr: &result.stderr,
		LookupEnv: func(name string) (string, bool) {
			if name == variable {
				return stand.folder, true
			}

			value, set := env[name]

			return value, set
		},
		Version: release,
	}

	cmd := command(process, trusted, terminal)
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	result.interrupt = cancel

	go func() {
		defer cancel()

		result.done <- cmd.ExecuteContext(ctx)
	}()

	return result
}

// answered is one answer at the question, and the code of the failure that it gets.
type answered struct {
	early, keys, code string
}

// A person at a terminal sees the server, and only a y sends the worker the string.
func TestQuestionAtTheTerminal(t *testing.T) {
	t.Parallel()

	const paste, pasteEnd = "\x1b[200~", "\x1b[201~"

	for name, test := range map[string]answered{
		"yes":                {"", "y", ""},
		"capital yes":        {"", "Y", ""},
		"no":                 {"", "n", refused},
		"an empty answer":    {"", "\r", refused},
		"another key":        {"", "x", refused},
		"a word with a y":    {"", "why\r", refused},
		"a pasted yes":       {"", paste + "y\r" + pasteEnd + "n", refused},
		"a yes typed before": {"y\r", "n", refused},
		"Ctrl+C":             {"", "\x03", interrupted},
		"Ctrl+D":             {"", "\x04", interrupted},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			answers(t, test)
		})
	}
}

// answers runs a join at a terminal where somebody types what test says.
func answers(t *testing.T, test answered) {
	t.Helper()

	stand, someone, text := start(t), sit(t), pasted(t)

	if test.early != "" {
		someone.types(t, test.early)
		someone.waitFor(t, "y\r\n") // The terminal has it.
	}

	command := run(t, stand, nil, text+"\n", someone.open, noun, joining, "-", "--name", "studio")
	someone.waitFor(t, question)
	someone.types(t, test.keys)

	err := <-command.done
	code, _ := cli.ErrorCode(err)

	if cli.Interrupted(err) {
		code = interrupted
	}

	if code != test.code {
		t.Fatalf("got %q: %v", code, err)
	}

	screen := strings.ReplaceAll(someone.sees(), "\r\n", "\n")
	want := "Server:        " + address + "\nTrust domain:  " + domain + "\n\n" +
		"This server can then run virtual machines on this computer and use its network.\n" +
		question

	if !strings.Contains(screen, want) || strings.Contains(someone.sees(), text[:40]) {
		t.Errorf("the screen has %q", someone.sees())
	}

	sent(t, stand, command, test.code, text)
}

// sent fails unless the worker got the string after a yes, and nothing without one.
func sent(t *testing.T, stand *standIn, command *ran, code, text string) {
	t.Helper()

	requests := stand.got()
	if code != "" {
		if requests != nil {
			t.Fatalf("without a yes, the worker got %q", requests)
		}

		return
	}

	want := `POST /api/v1/admin/join {"joinString":"` + text + `","name":"studio"}`
	if len(requests) != 1 || requests[0] != want {
		t.Errorf("the worker got %q", requests)
	}

	if got := command.out.String(); got != "Joined "+domain+" as studio.\n" {
		t.Errorf("said %q", got)
	}
}

// unasked is a run where no person can answer.
type unasked struct {
	env      map[string]string
	terminal func() (*os.File, *os.File, error)
	args     []string
}

// Without a person at a terminal and without --yes, the worker gets no request.
func TestNobodyToAsk(t *testing.T) {
	t.Parallel()

	none := func() (*os.File, *os.File, error) { return nil, nil, errNoTerminal }
	unwanted := func() (*os.File, *os.File, error) {
		t.Error("opened the terminal")

		return none()
	}

	for name, test := range map[string]unasked{
		"no terminal": {nil, none, nil},
		"an agent":    {map[string]string{"AI_AGENT": "1"}, unwanted, nil},
		"an agent's format": {
			map[string]string{"CLAUDECODE": "1", "AFAKT_TEST_OUTPUT": "human"}, unwanted, nil,
		},
		"CI":              {map[string]string{"CI": "true"}, unwanted, nil},
		asJSON:            {nil, unwanted, []string{asJSON}},
		asPlain:           {nil, unwanted, []string{asPlain}},
		"--format plain":  {nil, unwanted, []string{byFormat, "plain"}},
		"plain by a name": {map[string]string{"AFAKT_TEST_OUTPUT": "plain"}, unwanted, nil},
	} {
		for _, verb := range []string{joining, leaving} {
			t.Run(name+" "+verb, func(t *testing.T) {
				t.Parallel()

				nobodyAnswers(t, test, verb)
			})
		}
	}
}

// nobodyAnswers fails unless the command with verb refuses the run that test says.
func nobodyAnswers(t *testing.T, test unasked, verb string) {
	t.Helper()

	stand := start(t)
	args := []string{noun, verb}

	if verb == joining {
		args = append(args, "-")
	}

	command := run(t, stand, test.env, pasted(t), test.terminal, append(args, test.args...)...)

	err := <-command.done
	if code, _ := cli.ErrorCode(err); code != "interactive-required" {
		t.Fatalf("got %v", err)
	}

	// leave reads which server there is, to name it.
	for _, request := range stand.got() {
		if request != "GET /api/v1/admin/server" {
			t.Errorf("the worker got %q", request)
		}
	}

	if verb == joining && stand.got() != nil {
		t.Errorf("the worker got %q", stand.got())
	}
}

// With --json, a failure of either command is a JSON object on standard error.
func TestErrorsAsJSON(t *testing.T) {
	t.Parallel()

	none := func() (*os.File, *os.File, error) { return nil, nil, errNoTerminal }

	for verb, args := range map[string][]string{
		joining: {noun, joining, "-", asJSON},
		leaving: {noun, leaving, asJSON},
	} {
		t.Run(verb, func(t *testing.T) {
			t.Parallel()

			command := run(t, start(t), nil, pasted(t), none, args...)

			status, problem := diagnosed(t, command, <-command.done)
			if status != 1 || problem.Code != "interactive-required" {
				t.Errorf("got %d, %+v", status, problem)
			}
		})
	}
}

// exited ends the run as the program does, and returns its status with the whole of
// standard error: what the command wrote, and what [cli.Exit] writes after it.
func exited(command *ran, err error) (int, string) {
	// Without the command's say, this would write text.
	status := cli.Exit(err, &command.stderr, cli.OutputMode{Format: "", Agent: false})

	return status, command.stderr.String()
}

// problem is a diagnostic of --json.
type problem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// diagnosed is [exited] for --json, where the whole stream has to be one JSON object.
func diagnosed(t *testing.T, command *ran, err error) (int, problem) {
	t.Helper()

	var found problem

	status, written := exited(command, err)

	unreadable := json.Unmarshal([]byte(written), &found)
	if unreadable != nil {
		t.Fatalf("standard error isn't one JSON object: %v: %q", unreadable, written)
	}

	return status, found
}

// goesOn is what the command says when somebody interrupts it while the worker joins.
const goesOn = "The worker goes on with the join. Run the command again later to see if " +
	"it has joined."

// interruptJoin interrupts a join of args once the worker has the string.
func interruptJoin(t *testing.T, args ...string) (*ran, error) {
	t.Helper()

	stand := start(t)
	stand.joins = make(chan struct{})
	command := run(t, stand, nil, pasted(t), nil,
		append([]string{noun, joining, "-", ahead}, args...)...)

	select {
	case <-stand.joins:
	case err := <-command.done:
		t.Fatalf("ended before the worker got the string: %v", err)
	}

	command.interrupt()

	return command, <-command.done
}

// An interrupt while the worker joins is one diagnostic, which says that the worker goes
// on.
func TestInterruptedJoin(t *testing.T) {
	t.Parallel()

	t.Run(asJSON, func(t *testing.T) {
		t.Parallel()

		command, err := interruptJoin(t, asJSON)

		status, found := diagnosed(t, command, err)
		if status != 2 || found != (problem{Code: interrupted, Message: goesOn}) {
			t.Errorf("got %d, %+v", status, found)
		}
	})

	t.Run("for a person", func(t *testing.T) {
		t.Parallel()

		command, err := interruptJoin(t)

		status, written := exited(command, err)
		if status != 2 || written != "error: interrupted: "+goesOn+"\n" {
			t.Errorf("got %d, %q", status, written)
		}
	})
}

// The question comes at the terminal while standard output goes to a file, as in
// afakt worker join - > joined.txt, also for somebody who asks for the human format.
func TestQuestionWithOutputInAFile(t *testing.T) {
	t.Parallel()

	for name, flags := range map[string][]string{
		"no format":      nil,
		"--format human": {byFormat, "human"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			joinsIntoAFile(t, flags)
		})
	}
}

// joinsIntoAFile says yes to a join with flags, whose standard output is a file.
func joinsIntoAFile(t *testing.T, flags []string) {
	t.Helper()

	stand, someone := start(t), sit(t)

	file, err := os.Create(filepath.Join(t.TempDir(), "joined.txt"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = file.Close() })

	var stderr strings.Builder

	process := cli.Process{
		Args:  append([]string{noun, joining, "-", "--name", "studio"}, flags...),
		Stdin: strings.NewReader(pasted(t)), Stdout: file, Stderr: &stderr, Version: release,
		LookupEnv: func(name string) (string, bool) {
			if name == variable {
				return stand.folder, true
			}

			return "", false
		},
	}
	cmd := command(process, trusted, someone.open)
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	done := make(chan error, 1)

	go func() {
		defer cancel()

		done <- cmd.ExecuteContext(ctx)
	}()

	someone.waitFor(t, question)
	someone.types(t, "y")

	err = <-done
	if err != nil {
		t.Fatal(err)
	}

	written, err := os.ReadFile(file.Name())
	if err != nil || string(written) != "Joined "+domain+" as studio.\n" {
		t.Errorf("the file has %q, %v", written, err)
	}
}

// Output flags that can't be are a wrong use, and the worker gets nothing.
func TestWrongOutputFlags(t *testing.T) {
	t.Parallel()

	for name, flags := range map[string][]string{
		"--json --plain":    {asJSON, asPlain},
		"an unknown format": {byFormat, "yaml"},
	} {
		for verb, args := range map[string][]string{
			joining: {noun, joining, "-", ahead},
			leaving: {noun, leaving, ahead},
		} {
			t.Run(name+" "+verb, func(t *testing.T) {
				t.Parallel()

				stand := start(t)
				command := run(t, stand, nil, pasted(t), nil, append(args, flags...)...)
				err := <-command.done

				_, usage := errors.AsType[*cli.FlagError](err)
				if !usage || stand.got() != nil || command.out.String() != "" {
					t.Errorf("got %v, and the worker got %q", err, stand.got())
				}
			})
		}
	}
}

// Only 204 says that the worker forgot its server.
func TestLeaveOtherAnswer(t *testing.T) {
	t.Parallel()

	for _, status := range []int{http.StatusOK, http.StatusAccepted, http.StatusFound} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()

			stand := start(t)
			stand.leaveStatus = status
			command := run(t, stand, nil, "", nil, noun, leaving, ahead)
			err := <-command.done

			code, _ := cli.ErrorCode(err)
			if code != "worker-answer" || command.out.String() != "" {
				t.Errorf("got %v, and said %q", err, command.out.String())
			}
		})
	}
}

// leave asks at the terminal, also when standard input has something else.
func TestLeaveAtTheTerminal(t *testing.T) {
	t.Parallel()

	stand, someone := start(t), sit(t)
	command := run(t, stand, nil, "y\n", someone.open, noun, leaving, "--new-key")
	someone.waitFor(t, "Leave it? [y/N] ")
	someone.types(t, "y")

	err := <-command.done
	if err != nil {
		t.Fatal(err)
	}

	requests := stand.got()
	if len(requests) != 2 || requests[1] != `POST /api/v1/admin/leave {"newKey":true}` {
		t.Errorf("the worker got %q", requests)
	}
}

// unreached is a socket that nothing may go to.
type unreached struct {
	folder string
	check  func(*net.UnixConn) error
	code   string
}

// Nothing goes to a socket where no worker answers, or where another user does.
func TestSocket(t *testing.T) {
	t.Parallel()

	stand, text := start(t), pasted(t)
	empty := shortFolder(t)
	other := func(*net.UnixConn) error { return os.ErrPermission }

	for name, test := range map[string]unreached{
		"no worker":    {empty, trusted, "no-worker"},
		"another user": {stand.folder, other, "worker-socket-refused"},
		"no folder":    {"", trusted, "worker-folder-required"},
		"relative":     {"here", trusted, "worker-folder-not-absolute"},
	} {
		for _, args := range [][]string{
			{noun, joining, ahead, "--token", text},
			{noun, leaving, ahead},
		} {
			t.Run(name+" "+args[1], func(t *testing.T) {
				t.Parallel()

				reachesNothing(t, test, args, text)
			})
		}
	}

	// The subtests run once this function returns, so look after them.
	t.Cleanup(func() {
		if got := stand.got(); got != nil {
			t.Errorf("the worker got %q", got)
		}
	})
}

// reachesNothing fails unless the command of args fails as test says.
func reachesNothing(t *testing.T, test unreached, args []string, text string) {
	t.Helper()

	var out strings.Builder

	process := cli.Process{
		Args: append(args, "--data-dir", test.folder), Stdin: strings.NewReader(""),
		Stdout: &out, Stderr: &out, Version: release,
		LookupEnv: func(string) (string, bool) { return "", false },
	}

	err := command(process, test.check, nil).ExecuteContext(t.Context())
	if code, _ := cli.ErrorCode(err); code != test.code {
		t.Fatalf("got %v", err)
	}

	if strings.Contains(out.String()+err.Error(), text) {
		t.Errorf("shows the string")
	}

	if test.code == "no-worker" && (!strings.Contains(err.Error(), "afakt worker start") ||
		args[1] == joining && !strings.Contains(err.Error(), "token still works")) {
		t.Errorf("got %v", err)
	}
}
