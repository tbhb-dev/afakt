// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package logs_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/creack/pty"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/logs"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

// stored is a server with a workload whose output is all there. Like the real one, it
// gives each read at most what it asks for, and the state of the whole stream.
type stored struct {
	stdout, stderr string
	// breaks says how many bytes of an answer to standard output go out before the
	// connection drops. A negative number drops nothing.
	breaks func(read int) int

	mu    sync.Mutex
	reads int
}

func (s *stored) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	text := s.stderr

	switch {
	case strings.HasSuffix(req.URL.Path, "/output/Stdout"):
		text = s.stdout
	case !strings.HasSuffix(req.URL.Path, "/output/Stderr"):
		writer.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(writer, `{"id":"`+testWorkloadID+
			`","firstInstanceID":"workload_instance_1"}`)

		return
	}

	offset, _ := strconv.Atoi(req.URL.Query().Get("offset"))
	size, _ := strconv.Atoi(req.URL.Query().Get("size"))
	end := min(offset+size, len(text))
	body := text[offset:end]

	writer.Header().Set("Content-Type", "application/octet-stream")
	writer.Header().Set("Content-Length", strconv.Itoa(len(body)))
	writer.Header().Set("Afakt-Output-End", strconv.Itoa(end))
	writer.Header().Set("Afakt-Output-State", string(workloads.WorkloadOutputStateComplete))

	cut := -1

	if s.breaks != nil && strings.HasSuffix(req.URL.Path, "/output/Stdout") && body != "" {
		s.mu.Lock()
		cut = s.breaks(s.reads)
		s.reads++
		s.mu.Unlock()
	}

	if cut < 0 {
		_, _ = io.WriteString(writer, body)

		return
	}

	_, _ = io.WriteString(writer, body[:min(cut, len(body))])
	_ = http.NewResponseController(writer).Flush()

	panic(http.ErrAbortHandler)
}

// clientOf returns the real client of a server that handler stands in for.
func clientOf(t *testing.T, handler http.Handler) *workloads.ClientWithResponses {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	through, err := sdk.New(sdk.Config{
		Address: server.URL, Socket: "", CheckPeer: nil, Timeout: 0, MaxAnswer: 0,
	})
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	client, err := workloads.NewClientWithResponses(
		through.URL(), workloads.WithHTTPClient(through),
	)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return client
}

// against runs the command's runner with the real client of a server.
func against(t *testing.T, handler *stored, follow bool) (string, string, error) {
	t.Helper()

	client := clientOf(t, handler)

	var stdout, stderr strings.Builder

	err := logs.Run(t.Context(), client, logs.Request{
		ID: testWorkloadID, Follow: follow, PollInterval: time.Millisecond,
		Out: &stdout, ErrOut: &stderr,
	})

	return stdout.String(), stderr.String(), err
}

// numbered is a text in which a missing or doubled byte shows.
func numbered(length int) string {
	var text strings.Builder

	for line := 0; text.Len() < length; line++ {
		text.WriteString(strconv.Itoa(line) + "\n")
	}

	return text.String()[:length]
}

// A finished stream says Complete on each range, also on the first one.
func TestLongFinishedStream(t *testing.T) {
	t.Parallel()

	for _, follow := range []bool{false, true} {
		handler := &stored{
			stdout: numbered(5 << 19), stderr: numbered(3 << 20), breaks: nil,
			mu: sync.Mutex{}, reads: 0,
		}

		stdout, stderr, err := against(t, handler, follow)
		if err != nil || stdout != handler.stdout || stderr != handler.stderr {
			t.Errorf("follow %t: %d and %d bytes, %v", follow, len(stdout), len(stderr), err)
		}
	}
}

// A connection that drops in the middle of an answer loses and doubles nothing.
func TestDroppedConnection(t *testing.T) {
	t.Parallel()

	for _, follow := range []bool{false, true} {
		handler := &stored{
			stdout: numbered(3 << 20), stderr: "done\n", mu: sync.Mutex{}, reads: 0,
			// Every other answer breaks off, at various places, also before the first byte.
			breaks: func(read int) int {
				if read%2 == 1 {
					return -1
				}

				return []int{700_001, 0, 1, 1<<20 - 1}[read/2%4]
			},
		}

		stdout, stderr, err := against(t, handler, follow)
		if err != nil || stdout != handler.stdout || stderr != handler.stderr {
			t.Errorf("follow %t: %d bytes, the same %t, %q, %v",
				follow, len(stdout), stdout == handler.stdout, stderr, err)
		}
	}
}

// A connection that never gets a byte through ends the command.
func TestConnectionThatKeepsDropping(t *testing.T) {
	t.Parallel()

	handler := &stored{
		stdout: "text", stderr: "", mu: sync.Mutex{}, reads: 0,
		breaks: func(int) int { return 0 },
	}

	stdout, _, err := against(t, handler, true)

	code, _ := cli.ErrorCode(err)
	if code != "output-interrupted" || stdout != "" {
		t.Errorf("got %q, %v", stdout, err)
	}
}

// screen opens a terminal, and returns it with what it gets once it's closed.
func screen(t *testing.T) (*os.File, <-chan string) {
	t.Helper()

	terminal, user, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = terminal.Close() })

	got := make(chan string)

	go func() {
		// The read ends with an error once the other end is closed.
		data, _ := io.ReadAll(terminal)
		got <- string(data)
	}()

	return user, got
}

// A terminal shows control characters as text, and a file gets the bytes as they are,
// also when the other stream stays on the terminal.
func TestTerminalAndFile(t *testing.T) {
	t.Parallel()

	const hostile = "\x1b]52;c;aGk=\a\x1b[2K\u202e\x1b[31mred\x1b[0m\ttab\n\x1b"

	const visible = `\x1b]52;c;aGk=\a\x1b[2K\u202e` + "\x1b[31mred\x1b[0m\ttab\r\n" + `\x1b`

	user, got := screen(t)

	file, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}

	handler := &stored{
		stdout: hostile, stderr: hostile, breaks: nil, mu: sync.Mutex{}, reads: 0,
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	opts, root := options()
	opts.Client = func() (*sdk.Client, error) {
		return sdk.New(sdk.Config{
			Address: server.URL, Socket: "", CheckPeer: nil, Timeout: 0, MaxAnswer: 0,
		})
	}

	root.AddCommand(logs.NewCmdLogs(opts, logs.Run))
	root.SetArgs([]string{"logs", testWorkloadID})
	root.SetOut(file)
	root.SetErr(user)

	err = root.ExecuteContext(context.WithoutCancel(t.Context()))
	if err != nil {
		t.Fatal(err)
	}

	for _, open := range []io.Closer{file, user} {
		err = open.Close()
		if err != nil {
			t.Fatal(err)
		}
	}

	written, err := os.ReadFile(file.Name())
	if err != nil || string(written) != hostile {
		t.Errorf("the file has %q, %v", written, err)
	}

	if shown := <-got; shown != visible {
		t.Errorf("the terminal got %q, want %q", shown, visible)
	}
}

// A server that's really gone ends the follow once the patience has passed, after
// what arrived before.
func TestFollowGivesUpOnAGoneServer(t *testing.T) {
	t.Parallel()

	client := clientOf(t, http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		if req.URL.Query().Get("offset") != "0" {
			panic(http.ErrAbortHandler)
		}

		writer.Header().Set("Content-Type", "application/octet-stream")
		writer.Header().Set("Afakt-Output-End", "7")
		writer.Header().Set("Afakt-Output-State", string(workloads.WorkloadOutputStateOpen))
		_, _ = io.WriteString(writer, "before\n")
	}))

	var stdout, stderr strings.Builder

	began := time.Now()
	err := logs.Follow(t.Context(), client, testWorkloadID, "workload_instance_1", logs.Request{
		ID: testWorkloadID, Follow: true, PollInterval: time.Millisecond,
		Patience: 100 * time.Millisecond, Out: &stdout, ErrOut: &stderr,
	})
	took := time.Since(began)

	// The first stream that's read ends the follow, with what came before the break.
	if err == nil || stdout.String() != "before\n" || took < 100*time.Millisecond {
		t.Errorf("err %v after %v, stdout %q", err, took, stdout.String())
	}
}
