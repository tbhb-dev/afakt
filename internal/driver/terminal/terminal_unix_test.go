// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package terminal_test

import (
	"errors"
	"io"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/driver/terminal"
)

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
