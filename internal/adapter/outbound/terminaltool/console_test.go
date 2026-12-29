// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package terminaltool_test

import (
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/term"

	"go.tbhb.dev/afakt/internal/adapter/outbound/terminaltool"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// openSized returns both ends of a terminal with 32 rows and 100 columns.
func openSized(t *testing.T) (*os.File, *os.File) {
	t.Helper()

	master, slave, err := pty.Open()
	if errors.Is(err, pty.ErrUnsupported) {
		t.Skip("needs a pseudoterminal")
	}

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _, _ = master.Close(), slave.Close() })

	err = pty.Setsize(slave, &pty.Winsize{Rows: 32, Cols: 100, X: 0, Y: 0})
	if err != nil {
		t.Fatal(err)
	}

	return master, slave
}

func TestConsole(t *testing.T) {
	t.Parallel()

	master, slave := openSized(t)
	terminalFD := int(slave.Fd())
	before, stateErr := term.GetState(terminalFD)

	size, err := terminaltool.Terminal{}.Size(t.Context(), slave)
	if errors.Join(stateErr, err) != nil ||
		size != (workload.TerminalSize{Rows: 32, Columns: 100}) {
		t.Fatalf("size %v: %v", size, errors.Join(stateErr, err))
	}

	console, err := terminaltool.Terminal{}.Raw(t.Context(), slave)
	if err != nil || console == nil {
		t.Error(err)

		return
	}

	checkReads(t, console, master)

	err = errors.Join(console.Restore(t.Context()), console.Restore(t.Context()))

	after, stateErr := term.GetState(terminalFD)
	if errors.Join(err, stateErr) != nil || !reflect.DeepEqual(before, after) {
		t.Errorf("the terminal's mode changed: %v", errors.Join(err, stateErr))
	}
}

// A standard input that isn't a terminal has no size and no raw mode.
func TestNoTerminal(t *testing.T) {
	t.Parallel()

	file, err := os.CreateTemp(t.TempDir(), "input")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = file.Close() }()

	const noFile = "the standard input isn't a terminal"

	for _, test := range []struct {
		stdin io.Reader
		want  string
	}{{nil, noFile}, {strings.NewReader("keys"), noFile}, {file, ""}} {
		_, sizeErr := terminaltool.Terminal{}.Size(t.Context(), test.stdin)
		console, rawErr := terminaltool.Terminal{}.Raw(t.Context(), test.stdin)

		if sizeErr == nil || rawErr == nil || console != nil ||
			!strings.Contains(sizeErr.Error(), test.want) ||
			!strings.Contains(rawErr.Error(), test.want) {
			t.Errorf("%T: size error %v, raw mode error %v", test.stdin, sizeErr, rawErr)
		}
	}
}

// A terminal whose descriptor is too high to wait for stays as it is.
//
//nolint:paralleltest // It takes every low file descriptor.
func TestRawHighDescriptor(t *testing.T) {
	// Linux and macOS can't wait with select for a descriptor from 1024 on.
	for highest := uintptr(0); highest < 1024; {
		file, err := os.Open(os.DevNull)
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = file.Close() })

		highest = file.Fd()
	}

	_, slave := openSized(t)
	before, stateErr := term.GetState(int(slave.Fd()))

	console, err := terminaltool.Terminal{}.Raw(t.Context(), slave)
	after, afterErr := term.GetState(int(slave.Fd()))

	if err == nil || console != nil || !reflect.DeepEqual(before, after) {
		t.Errorf("descriptor %d: console %v, %v", slave.Fd(), console, err)
	}

	failed := errors.Join(stateErr, afterErr)
	if failed != nil {
		t.Error(failed)
	}
}

// checkReads wants a read without a key to end by itself, because a session has to
// end between two keys.
func checkReads(t *testing.T, console app.Console, master *os.File) {
	t.Helper()

	buf, began := make([]byte, 4), time.Now()

	count, err := console.Read(t.Context(), buf)
	if took := time.Since(began); count != 0 || err != nil || took > 5*time.Second {
		t.Errorf("without a key: %d bytes, %v after %v", count, err, took)
	}

	_, err = master.WriteString("\x03")
	if err != nil {
		t.Fatal(err)
	}

	count, err = console.Read(t.Context(), buf)
	if string(buf[:count]) != "\x03" || err != nil {
		t.Errorf("read %q, %v", buf[:count], err)
	}
}

// Only a person at a terminal sees progress. For a script, it's a nil writer, and not
// a writer that holds a nil file.
//
//nolint:paralleltest // It replaces the standard error of the process.
func TestProgress(t *testing.T) {
	_, terminal := openSized(t)

	reader, pipe, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	stderr := os.Stderr

	t.Cleanup(func() { os.Stderr = stderr; _, _ = reader.Close(), pipe.Close() })

	os.Stderr = terminal
	if terminaltool.Progress() != io.Writer(terminal) {
		t.Error("a person at a terminal sees no progress")
	}

	os.Stderr = pipe

	if terminaltool.Progress() != nil {
		t.Error("a script gets progress")
	}
}
