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

	"go.tbhb.dev/afakt/internal/platform/osdrivers/terminal"
)

// TestRead reads a descriptor until its end.
func TestRead(t *testing.T) {
	t.Parallel()

	input, typed, err := os.Pipe()
	must(t, err)

	defer func() { _ = input.Close() }()

	descriptor, buf := int(input.Fd()), make([]byte, 4)
	must(t, terminal.Check(descriptor))

	count, err := terminal.Read(descriptor, time.Millisecond, buf)
	if count != 0 || err != nil {
		t.Fatalf("without input: %d bytes, %v", count, err)
	}

	_, err = typed.WriteString("key")
	must(t, errors.Join(err, typed.Close()))

	// A signal ends a read with nothing, so read until there's something to say.
	next := func() (string, error) {
		for {
			count, err := terminal.Read(descriptor, time.Minute, buf)
			if count != 0 || err != nil {
				return string(buf[:count]), err
			}
		}
	}

	got, err := next()
	if got != "key" || err != nil {
		t.Fatalf("read %q, %v", got, err)
	}

	got, err = next()
	if got != "" || !errors.Is(err, io.EOF) {
		t.Fatalf("at the end: %q, %v", got, err)
	}
}

// TestCheckHighFD refuses a descriptor that's too high for select.
func TestCheckHighFD(t *testing.T) {
	t.Parallel()

	input, typed, err := os.Pipe()
	must(t, err)

	defer func() { _, _ = input.Close(), typed.Close() }()

	high, err := unix.FcntlInt(input.Fd(), unix.F_DUPFD_CLOEXEC, unix.FD_SETSIZE)
	must(t, err)

	defer func() { _ = unix.Close(high) }()

	if terminal.Check(high) == nil {
		t.Fatalf("select can wait for descriptor %d", high)
	}
}

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
