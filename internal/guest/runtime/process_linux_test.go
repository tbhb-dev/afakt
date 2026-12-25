// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime //nolint:testpackage // Uses the made-up containerd's types.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/containerd/containerd/v2/pkg/cio"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	"go.tbhb.dev/afakt/internal/guest/tasklog"
)

const streamed = `{"name":"main","task_id":"one","tunnel":{"id":"out","input_id":"in"}}`

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// collect reads all of the output. It returns the length of stdout, then stderr,
// how the output ended, and the exit code.
func collect(t *testing.T, task *hostconn.Task) string {
	t.Helper()

	var got [tasklog.Stderr + 1]bytes.Buffer // for each stream

	for buffer := make([]byte, 32<<10); ; {
		stream, count, err := task.Output.Read(t.Context(), buffer)
		if err != nil {
			code, _ := task.Process.ExitCode(t.Context())

			known, number := code != nil, value(code)

			return fmt.Sprintf("%d %s, %v, %v %d", got[1].Len(), &got[2], err, known, number)
		}

		_, _ = got[stream].Write(buffer[:count])
	}
}

func TestMainProcess(t *testing.T) {
	t.Parallel()

	const bulk = "head -c 16785408 /dev/zero; " // 8 KiB more than the log holds

	for name, test := range map[string]struct {
		program string
		before  func(*running) // what happens before the reader starts
		want    string
	}{
		"paused reader": {
			bulk + "printf no >&2; exit 7", func(*running) { time.Sleep(time.Minute) },
			"16785408 no, EOF, true 7, exited 7",
		},
		"no reader": {
			bulk + bulk + "exit 3", func(main *running) { main.output.Close() },
			"0 , task log is closed, true 3, exited 3",
		},
		"failed log": {
			bulk + "exit 3", func(main *running) {
				time.Sleep(time.Minute) // The process has ended, and its last output waits.
				main.log.Fail(syscall.ENOSPC)
			}, "16777216 , no space left on device, true 3, exited 3",
		},
		"lost exit code": {"exit 255", func(*running) {}, "0 , EOF, false 0, lost 0"},
	} {
		logs := t.TempDir()

		synctest.Test(t, func(t *testing.T) {
			subject, daemon, ended := workload(t)
			subject.Logs, daemon.program = logs, test.program
			read := make(chan string, 1)
			subject.Serve = func(_ string, _ guestv1.ExecTunnel, task *hostconn.Task) error {
				defer task.Output.Close()

				main, _ := task.Process.(*running)
				test.before(main)

				got := collect(t, task)
				if strings.Contains(got, "EOF") && len(ended) != 1 {
					t.Error(name, "ended before the report")
				}

				read <- got

				return io.ErrClosedPipe // It's only logged.
			}

			_, _ = call(t, subject.ContainerCreate, held)
			_, started := call(t, subject.ContainerStart, streamed)

			got, exit := <-read, <-ended

			got += fmt.Sprintf(", %s %d", exit.Reason, value(exit.Code))
			if got != test.want {
				t.Error(name, "got", got, started)
			}
		})

		if left, _ := filepath.Glob(logs + "/*"); len(left) != 0 {
			t.Error(name, "left", left)
		}
	}
}

func TestFailedStart(t *testing.T) {
	t.Parallel()

	subject, daemon, _ := workload(t)
	subject.Logs = t.TempDir()
	daemon.begin = func() error { return io.ErrNoProgress }

	_, _ = call(t, subject.ContainerCreate, held)

	_, failed := call(t, subject.ContainerStart, streamed)
	left, _ := filepath.Glob(subject.Logs + "/*")

	if !strings.Contains(failed, io.ErrNoProgress.Error()) || len(left) != 0 {
		t.Error("start:", failed, left)
	}
}

// Stop waits for a start that runs, and not for the process.
func TestStopDuringStart(t *testing.T) {
	t.Parallel()

	subject, daemon, ended := workload(t)
	starting, stopped := make(chan struct{}), make(chan error)
	daemon.begin = func() error {
		starting <- struct{}{}

		<-starting

		return nil
	}

	_, _ = call(t, subject.ContainerCreate, held)

	go func() { _, _ = call(t, subject.ContainerStart, `{"name":"main"}`) }()

	<-starting

	go func() { stopped <- subject.Stop(t.Context()) }()

	close(starting)

	if <-stopped != nil || len(ended) != 0 {
		t.Error("stop failed, or ended the process")
	}
}

// runCommand starts a command with input, and follows it to its end.
func runCommand(t *testing.T, program string) *running {
	t.Helper()

	//nolint:exhaustruct_v5 // The rest is set later.
	command := &running{ended: make(chan struct{})}
	//nolint:exhaustruct_v5 // It's only a process.
	daemon := &first{exited: make(chan struct{}), fails: new(sync.Map), program: program}

	creator, err := command.record(t.TempDir(), "one", command.takeInput(t.Context()))
	if err != nil {
		t.Fatal(err)
	}

	process, err := box{nil, daemon}.NewTask(t.Context(), creator)
	if err != nil || process == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test.
	}

	command.Process = process

	exited, err := begin(t.Context(), process)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(command.discard)

	go func() {
		command.await(exited)
		command.drain()
		command.log.Close()
	}()

	return command
}

// A command writes 8 KiB more than its log holds, and ends while its reader
// pauses for longer than outputWait.
func TestPausedReader(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		command := runCommand(t, "head -c 16785408 /dev/zero; exit 7")

		time.Sleep(time.Minute)

		got := collect(t, &hostconn.Task{Process: command, Output: command.output})
		if got != "16785408 , EOF, true 7" {
			t.Error("got", got)
		}
	})
}

// The process gets all of the input and its end, although containerd holds the
// pipe open too.
func TestInput(t *testing.T) {
	t.Parallel()

	command := runCommand(t, "cat >&2; exit 5")
	_, wrote := command.Write([]byte("hello"))
	closed := command.CloseWrite()

	got := collect(t, &hostconn.Task{Process: command, Output: command.output})
	if wrote != nil || closed != nil || got != "0 hello, EOF, true 5" {
		t.Error("got", got, wrote, closed)
	}
}

// What a command left running holds its input, which it doesn't read, and its
// output. Neither holds up the command's end for long.
func TestProcessLeftBehind(t *testing.T) {
	t.Parallel()

	const lifetime = 20 * time.Second // of the process left behind

	// The shell takes the input away from what runs in the background, except
	// for descriptor 4. The command ends once the write has begun.
	command := runCommand(t, "exec 4<&0; sleep 20 & head -c 1 >/dev/null; printf kept; exit 3")
	begun, wrote := time.Now(), make(chan error, 1)

	go func() {
		_, err := command.Write(make([]byte, 1<<20)) // more than the pipes hold
		wrote <- err
	}()

	got := collect(t, &hostconn.Task{Process: command, Output: command.output})
	waited := time.Since(begun)
	_, late := command.Write([]byte("late"))

	if got != "4 , EOF, true 3" || waited < outputWait || waited >= lifetime/2 {
		t.Error("got", got, "after", waited)
	}

	if <-wrote == nil || late == nil {
		t.Error("a write outlived the process")
	}
}

// CloseWrite doesn't wait for a process that reads nothing, and has no effect
// on a terminal.
func TestCloseWrite(t *testing.T) {
	t.Parallel()

	pipes, _ := cio.NullIO("")
	silent := &running{Process: &first{pipes: pipes}} //nolint:exhaustruct_v5 // Nothing runs.
	_ = silent.takeInput(t.Context())                 // Nobody reads it.
	closed := silent.CloseWrite()
	_, late := silent.Write([]byte("late"))

	if closed != nil || late == nil {
		t.Error("without a reader:", closed, late)
	}

	pipes, _ = cio.TerminalLogURI(new(url.URL))("")
	terminal := &running{Process: &first{pipes: pipes}} //nolint:exhaustruct_v5 // Nothing runs.
	input := terminal.takeInput(t.Context())
	closed = terminal.CloseWrite()

	go func() { _, _ = terminal.Write([]byte("more")) }()

	count, err := input.Read(make([]byte, 4))
	if closed != nil || count != 4 || err != nil {
		t.Error("with a terminal:", closed, count, err)
	}
}

// The disk is full after the first output. The process can still write, so that
// it gets to its end.
func TestFullDisk(t *testing.T) {
	t.Parallel()

	full, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
	if err != nil {
		t.Skip("no /dev/full:", err)
	}

	defer func() { _ = full.Close() }()

	main := &running{ended: make(chan struct{})} //nolint:exhaustruct_v5 // Nothing runs.
	_, _ = main.record(t.TempDir(), "one", nil)
	_, _ = main.log.Writer(tasklog.Stdout).Write([]byte("kept"))
	rest := strings.NewReader(strings.Repeat("lost", 100_000))
	_, err = io.Copy(recorder{full, main.log}, struct{ io.Reader }{rest})

	close(main.ended)
	main.log.Close()

	got := collect(t, &hostconn.Task{Process: main, Output: main.output})
	if !errors.Is(err, syscall.ENOSPC) || rest.Len() != 0 ||
		got != "4 , copy the output: write /dev/full: no space left on device, false 0" {
		t.Error("got", got, err, rest.Len())
	}

	main.discard()
}

// What waits for the process ends with its context.
func TestSilentProcess(t *testing.T) {
	t.Parallel()

	main := &running{Process: new(first)} //nolint:exhaustruct_v5 // It has no output.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, wrote := main.Write([]byte("a"))
	resized := main.Resize(ctx, 1, 1)
	_, waited := main.ExitCode(ctx)

	if wrote == nil || main.CloseWrite() != nil || resized == nil || waited == nil {
		t.Error("got", wrote, resized, waited)
	}
}
