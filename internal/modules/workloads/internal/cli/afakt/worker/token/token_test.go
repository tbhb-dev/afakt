// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package token_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker"
	"go.tbhb.dev/afakt/internal/platform/cli"
	clitest "go.tbhb.dev/afakt/internal/platform/testutil/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

const (
	// signed stands for the join token inside the string.
	signed = "head.the-join-token-which-is-much-longer-than-the-id-of-a-worker-token.signature"

	unusedID = "01981f0e-0000-7000-8000-000000000001"
	usedID   = "01981f0e-0000-7000-8000-000000000002"
	workerID = "worker_01jzzzzzzzzzzzzzzzzzzzzzzz"

	collection = "/api/v1/worker-tokens"
	plain      = "--plain"
	asJSON     = "--json"
	create     = "create"
	list       = "list"
	remove     = "delete"
	dryRun     = "--dry-run"
	workerWord = "worker"
	tokenWord  = "token"

	refusal = `{"code":"WorkerAPIOriginNotSet","detail":"set server.worker_api_origin","status":409}`
	usedUp  = `{"code":"WorkerTokenUsed","detail":"a worker has joined with this token","status":409}`
	missing = `{"code":"NotFound","detail":"no worker token has this ID","status":404}`
)

// pasted is a string as long as a real one, with each character that one can have.
func pasted() string {
	return "afakt_wt_" + base64.RawURLEncoding.EncodeToString(
		[]byte(`{"joinToken":"`+signed+`"}`),
	) +
		strings.Repeat(
			"AZaz09-_",
			180,
		)
}

// tokenLine is a command line of "afakt worker token".
func tokenLine(args ...string) []string {
	return append([]string{workerWord, tokenWord}, args...)
}

// execute runs one command line as the program does. It gets the built program,
// because building one takes no context.
func execute(
	ctx context.Context, t *testing.T, root tree, args []string,
) (int, string, string) {
	t.Helper()

	var stdout, stderr strings.Builder

	root.command.SetArgs(args)
	root.command.SetOut(&stdout)
	root.command.SetErr(&stderr)

	ran, err := root.command.ExecuteContextC(ctx)

	var mode cli.OutputMode

	if err != nil && ran != nil {
		mode = root.output.UsageMode(ran, err, args, root.process.Getenv)
	}

	return cli.Exit(err, &stderr, mode), stdout.String(), stderr.String()
}

type tree struct {
	command *cobra.Command
	output  *cli.OutputFlags
	process cli.Process
}

// at is the program that a person runs for the server at address, without flags that
// name the server.
func at(t *testing.T, address string) tree {
	t.Helper()

	return given(t, address, "")
}

// given is the program of a person who gave serverFlags to name the server.
func given(t *testing.T, address, serverFlags string) tree {
	t.Helper()

	var process cli.Process

	process.Program = filepath.Join("usr", "bin", "afakt")
	process.LookupEnv = func(string) (string, bool) { return "", false }

	return newRoot(t, address, process, serverFlags)
}

func newRoot(t *testing.T, address string, process cli.Process, serverFlags string) tree {
	t.Helper()

	root := new(cobra.Command)
	root.Use, root.Short = "afakt", "Run agents in workloads"
	root.SilenceErrors, root.SilenceUsage = true, true
	root.SetFlagErrorFunc(cli.FlagErrorFunc)
	output := cli.RegisterOutputFlags(root, "AFAKT_NEXT_")

	root.AddCommand(worker.NewCmdWorker(worker.Options{
		Client: func() (*sdk.Client, error) {
			var config sdk.Config

			config.Address = address

			return sdk.New(config)
		},
		Process: process, Output: output,
		ServerFlags: func() string { return serverFlags },
		Worker:      nil, FolderVariable: "", Terminal: nil,
	}))

	return tree{command: root, output: output, process: process}
}

func TestCommandNames(t *testing.T) {
	t.Parallel()

	var process cli.Process

	clitest.CheckTree(t, newRoot(t, "", process, "").command)
}

// answer is what the stand-in for the server says to one request.
type answer struct {
	status int
	body   string
}

// stand is a server with these answers, by method. It counts the requests.
type stand struct {
	answers map[string]answer
	asked   map[string]*atomic.Int32
	address string
}

func serve(t *testing.T, answers map[string]answer) *stand {
	t.Helper()

	server := &stand{
		answers: answers, address: "",
		asked: map[string]*atomic.Int32{
			http.MethodPost: new(atomic.Int32), http.MethodGet: new(atomic.Int32),
			http.MethodDelete: new(atomic.Int32),
		},
	}
	listening := httptest.NewServer(http.HandlerFunc(server.handle))
	t.Cleanup(listening.Close)
	server.address = listening.URL

	return server
}

func (s *stand) handle(writer http.ResponseWriter, request *http.Request) {
	s.asked[request.Method].Add(1)

	said := s.answers[request.Method]

	switch said.status {
	case 0: // The answer gets lost.
		hangUp(writer, "")
	case -1: // The answer isn't HTTP, and quotes what a client mustn't repeat.
		hangUp(writer, "HTTP/1.1 "+said.body+"\r\n\r\n")
	default:
		kind := "application/json"
		if said.status >= http.StatusBadRequest {
			kind = "application/problem+json"
		}

		writer.Header().Set("Content-Type", kind)
		writer.WriteHeader(said.status)
		_, _ = io.WriteString(writer, said.body)
	}
}

func hangUp(writer http.ResponseWriter, last string) {
	hijacker, ok := writer.(http.Hijacker)
	if !ok {
		return
	}

	conn, _, err := hijacker.Hijack()
	if err != nil {
		return
	}

	_, _ = io.WriteString(conn, last)
	_ = conn.Close()
}

// made is the answer to a create of a token that lives this long.
func made(token string, life time.Duration) answer {
	created := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

	return answer{status: http.StatusCreated, body: fmt.Sprintf(
		`{"id":%q,"createdAt":%q,"expiresAt":%q,"token":%q}`, unusedID,
		created.Format(time.RFC3339Nano), created.Add(life).Format(time.RFC3339Nano), token,
	)}
}

// records is a list of one unused and one used token. A server must not put the token
// into one, and this one does.
func records() answer {
	now := time.Now().UTC()
	record := func(id string, age time.Duration, more string) string {
		return fmt.Sprintf(`{"id":%q,"createdAt":%q,"expiresAt":%q,"token":%q,"joinToken":%q%s}`,
			id, now.Add(-age).Format(time.RFC3339Nano),
			now.Add(5*time.Minute-age).Format(time.RFC3339Nano), pasted(), signed, more)
	}

	return answer{status: http.StatusOK, body: `{"tokens":[` +
		record(usedID, time.Hour, `,"usedBy":"`+workerID+`"`) + "," +
		record(unusedID, 2*time.Minute, "") + `]}`}
}

func noSecret(t *testing.T, name, text string) {
	t.Helper()

	for _, secret := range []string{pasted(), pasted()[:40], signed, signed[:20]} {
		if strings.Contains(text, secret) {
			t.Errorf("%s: a token shows in %q", name, text)
		}
	}
}

// Point 1: list, delete and each error have no string and no join token, in text and
// in JSON.
func TestOnlyCreateShowsTheString(t *testing.T) {
	t.Parallel()

	quoted := `"` + pasted() + `"`
	noContent := answer{status: http.StatusNoContent, body: ""}

	for _, test := range []struct {
		name    string
		args    []string
		answers map[string]answer
		status  int
	}{
		{"list", []string{list}, map[string]answer{http.MethodGet: records()}, 0},
		{"list cut short", []string{list, "--limit=1"}, map[string]answer{http.MethodGet: records()}, 0},
		{"delete", []string{remove, unusedID}, map[string]answer{http.MethodDelete: noContent}, 0},
		{"delete preview", []string{remove, unusedID, dryRun}, map[string]answer{http.MethodGet: records()}, 0},
		{"delete used", []string{remove, usedID}, map[string]answer{
			http.MethodDelete: {http.StatusConflict, usedUp}, http.MethodGet: records(),
		}, 1},
		{"delete lost", []string{remove, unusedID}, map[string]answer{}, 1},
		{"list unreadable", []string{list}, map[string]answer{
			http.MethodGet: {http.StatusOK, `{"tokens":[{"id":` + quoted},
		}, 1},
		{"list bad time", []string{list}, map[string]answer{http.MethodGet: {
			http.StatusOK, `{"tokens":[{"id":"a","createdAt":` + quoted + `,"expiresAt":""}]}`,
		}}, 1},
		{"create broken JSON", []string{create}, map[string]answer{
			http.MethodPost: {http.StatusCreated, `{"token":` + quoted},
		}, 1},
		{"create wrong type", []string{create}, map[string]answer{
			http.MethodPost: {http.StatusCreated, `{"id":1,"token":` + quoted + `}`},
		}, 1},
		{"create wrong status", []string{create}, map[string]answer{
			http.MethodPost: {http.StatusOK, `{"token":` + quoted + `}`},
		}, 1},
		{"create bad time", []string{create}, map[string]answer{http.MethodPost: {
			http.StatusCreated,
			`{"id":"a","createdAt":` + quoted + `,"expiresAt":` + quoted + `,"token":` + quoted + `}`,
		}}, 1},
		{"create already ended", []string{create}, map[string]answer{http.MethodPost: made(pasted(), 0)}, 1},
		{"create garbled", []string{create}, map[string]answer{http.MethodPost: {-1, pasted()}}, 1},
		{"create refused", []string{create}, map[string]answer{
			http.MethodPost: {http.StatusConflict, refusal},
		}, 1},
	} {
		for _, format := range []string{plain, asJSON} {
			t.Run(test.name+" "+format, func(t *testing.T) {
				t.Parallel()

				server := serve(t, test.answers)
				status, stdout, stderr := execute(t.Context(), t, at(t, server.address),
					tokenLine(append(slices.Clone(test.args), format)...))

				if status != test.status || (status != 0 && stdout != "") {
					t.Errorf("exit %d, stdout %q, stderr %q", status, stdout, stderr)
				}

				noSecret(t, test.name, stdout+stderr)
			})
		}
	}
}

// Point 1: a person can paste the string or the join token where an argument or a
// flag's value goes. No error repeats it, and it goes to no server, which would log the
// path.
func TestPastedInTheWrongPlace(t *testing.T) {
	t.Parallel()

	for name, args := range map[string][]string{
		"create":              {create, pasted()},
		"list":                {list, signed},
		"delete":              {remove, pasted()},
		"delete join token":   {remove, signed},
		"delete two":          {remove, pasted(), signed},
		"delete with a flag":  {remove, pasted(), dryRun},
		"group":               {pasted()},
		"wrong number":        {list, "--limit", signed},
		"wrong number in one": {list, "--limit=" + pasted()},
		"wrong boolean":       {remove, unusedID, dryRun + "=" + signed},
	} {
		for _, format := range []string{plain, asJSON} {
			server := serve(t, nil)
			status, stdout, stderr := execute(t.Context(), t, at(t, server.address),
				tokenLine(append(slices.Clone(args), format)...))

			if status != 1 || stdout != "" || !strings.Contains(stderr, "usage") {
				t.Errorf(
					"%s %s: exit %d, stdout %q, stderr %q",
					name,
					format,
					status,
					stdout,
					stderr,
				)
			}

			noSecret(t, name, stderr)

			for method, count := range server.asked {
				if count.Load() != 0 {
					t.Errorf("%s: the command sent a %s", name, method)
				}
			}
		}
	}
}

const (
	// ago ends a time in the past.
	ago = "ago"
	// pwsh is PowerShell 7.
	pwsh = "pwsh"
)

// shell is one that a person can paste into. It reads the line from its standard
// input.
func shell(ctx context.Context, name string) *exec.Cmd {
	switch name {
	case "sh":
		return exec.CommandContext(ctx, "sh")
	case "bash":
		return exec.CommandContext(ctx, "bash")
	case "zsh":
		return exec.CommandContext(ctx, "zsh")
	case pwsh:
		return exec.CommandContext(ctx, pwsh, "-NoProfile", "-NonInteractive", "-Command", "-")
	default: // Windows PowerShell, which isn't on the PATH of a test.
		return exec.CommandContext(ctx,
			`C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`,
			"-NoProfile", "-NonInteractive", "-Command", "-")
	}
}

// paste runs a line in a shell and returns what it wrote, without the line's end.
func paste(t *testing.T, name, line string) (string, error) {
	t.Helper()

	command := shell(t.Context(), name)
	command.Stdin = strings.NewReader(line + "\n")
	command.Env = append(command.Environ(), "HOME="+t.TempDir(), "TERM=dumb")

	out, err := command.Output()

	return strings.TrimSuffix(strings.TrimSuffix(string(out), "\n"), "\r"), err
}

// usable says whether this computer has the shell. A POSIX shell that can't echo a
// word, such as Windows' bash without a distribution, doesn't count. PowerShell has
// to work wherever it is.
func usable(t *testing.T, name string) bool {
	t.Helper()

	if shell(t.Context(), name).Err != nil {
		return false
	}

	if strings.HasSuffix(name, "sh") && name != pwsh {
		got, err := paste(t, name, "echo word")

		return err == nil && got == "word"
	}

	return true
}

// Point 2: the printed command works after pasting. The text is that of RFC 0023.
func TestPastedCommand(t *testing.T) {
	t.Parallel()

	server := serve(t, map[string]answer{http.MethodPost: made(pasted(), 5*time.Minute)})

	status, stdout, stderr := execute(
		t.Context(), t, at(t, server.address), tokenLine(create, "--format=human"),
	)

	want := "Run this on the worker's computer within 5 minutes. It works once.\n" +
		"Replace FOLDER with the folder that the worker there runs with; " +
		"the worker has to be running already.\n\n" +
		"  echo " + pasted() + " | afakt worker join - --data-dir FOLDER\n"
	if status != 0 || stdout != want || stderr != "" {
		t.Errorf("exit %d, stdout %q, stderr %q", status, stdout, stderr)
	}

	_, line, _ := strings.Cut(stdout, "\n  ")
	echo, _, found := strings.Cut(line, " | ")

	if !found {
		t.Fatalf("no command in %q", stdout)
	}

	pasteInto(t, echo)
}

// pasteInto gives the line to each shell, which has to write the string back.
func pasteInto(t *testing.T, echo string) {
	t.Helper()

	ran := 0

	for _, name := range []string{"sh", "bash", "zsh", pwsh, "powershell"} {
		if !usable(t, name) {
			t.Logf("this computer has no %s", name)

			continue
		}

		ran++

		got, err := paste(t, name, echo)
		if err != nil || got != pasted() {
			t.Errorf("%s: %v, got %q", name, err, got)
		}

		t.Logf("%s read the string back", name)
	}

	if ran == 0 {
		t.Error("no shell ran the line")
	}
}

// Point 2: a string that a shell would change or obey never gets into the command.
func TestStringThatNoShellReads(t *testing.T) {
	t.Parallel()

	for _, token := range []string{
		"", "afakt_wt_", "other_abc", pasted() + " x", pasted() + ";id", pasted() + "$HOME",
		pasted() + "'", pasted() + "\n", pasted() + "`id`",
	} {
		for _, format := range []string{plain, asJSON} {
			server := serve(t, map[string]answer{http.MethodPost: made(token, time.Minute)})
			status, stdout, stderr := execute(
				t.Context(), t, at(t, server.address), tokenLine(create, format),
			)

			if status != 1 || stdout != "" || !strings.Contains(stderr, "a token may exist") {
				t.Errorf("%q: exit %d, stdout %q, stderr %q", token, status, stdout, stderr)
			}
		}
	}
}

const (
	mayExist = "a token may exist"
	ends     = "ends by itself"
	lookup   = "afakt worker token list"
)

// Point 3: after a lost answer, create doesn't try again. It says that a token may
// exist, and that it ends by itself.
func TestCreateRunsOnce(t *testing.T) {
	t.Parallel()

	for name, said := range map[string]answer{
		"lost":        {0, ""},
		"cut short":   {http.StatusCreated, `{"id":`},
		"no token":    {http.StatusOK, `{}`},
		"not HTTP":    {-1, "nonsense"},
		"not a date":  {http.StatusCreated, `{"createdAt":"never"}`},
		"not a token": {http.StatusCreated, `null`},
	} {
		for _, format := range []string{plain, asJSON} {
			server := serve(t, map[string]answer{http.MethodPost: said})
			status, stdout, stderr := execute(
				t.Context(), t, at(t, server.address), tokenLine(create, format),
			)

			if status != 1 || stdout != "" || !strings.Contains(stderr, mayExist) ||
				!strings.Contains(stderr, ends) || !strings.Contains(stderr, lookup) {
				t.Errorf(
					"%s %s: exit %d, stdout %q, stderr %q",
					name,
					format,
					status,
					stdout,
					stderr,
				)
			}

			if count := server.asked[http.MethodPost].Load(); count != 1 {
				t.Errorf("%s: %d requests", name, count)
			}
		}
	}
}

// Point 3: an interrupt while the answer is on its way says the same.
func TestCreateInterrupted(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var asked atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		cancel()
		<-r.Context().Done()
	}))
	defer server.Close()

	status, stdout, stderr := execute(ctx, t, at(t, server.URL), tokenLine(create, asJSON))

	var got map[string]any

	err := json.Unmarshal([]byte(stderr), &got)
	if err != nil || status != 2 || stdout != "" || asked.Load() != 1 ||
		got["code"] != "interrupted" || got["hint"] != lookup {
		t.Fatalf("exit %d, %d requests, stderr %q, %v", status, asked.Load(), stderr, err)
	}

	if message, _ := got["message"].(string); !strings.Contains(message, mayExist) ||
		!strings.Contains(message, ends) {
		t.Errorf("message %q", message)
	}
}

// The time that the text gives comes from the answer.
func TestCreate(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		life time.Duration
		want string
	}{
		{time.Minute, "within 1 minute."},
		{12 * time.Minute, "within 12 minutes."},
		{5*time.Minute - time.Microsecond, "within 5 minutes."},
		{90 * time.Second, "within 1 minute."},
		{45 * time.Second, "within 45 seconds."},
	} {
		life, want := test.life, test.want
		server := serve(t, map[string]answer{http.MethodPost: made(pasted(), life)})

		status, stdout, _ := execute(
			t.Context(), t, at(t, server.address), tokenLine(create, "--format=human"),
		)
		if status != 0 || !strings.Contains(stdout, want) {
			t.Errorf("%v: exit %d, %q", life, status, stdout)
		}
	}

	server := serve(t, map[string]answer{http.MethodPost: made(pasted(), 5*time.Minute)})
	status, stdout, stderr := execute(
		t.Context(), t, at(t, server.address), tokenLine(create, "--format=json"),
	)
	want := `{"expiresAt":"2027-01-01T12:05:00Z","id":"` + unusedID + `","schema_version":"v1",` +
		`"token":"` + pasted() + `"}` + "\n"

	if status != 0 || stdout != want || stderr != "" {
		t.Errorf("exit %d, %q, %q", status, stdout, stderr)
	}
}

// The server's refusal names the setting, and the command shows it.
func TestCreateRefused(t *testing.T) {
	t.Parallel()

	server := serve(t, map[string]answer{http.MethodPost: {http.StatusConflict, refusal}})
	status, _, stderr := execute(t.Context(), t, at(t, server.address), tokenLine(create, plain))

	if status != 1 || stderr != "error: worker-api-origin-not-set: set server.worker_api_origin\n" {
		t.Errorf("exit %d, %q", status, stderr)
	}
}

func TestList(t *testing.T) {
	t.Parallel()

	server := serve(t, map[string]answer{http.MethodGet: records()})

	status, stdout, stderr := execute(t.Context(), t, at(t, server.address), tokenLine(list, plain))

	got := make([][]string, 0, 3)
	for line := range strings.Lines(stdout) {
		got = append(got, strings.Fields(line))
	}

	want := [][]string{
		{"ID", "CREATED", "ENDS", "USED", "BY"},
		{unusedID, "2m", ago, "in", "2m", "-"},
		{usedID, "1h", ago, "55m", ago, workerID},
	}
	if status != 0 || stderr != "" || !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("exit %d, %q, %q", status, stdout, stderr)
	}

	_, stdout, stderr = execute(
		t.Context(), t, at(t, server.address), tokenLine(list, plain, "--limit=1"),
	)
	if strings.Contains(stdout, usedID) ||
		stderr != "Showing 1 of 2 worker tokens. Use --limit 2 to show all.\n" {
		t.Errorf("%q, %q", stdout, stderr)
	}

	_, stdout, _ = execute(t.Context(), t, at(t, server.address), tokenLine(list, asJSON))
	for _, part := range []string{
		`"schema_version":"v1"`, `"total":2`, `"createdAt":`, `"expiresAt":`,
		`"usedBy":"` + workerID + `"`,
	} {
		if !strings.Contains(stdout, part) {
			t.Errorf("no %s in %q", part, stdout)
		}
	}
}

func TestListNothing(t *testing.T) {
	t.Parallel()

	server := serve(t, map[string]answer{http.MethodGet: {http.StatusOK, `{"tokens":[]}`}})

	status, stdout, stderr := execute(t.Context(), t, at(t, server.address), tokenLine(list, plain))
	if status != 0 || stdout != "" || stderr != "No worker tokens.\n" {
		t.Errorf("exit %d, %q, %q", status, stdout, stderr)
	}

	_, stdout, _ = execute(t.Context(), t, at(t, server.address), tokenLine(list, asJSON))
	if stdout != `{"schema_version":"v1","tokens":[],"total":0}`+"\n" {
		t.Errorf("%q", stdout)
	}

	status, _, stderr = execute(t.Context(), t, at(t, server.address), tokenLine(list, "--limit=0"))
	if status != 1 || !strings.Contains(stderr, "--limit must be at least 1") {
		t.Errorf("exit %d, %q", status, stderr)
	}
}

// A preview deletes nothing, and ends as the real run does.
func TestDelete(t *testing.T) {
	t.Parallel()

	const removeWorker = "afakt worker remove " + workerID

	for _, test := range []struct {
		name, id     string
		real         answer
		status       int
		stdout, note string
	}{
		{"unused", unusedID, answer{http.StatusNoContent, ""}, 0, "worker token " + unusedID, ""},
		{
			"used", usedID,
			answer{http.StatusConflict, usedUp},
			1, "",
			"error: worker-token-used: the worker " + workerID + " has joined with this token, " +
				"so this command deleted nothing. To end that worker, run: " + removeWorker + "\n",
		},
		{
			"unknown", "unknown",
			answer{http.StatusNotFound, missing},
			1, "",
			"error: not-found: no worker token has this ID\n",
		},
	} {
		for verb, args := range map[string][]string{
			"Deleted": {remove, test.id, plain}, "Would delete": {remove, test.id, plain, dryRun},
		} {
			server := serve(t, map[string]answer{
				http.MethodDelete: test.real, http.MethodGet: records(),
			})
			status, stdout, stderr := execute(
				t.Context(), t, at(t, server.address), tokenLine(args...),
			)

			want := ""
			if test.stdout != "" {
				want = verb + " " + test.stdout + ".\n"
			}

			if status != test.status || stdout != want || stderr != test.note {
				t.Errorf("%s %s: exit %d, %q, %q", test.name, verb, status, stdout, stderr)
			}

			if slices.Contains(args, dryRun) && server.asked[http.MethodDelete].Load() != 0 {
				t.Errorf("%s: the preview deleted", test.name)
			}
		}
	}
}

// Without the worker's ID, the server's own words stay.
func TestDeleteUsedWithoutItsRecord(t *testing.T) {
	t.Parallel()

	server := serve(t, map[string]answer{
		http.MethodDelete: {http.StatusConflict, usedUp},
		http.MethodGet:    {http.StatusOK, `{"tokens":[]}`},
	})

	status, _, stderr := execute(
		t.Context(), t, at(t, server.address), tokenLine(remove, usedID, plain),
	)
	if status != 1 || stderr != "error: worker-token-used: a worker has joined with this token\n" {
		t.Errorf("exit %d, %q", status, stderr)
	}
}

// A misspelled command ends with status 1, and the error names the commands there are.
// Without a command, a group prints its help.
func TestMisspelledCommand(t *testing.T) {
	t.Parallel()

	const (
		ofTokens = `unknown command for "afakt worker token", which has these commands: ` +
			"create, delete, list"
		ofWorkers = `unknown command for "afakt worker", which has these commands: ` +
			"cordon, join, label, list, remove, token, uncordon"
	)

	for line, want := range map[string]string{
		"worker token creat":             ofTokens,
		"worker token delte " + unusedID: ofTokens,
		"worker creat":                   ofWorkers,
		"worker tokne create":            ofWorkers,
		"worker token creat " + plain:    ofTokens,
	} {
		server := serve(t, nil)
		status, stdout, stderr := execute(
			t.Context(), t, at(t, server.address), strings.Fields(line),
		)

		if status != 1 || stdout != "" || stderr != "error: usage: "+want+"\n" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", line, status, stdout, stderr)
		}
	}

	for _, line := range []string{workerWord, workerWord + " " + tokenWord} {
		status, stdout, stderr := execute(t.Context(), t, at(t, ""), strings.Fields(line))
		if status != 0 || !strings.Contains(stdout, "Usage:") || stderr != "" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", line, status, stdout, stderr)
		}
	}
}

// A hint's command runs on this computer, so it has the flags that name the server. The
// line for the worker's computer doesn't.
func TestHintsKeepTheServer(t *testing.T) {
	t.Parallel()

	const (
		serverFlags  = " --socket '/a folder/server.sock'"
		lookupThere  = "afakt" + serverFlags + " worker token list"
		removalThere = "afakt" + serverFlags + " worker remove " + workerID
	)

	usedAnswers := map[string]answer{
		http.MethodDelete: {http.StatusConflict, usedUp}, http.MethodGet: records(),
	}

	for _, test := range []struct {
		args    []string
		answers map[string]answer
		hint    string
	}{
		{[]string{create}, map[string]answer{}, lookupThere},
		{[]string{create}, map[string]answer{http.MethodPost: made("", time.Minute)}, lookupThere},
		{[]string{remove, usedID}, usedAnswers, removalThere},
		{[]string{remove, usedID, dryRun}, usedAnswers, removalThere},
	} {
		server := serve(t, test.answers)
		status, _, stderr := execute(t.Context(), t, given(t, server.address, serverFlags),
			tokenLine(append([]string{asJSON}, test.args...)...))

		var got map[string]any

		err := json.Unmarshal([]byte(stderr), &got)
		message, _ := got["message"].(string)

		if err != nil || status != 1 || got["hint"] != test.hint ||
			!strings.HasSuffix(message, ": "+test.hint) {
			t.Errorf("%q: exit %d, stderr %q, %v", test.args, status, stderr, err)
		}
	}

	server := serve(t, map[string]answer{http.MethodPost: made(pasted(), time.Minute)})
	status, stdout, _ := execute(t.Context(), t, given(t, server.address, serverFlags),
		tokenLine(create, "--format=human"))

	if status != 0 || !strings.HasSuffix(stdout, " | afakt worker join - --data-dir FOLDER\n") {
		t.Errorf("exit %d, %q", status, stdout)
	}
}

// An agent gets JSON without a flag, as ux-cli-agent-001 has it for each command.
func TestCreateForAnAgent(t *testing.T) {
	t.Parallel()

	server := serve(t, map[string]answer{http.MethodPost: made(pasted(), 5*time.Minute)})

	var process cli.Process

	process.LookupEnv = func(key string) (string, bool) {
		if key == "CLAUDECODE" {
			return "1", true
		}

		return "", false
	}

	root := newRoot(t, server.address, process, "")

	var stdout strings.Builder

	root.command.SetArgs(tokenLine(create))
	root.command.SetOut(&stdout)

	err := root.command.ExecuteContext(t.Context())
	if err != nil || !strings.HasPrefix(stdout.String(), `{"expiresAt":`) ||
		!strings.Contains(stdout.String(), `"token":"`+pasted()+`"`) {
		t.Errorf("%v, %q", err, stdout.String())
	}
}

func TestCreatePlainWritesOnlyTheString(t *testing.T) {
	t.Parallel()

	server := serve(t, map[string]answer{http.MethodPost: made(pasted(), time.Minute)})
	status, stdout, stderr := execute(
		t.Context(),
		t,
		at(t, server.address),
		tokenLine(create, plain),
	)

	if status != 0 || stdout != pasted()+"\n" || stderr != "" {
		t.Errorf("exit %d, stdout %q, stderr %q", status, stdout, stderr)
	}
}
