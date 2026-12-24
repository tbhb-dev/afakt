// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime //nolint:testpackage // Uses the made-up containerd's types.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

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
	_, _ = main.record(t.TempDir(), "one")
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
