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

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/tasklog"
)

const streamed = `{"name":"main","task_id":"one"}`

// collect reads all of the output. It returns the length of stdout, then stderr,
// how the output ended, and the exit code.
func collect(t *testing.T, task workloads.GuestTask) string {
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
		before  func(*running, workloads.GuestOutput) // what happens before the reader starts
		want    string
		files   int // of the log, which stays unless all of it has been read
	}{
		"paused reader": {
			bulk + "printf no >&2; exit 7",
			func(*running, workloads.GuestOutput) { time.Sleep(time.Minute) },
			"16785408 no, EOF, true 7, exited 7", 0,
		},
		"no reader": {
			bulk + bulk + "exit 3", func(_ *running, output workloads.GuestOutput) { output.Close() },
			"0 , task log is closed, true 3, exited 3", 2,
		},
		"failed log": {
			bulk + "exit 3", func(main *running, _ workloads.GuestOutput) {
				time.Sleep(time.Minute) // The process has ended, and its last output waits.
				main.log.Fail(syscall.ENOSPC)
			}, "16777216 , no space left on device, true 3, exited 3", 2,
		},
		"lost exit code": {
			"exit 255", func(*running, workloads.GuestOutput) {}, "0 , EOF, false 0, lost 0", 0,
		},
	} {
		logs := t.TempDir()

		synctest.Test(t, func(t *testing.T) {
			subject, daemon := workload(t)
			subject.Logs, daemon.program = logs, test.program
			read := make(chan string, 1)

			_ = createContainer(t, subject, held)
			_, started := startContainer(t, subject, streamed)

			serve(t, subject, "one", func(task workloads.GuestTask) {
				main, _ := task.Process.(*running)
				test.before(main, task.Output)

				got := collect(t, task)
				if strings.Contains(got, "EOF") && !reported(subject) {
					t.Error(name, "ended before the report")
				}

				read <- got
			})

			got := <-read
			exit := exited(t, subject)

			got += fmt.Sprintf(", %s %d", exit.Reason, value(exit.Code))
			if got != test.want {
				t.Error(name, "got", got, started)
			}
		})

		if left, _ := filepath.Glob(logs + "/*"); len(left) != test.files {
			t.Error(name, "left", left)
		}
	}
}

func TestFailedStart(t *testing.T) {
	t.Parallel()

	subject, daemon := workload(t)
	daemon.begin = func() error { return io.ErrNoProgress }

	_ = createContainer(t, subject, held)

	_, failed := startContainer(t, subject, streamed)
	left, _ := filepath.Glob(subject.Logs + "/*")

	if !strings.Contains(failed, io.ErrNoProgress.Error()) || len(left) != 0 {
		t.Error("start:", failed, left)
	}
}

// Stop waits for a start that runs, and not for the process.
func TestStopDuringStart(t *testing.T) {
	t.Parallel()

	subject, daemon := workload(t)
	starting, stopped := make(chan struct{}), make(chan error)
	daemon.begin = func() error {
		starting <- struct{}{}

		<-starting

		return nil
	}

	_ = createContainer(t, subject, held)

	go func() { _, _ = startContainer(t, subject, `{"name":"main"}`) }()

	<-starting

	go func() { stopped <- subject.Stop(t.Context()) }()

	close(starting)

	if <-stopped != nil || reported(subject) {
		t.Error("stop failed, or ended the process")
	}
}

// attached is a command that no workload has, with a reader of its output.
func attached(t *testing.T, command *running) workloads.GuestTask {
	t.Helper()

	output, err := command.attach(0)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test.
	}

	return workloads.GuestTask{Process: command, Output: output}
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

	err = begin(t.Context(), command, nil)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(command.discard)

	go func() {
		command.await(command.exited)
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

		got := collect(t, attached(t, command))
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

	got := collect(t, attached(t, command))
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

	got := collect(t, attached(t, command))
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

	got := collect(t, attached(t, main))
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
