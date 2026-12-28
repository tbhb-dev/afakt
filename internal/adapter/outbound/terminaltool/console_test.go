// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package terminaltool_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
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

	size, err := terminaltool.Terminal{}.Size(t.Context(), terminalFD)
	if errors.Join(stateErr, err) != nil ||
		size != (workload.TerminalSize{Rows: 32, Columns: 100}) {
		t.Fatalf("size %v: %v", size, errors.Join(stateErr, err))
	}

	console, err := terminaltool.Terminal{}.Raw(t.Context(), terminalFD)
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

// A terminal and a file get progress, and nothing else does. For a pipe, it's a nil
// writer, and not a writer that holds a nil file.
//
//nolint:paralleltest // It replaces the standard error of the process.
func TestProgress(t *testing.T) {
	_, terminal := openSized(t)
	reader, pipe, pipeErr := os.Pipe()
	file, fileErr := os.Create(filepath.Join(t.TempDir(), "stderr"))
	null, nullErr := os.OpenFile(os.DevNull, os.O_WRONLY, 0)

	err := errors.Join(pipeErr, fileErr, nullErr)
	if err != nil {
		t.Fatal(err)
	}

	stderr := os.Stderr

	t.Cleanup(func() {
		os.Stderr = stderr
		_, _, _, _ = reader.Close(), pipe.Close(), file.Close(), null.Close()
	})

	for _, shown := range []*os.File{terminal, file} {
		os.Stderr = shown
		if terminaltool.Progress() != io.Writer(shown) {
			t.Errorf("no progress on %s", shown.Name())
		}
	}

	for _, quiet := range []*os.File{pipe, null} {
		os.Stderr = quiet
		if terminaltool.Progress() != nil {
			t.Errorf("progress on %s", quiet.Name())
		}
	}
}
