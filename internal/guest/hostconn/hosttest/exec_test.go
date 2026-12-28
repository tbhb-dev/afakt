// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hosttest_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	"go.tbhb.dev/afakt/internal/guest/tasklog"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

func execSession(t *testing.T) (*hostconn.Session, *guestconn.Control) {
	t.Helper()

	listener := loopback(t)

	return openSession(t, listener, func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", listener.Addr().String())
	})
}

func openSession(
	t *testing.T, listener net.Listener, dial func(context.Context) (net.Conn, error),
) (*hostconn.Session, *guestconn.Control) {
	t.Helper()

	host, guest, err := shared.New()
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	ready := make(chan *guestconn.Control, 1)
	done := make(chan error, 1)

	go func() {
		done <- guestconn.Serve(ctx, listener, host, guestconn.Config{ //nolint:exhaustruct_v5 // no other calls
			Ready: func(c *guestconn.Control) { ready <- c }, Ended: func(error) {},
		})
	}()

	t.Cleanup(func() {
		cancel()

		err := <-done
		if err != nil {
			t.Error(err)
		}
	})

	session, err := hostconn.Connect(ctx, hostconn.Config{
		Guest: guest, SequenceFile: filepath.Join(t.TempDir(), "sequence"), Dial: dial,
	})
	if err != nil || session == nil {
		panic(err)
	}

	t.Cleanup(func() { _ = session.Close() })

	return session, <-ready
}

// process has exited already, and gets no input.
type process struct {
	hostconn.Process

	code *int
}

func (p process) ExitCode(context.Context) (*int, error) { return p.code, nil }

func createLog(t *testing.T, name string) *tasklog.Log {
	t.Helper()

	log, err := tasklog.Create(t.TempDir(), name)
	if err != nil || log == nil {
		panic(err)
	}

	t.Cleanup(func() { _ = log.Remove() })

	return log
}

func openExec(
	t *testing.T, session *hostconn.Session, control *guestconn.Control,
	task string, log *tasklog.Log, code *int,
) (*guestconn.Exec, <-chan error) {
	t.Helper()

	return openTask(t, session, control, task, newTask(log, process{nil, code}))
}

func newTask(log *tasklog.Log, process hostconn.Process) *hostconn.Task {
	reader, _ := log.Attach(0)

	return &hostconn.Task{Process: process, Output: reader}
}

func openTask(
	t *testing.T, session *hostconn.Session, control *guestconn.Control,
	name string, task *hostconn.Task,
) (*guestconn.Exec, <-chan error) {
	t.Helper()

	exec := control.OpenExec(name)
	done := make(chan error, 1)

	go func() { done <- session.ServeExec(t.Context(), name, exec.Tunnel, task) }()

	t.Cleanup(func() { _ = exec.Close() })

	return exec, done
}

func writeLog(t *testing.T, log *tasklog.Log, stream tasklog.Stream, data []byte) {
	t.Helper()

	n, err := log.Writer(stream).Write(data)
	if err != nil || n != len(data) {
		t.Errorf("write %d of %d: %v", n, len(data), err)
	}
}

func checkExec(
	t *testing.T, exec *guestconn.Exec, done <-chan error,
	output, stderr []byte, missed int, code *int,
) {
	t.Helper()

	got, errorsOut, statuses := readExec(t, exec)
	want := sha256.Sum256(output)

	if !reflect.DeepEqual(statuses, expectedStatuses(missed, code)) ||
		!bytes.Equal(got, want[:]) || !bytes.Equal(errorsOut, stderr) {
		t.Fatal("wrong output or status")
	}

	err := <-done
	if err != nil {
		t.Fatal(err)
	}

	t.Logf(
		"received %d stdout bytes, %d stderr bytes, checksum %x, exit status last",
		len(output),
		len(stderr),
		want,
	)
}

func readExec(t *testing.T, exec *guestconn.Exec) ([]byte, []byte, []guestv1.ExecStatus) {
	t.Helper()

	hash := sha256.New()

	var (
		errorsOut bytes.Buffer
		statuses  []guestv1.ExecStatus
	)

	exited := false

	for {
		frame, err := exec.ReadFrame()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil || exited {
			t.Fatalf("output after exit or tunnel failed: %v", err)
		}

		switch frame.Channel {
		case shared.Output:
			_, _ = hash.Write(frame.Data)
		case shared.ErrorOutput:
			_, _ = errorsOut.Write(frame.Data)
		case shared.Status:
			statuses = append(statuses, frame.Status)
			exited = frame.Status.Type == guestv1.ExecStatusTypeExit
		case shared.Input, shared.WindowSize, shared.EndOfInput:
			t.Fatalf("unexpected frame: %d", frame.Channel)
		}
	}

	return hash.Sum(nil), errorsOut.Bytes(), statuses
}

func expectedStatuses(missed int, code *int) []guestv1.ExecStatus {
	var statuses []guestv1.ExecStatus
	if missed != 0 {
		statuses = append(statuses, guestv1.ExecStatus{
			Type: guestv1.ExecStatusTypeTruncated, MissedBytes: &missed, Code: nil, Lost: nil,
		})
	}

	exit := guestv1.ExecStatus{
		Type:        guestv1.ExecStatusTypeExit,
		Code:        code,
		MissedBytes: nil,
		Lost:        nil,
	}
	if code == nil {
		lost := true
		exit.Lost = &lost
	}

	return append(statuses, exit)
}

func TestExecOutput(t *testing.T) {
	t.Parallel()

	session, control := execSession(t)
	code := 17
	log := createLog(t, "bulk")
	bulk := bytes.Repeat([]byte("abcdefgh"), 10<<17)
	exec, done := openExec(t, session, control, "bulk", log, &code)

	go func() {
		writeLog(t, log, tasklog.Stdout, bulk)
		writeLog(t, log, tasklog.Stderr, []byte("error"))
		log.Close()
	}()

	checkExec(t, exec, done, bulk, []byte("error"), 0, &code)

	empty := createLog(t, "empty")
	empty.Close()

	for _, status := range []*int{&code, nil} {
		exec, done = openExec(t, session, control, "empty", empty, status)
		checkExec(t, exec, done, nil, nil, 0, status)
	}
}

// If the log fails, the host gets what's left of the output, and no exit code.
func TestExecLostOutput(t *testing.T) {
	t.Parallel()

	session, control := execSession(t)
	log := createLog(t, "lost")
	exec, done := openExec(t, session, control, "lost", log, new(int))

	writeLog(t, log, tasklog.Stdout, []byte("kept"))
	log.Fail(io.ErrShortWrite)

	frame, _ := exec.ReadFrame()
	status, err := exec.ReadFrame()
	failed := <-done

	if string(frame.Data) != "kept" || !errors.Is(err, guestconn.ErrOutputLost) ||
		errors.Is(err, io.EOF) || !errors.Is(failed, io.ErrShortWrite) {
		t.Errorf("got %q, and then %v, %v; the guest: %v", frame.Data, status, err, failed)
	}
}

// Only the log's own end counts as one. The end of a file that's too short, or of
// what the output came from, means that output is lost.
func TestExecDamagedLog(t *testing.T) {
	t.Parallel()

	session, control := execSession(t)

	for name, damage := range map[string]func(*tasklog.Log, string) error{
		"cut header": func(_ *tasklog.Log, path string) error { return os.Truncate(path, 2) },
		"cut output": func(_ *tasklog.Log, path string) error { return os.Truncate(path, 6) },
		"wrapped end": func(log *tasklog.Log, _ string) error {
			log.Fail(fmt.Errorf("copy the output: %w", io.EOF))

			return nil
		},
		"bare end": func(log *tasklog.Log, _ string) error { log.Fail(io.EOF); return nil }, //nolint:nlreturn // Short.
	} {
		dir := t.TempDir()

		log, err := tasklog.Create(dir, "damaged")
		if err != nil || log == nil {
			panic(err)
		}

		writeLog(t, log, tasklog.Stdout, []byte("output"))

		damaged := damage(log, filepath.Join(dir, "damaged.0"))

		log.Close()

		exec, done := openExec(t, session, control, "damaged", log, new(int))

		for err == nil {
			_, err = exec.ReadFrame()
		}

		failed := <-done
		if damaged != nil || failed == nil || !errors.Is(err, guestconn.ErrOutputLost) {
			t.Error(name, "got", err, "the guest:", failed, damaged)
		}

		_ = log.Remove()
	}
}

// After the log has failed, the guest waits for a host that hasn't read all of the
// output, until the host detaches or the context ends.
func TestExecLostOutputWaits(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]func(*guestconn.Exec, context.CancelFunc){
		"read":     nil,
		"detached": func(exec *guestconn.Exec, _ context.CancelFunc) { _ = exec.Close() },
		"canceled": func(_ *guestconn.Exec, cancel context.CancelFunc) { cancel() },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) { checkLostOutputWaits(t, end) })
		})
	}
}

func checkLostOutputWaits(t *testing.T, end func(*guestconn.Exec, context.CancelFunc)) {
	t.Helper()

	session, control, _ := pipeSession(t)
	log := createLog(t, "lost")
	// The host holds one frame of 8 KiB for its reader, and the stream's window takes
	// all but the end of the others. HTTP/2 has that end, and can't send it yet.
	part := bytes.Repeat([]byte("abcdefgh"), 1<<10)
	for range 9 {
		writeLog(t, log, tasklog.Stdout, part)
	}

	log.Fail(io.ErrShortWrite)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	exec, done := control.OpenExec("lost"), make(chan error, 1)
	defer func() { _ = exec.Close() }()

	go func() {
		done <- session.ServeExec(ctx, "lost", exec.Tunnel, newTask(log, process{nil, new(int)}))
	}()

	time.Sleep(time.Hour)
	synctest.Wait()

	if len(done) != 0 {
		t.Error("the guest didn't wait for the host:", <-done)
	}

	if end != nil {
		end(exec, cancel)
	} else {
		var got []byte

		frame, err := exec.ReadFrame()
		for ; err == nil; frame, err = exec.ReadFrame() {
			got = append(got, frame.Data...)
		}

		if !bytes.Equal(got, bytes.Repeat(part, 9)) || !errors.Is(err, guestconn.ErrOutputLost) {
			t.Errorf("got %d of %d bytes, and then %v", len(got), 9*len(part), err)
		}
	}

	synctest.Wait()

	if len(done) == 0 {
		t.Fatal("the guest still waits")
	}

	err := <-done
	if !errors.Is(err, io.ErrShortWrite) {
		t.Error("the guest:", err)
	}
}

func TestExecSlowReader(t *testing.T) {
	t.Parallel()

	session, control := execSession(t)
	log := createLog(t, "stuck")
	code := 0
	bulk := bytes.Repeat([]byte("abcdefgh"), 1<<17)
	writeLog(t, log, tasklog.Stdout, bulk)
	unread, stuck := openExec(t, session, control, "stuck", log, &code)

	type running struct {
		exec *guestconn.Exec
		done <-chan error
	}

	commands := make([]running, 0, 15)

	for i := range 15 {
		name := fmt.Sprintf("task-%d", i)
		log := createLog(t, name)
		writeLog(t, log, tasklog.Stdout, bulk)
		log.Close()
		exec, done := openExec(t, session, control, name, log, &code)
		commands = append(commands, running{exec, done})
	}

	var readers sync.WaitGroup
	for _, command := range commands {
		readers.Go(func() { checkExec(t, command.exec, command.done, bulk, nil, 0, &code) })
	}

	readers.Wait()

	_ = unread.Close()

	err := <-stuck
	if err == nil {
		t.Fatal("the unread tunnel succeeded")
	}

	// The detached command can still write enough to roll over both files.
	more := bytes.Repeat([]byte("z"), 24<<20)
	writeLog(t, log, tasklog.Stdout, more)
	log.Close()

	// A reader that comes late learns how much it missed.
	exec, done := openExec(t, session, control, "late", log, &code)
	checkExec(t, exec, done, more[len(more)-(9<<20):], nil, 16<<20, &code)
}

func TestExecDetachIdle(t *testing.T) {
	t.Parallel()

	session, control := execSession(t)
	log := createLog(t, "idle")
	code := 0

	writeLog(t, log, tasklog.Stdout, []byte("x"))

	exec, done := openExec(t, session, control, "idle", log, &code)

	_, err := exec.ReadFrame()
	if err != nil {
		t.Fatal(err)
	}

	_ = exec.Close()

	err = <-done
	if err == nil {
		t.Fatal("idle tunnel succeeded")
	}

	refused := control.OpenExec("idle")
	_ = refused.Close()

	err = session.ServeExec(t.Context(), "idle", refused.Tunnel, newTask(log, process{nil, &code}))
	if err == nil {
		t.Fatal("expired tunnel accepted")
	}
}

// The end of its context ends a tunnel whose reader pauses.
func TestExecPausedReaderCanceled(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		for _, size := range []int{1 << 20, 98290} { // blocks output, and only its status
			session, control, _ := pipeSession(t)
			log := createLog(t, "less")
			writeLog(t, log, tasklog.Stdout, make([]byte, size))
			log.Close()

			exec, task := control.OpenExec("less"), newTask(log, process{nil, new(int)})
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan error, 1)

			go func() { done <- session.ServeExec(ctx, "less", exec.Tunnel, task) }()

			time.Sleep(time.Hour)
			cancel()

			if <-done == nil {
				t.Error("a canceled tunnel succeeded")
			}
		}
	})
}
