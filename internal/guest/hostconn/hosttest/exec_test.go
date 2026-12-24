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

type process struct{ code *int }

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
	task string, log *tasklog.Log, offset, code *int,
) (*guestconn.Exec, <-chan error) {
	t.Helper()

	exec := control.OpenExec(task)
	exec.Tunnel.Offset = offset
	done := make(chan error, 1)

	go func() { done <- session.ServeExec(t.Context(), task, exec.Tunnel, log, process{code}) }()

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
	exec, done := openExec(t, session, control, "bulk", log, nil, &code)

	go func() {
		writeLog(t, log, tasklog.Stdout, bulk)
		writeLog(t, log, tasklog.Stderr, []byte("error"))
		log.Close()
	}()

	checkExec(t, exec, done, bulk, []byte("error"), 0, &code)

	empty := createLog(t, "empty")
	empty.Close()

	for _, status := range []*int{&code, nil} {
		exec, done = openExec(t, session, control, "empty", empty, nil, status)
		checkExec(t, exec, done, nil, nil, 0, status)
	}
}

func TestExecAttach(t *testing.T) {
	t.Parallel()

	session, control := execSession(t)
	log := createLog(t, "attach")
	code := 0
	bulk := bytes.Repeat([]byte("abcdefgh"), 1<<17)

	writeLog(t, log, tasklog.Stderr, []byte("before"))
	writeLog(t, log, tasklog.Stdout, bulk)

	first, done := openExec(t, session, control, "attach", log, nil, &code)

	frame, err := first.ReadFrame()
	if err != nil || frame.Channel != shared.ErrorOutput || string(frame.Data) != "before" {
		t.Fatalf("first stderr frame: %v", err)
	}

	seen := len(frame.Data)

	frame, err = first.ReadFrame()
	if err != nil || frame.Channel != shared.Output ||
		!bytes.Equal(frame.Data, bulk[:len(frame.Data)]) {
		t.Fatalf("first frame: %v", err)
	}

	offset := seen + len(frame.Data)

	_ = first.Close()

	err = <-done
	if err == nil {
		t.Fatal("cut tunnel succeeded")
	}

	writeLog(t, log, tasklog.Stderr, []byte("still running"))
	log.Close()
	exec, done := openExec(t, session, control, "attach", log, &offset, &code)
	checkExec(t, exec, done, bulk[offset-seen:], []byte("still running"), 0, &code)
}

func TestExecSlowReader(t *testing.T) {
	t.Parallel()

	session, control := execSession(t)
	log := createLog(t, "stuck")
	code := 0
	bulk := bytes.Repeat([]byte("abcdefgh"), 1<<17)
	writeLog(t, log, tasklog.Stdout, bulk)
	unread, stuck := openExec(t, session, control, "stuck", log, nil, &code)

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
		exec, done := openExec(t, session, control, name, log, nil, &code)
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

	exec, done := openExec(t, session, control, "stuck", log, nil, &code)
	checkExec(t, exec, done, more[len(more)-(9<<20):], nil, 16<<20, &code)
}

func TestExecDetachIdle(t *testing.T) {
	t.Parallel()

	session, control := execSession(t)
	log := createLog(t, "idle")
	code := 0

	writeLog(t, log, tasklog.Stdout, []byte("x"))

	exec, done := openExec(t, session, control, "idle", log, nil, &code)

	_, err := exec.ReadFrame()
	if err != nil {
		t.Fatal(err)
	}

	_ = exec.Close()

	err = <-done
	if err == nil {
		t.Fatal("idle tunnel succeeded")
	}

	beyond := 2
	exec, done = openExec(t, session, control, "idle", log, &beyond, &code)

	err = <-done
	if !errors.Is(err, tasklog.ErrBeyondEnd) {
		t.Fatalf("offset: %v", err)
	}

	_ = exec.Close()

	refused := control.OpenExec("idle")
	_ = refused.Close()

	err = session.ServeExec(t.Context(), "idle", refused.Tunnel, log, process{&code})
	if err == nil {
		t.Fatal("expired tunnel accepted")
	}
}

// Whoever reads the output may pause at any point, also before its end.
func TestExecPausedReader(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		session, control, _ := pipeSession(t)
		log := createLog(t, "less")
		code := 0
		bulk := bytes.Repeat([]byte("abcdefgh"), 1<<14)
		writeLog(t, log, tasklog.Stdout, bulk)
		log.Close()

		exec, done := openExec(t, session, control, "less", log, nil, &code)

		time.Sleep(time.Hour)

		frame, err := exec.ReadFrame()
		if err != nil {
			t.Fatal(err)
		}

		time.Sleep(time.Hour)
		checkExec(t, exec, done, bulk[len(frame.Data):], nil, 0, &code)
	})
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

			exec, code := control.OpenExec("less"), 0
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan error, 1)

			go func() { done <- session.ServeExec(ctx, "less", exec.Tunnel, log, process{&code}) }()

			time.Sleep(time.Hour)
			cancel()

			if <-done == nil {
				t.Error("a canceled tunnel succeeded")
			}
		}
	})
}
