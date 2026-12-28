// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package terminal_test

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/driver/linux/terminal"
)

var _ error = unix.Errno(0)

// TestSignal needs a real signal, because only the system can end a wait early. It
// sends them until the read returns, which without one takes an hour.
func TestSignal(t *testing.T) {
	t.Parallel()

	input, typed, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _, _ = input.Close(), typed.Close() }()

	thread, done := make(chan int), make(chan error, 1)

	go func() {
		runtime.LockOSThread() // It ends with the goroutine.

		thread <- unix.Gettid()

		_, err := terminal.Read(int(input.Fd()), time.Hour, make([]byte, 1))
		done <- err
	}()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	for reader := <-thread; len(done) == 0 && ctx.Err() == nil; runtime.Gosched() {
		_ = unix.Tgkill(unix.Getpid(), reader, unix.SIGURG) // Go ignores this signal.
	}

	if len(done) == 0 {
		t.Fatal("the read went on after a signal")
	}

	err = <-done
	if err != nil {
		t.Errorf("a signal ended the read with %v", err)
	}
}

// TestPollHighFD reads from a descriptor that's too high for select.
func TestPollHighFD(t *testing.T) {
	t.Parallel()

	input, typed, err := os.Pipe()
	must(t, err)

	defer func() { _ = input.Close() }()

	high, err := unix.FcntlInt(input.Fd(), unix.F_DUPFD_CLOEXEC, unix.FD_SETSIZE)
	must(t, err)

	defer func() { _ = unix.Close(high) }()

	if terminal.Check(high) == nil {
		t.Fatalf("select can wait for descriptor %d", high)
	}

	buf := make([]byte, 4)

	count, err := terminal.Poll(high, time.Millisecond, buf)
	if count != 0 || err != nil {
		t.Fatalf("without input: %d bytes, %v", count, err)
	}

	_, err = typed.WriteString("key")
	must(t, errors.Join(err, typed.Close()))

	count, err = terminal.Poll(high, time.Minute, buf)
	if string(buf[:count]) != "key" || err != nil {
		t.Fatalf("read %q, %v", buf[:count], err)
	}

	count, err = terminal.Poll(high, time.Minute, buf)
	if count != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("at the end: %d bytes, %v", count, err)
	}
}

func TestCheckChild(t *testing.T) {
	t.Parallel()

	if terminal.ChildSignal() != unix.SIGCHLD {
		t.Fatalf("ChildSignal() = %v", terminal.ChildSignal())
	}

	for _, child := range []*os.Process{nil, {Pid: 0}, {Pid: -1}} {
		ended, err := terminal.CheckChild(child)
		if ended || !errors.Is(err, unix.EINVAL) {
			t.Fatalf("CheckChild(%+v) = (%v, %v)", child, ended, err)
		}
	}

	target := exec.CommandContext(t.Context(), "/bin/sh", "-c", "sleep 60")
	other := exec.CommandContext(t.Context(), "/bin/sh", "-c", "exit 7")

	must(t, target.Start())
	t.Cleanup(func() { _ = target.Process.Kill(); _ = target.Wait() })
	must(t, other.Start())
	waitState(t, other.Process.Pid, unix.WEXITED, 1)
	assertChildCheck(t, target.Process, false)
	must(t, target.Process.Signal(unix.SIGSTOP))
	waitState(t, target.Process.Pid, unix.WSTOPPED, 5)
	assertChildCheck(t, target.Process, false)
	assertChildCheck(t, other.Process, true)

	err := other.Wait()
	if err == nil || other.ProcessState.ExitCode() != 7 {
		t.Fatalf("other.Wait() = %v (exit %d)", err, other.ProcessState.ExitCode())
	}
}

func assertChildCheck(t *testing.T, child *os.Process, wantEnded bool) {
	t.Helper()

	ended, err := terminal.CheckChild(child)
	if ended != wantEnded || err != nil {
		t.Fatalf("CheckChild(%d) = (%v, %v), want (%v, nil)", child.Pid, ended, err, wantEnded)
	}
}

func waitState(t *testing.T, pid, flags int, want int32) {
	t.Helper()

	var info unix.Siginfo

	for {
		err := unix.Waitid(unix.P_PID, pid, &info, flags|unix.WNOWAIT, nil)
		if errors.Is(err, unix.EINTR) {
			continue
		}

		if err != nil || info.Code != want {
			t.Fatalf("waitid(%d) = (%d, %v), want %d", pid, info.Code, err, want)
		}

		return
	}
}

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
