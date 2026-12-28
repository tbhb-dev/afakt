// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package terminal_test

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/driver/macos/terminal"
)

const stopsEnv = "AFAKT_TEST_CHILD_STOPS"

//coverage:ignore TestMain dispatches to the helper only in the child process.
func TestMain(m *testing.M) {
	if os.Getenv(stopsEnv) == "" {
		os.Exit(m.Run())
	}

	for range 500 {
		_ = unix.Kill(os.Getpid(), unix.SIGSTOP)
	}
}

// Checks without a pause also meet the moment in which a stop shows, but the child isn't
// suspended yet. The child has to get through all of its stops anyway.
func TestCheckChild(t *testing.T) {
	t.Parallel()

	path, err := os.Executable()
	must(t, err)

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	cmd := exec.CommandContext(ctx, path) //nolint:gosec // Runs this test binary again.

	cmd.Env = append(os.Environ(), stopsEnv+"=1")
	must(t, cmd.Start())

	for ended := false; !ended && err == nil; {
		ended, err = terminal.CheckChild(cmd.Process)
	}

	err = errors.Join(err, cmd.Wait())
	if err != nil {
		t.Fatalf("the child didn't get through its stops: %v", err)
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

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
