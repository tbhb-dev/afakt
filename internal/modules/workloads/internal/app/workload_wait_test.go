// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"testing"
	"testing/iotest"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

// needsShell skips a test whose stand-in guest runs a program of Unix.
func needsShell(t *testing.T) {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip("the stand-in guest runs /bin/sh, which Windows doesn't have")
	}
}

// attached is a main process on this computer. The test plays the start in the guest.
type attached struct {
	app.Process

	start func() error
}

func (a attached) Follow(context.Context, *workloads.TerminalSize, io.Writer, io.Writer) error {
	return a.start()
}

func (attached) Remove(context.Context) error { return nil }
func (attached) Close() error                 { return nil }

// noTerminal panics when the run of a main process without a terminal uses one.
type noTerminal struct{ app.Terminal }

// attend sees a main process without a terminal to its end.
func attend(
	proc app.Process, start func() error, stdin io.Reader, signals <-chan workloads.Signal,
) (int, error) {
	var opts workloads.LocalRun

	code, err := app.Attend(context.Background(), attached{Process: proc, start: start},
		noTerminal{Terminal: nil}, "", opts, stdin, io.Discard, io.Discard, signals)

	return code, errors.Join(err)
}

// Safety: an interrupt that arrives as the guest answers the start is neither
// lost nor passed on twice.
func TestWaitAsGuestAnswers(t *testing.T) {
	t.Parallel()
	needsShell(t)

	guest := newHostGuest()
	reader, writer := io.Pipe()
	signals := make(chan workloads.Signal, 1)

	script := `trap "exit 3" INT; echo; while :; do sleep 0.05; done`
	proc := guest.started(t, writer, shellArgs(script)...)

	defer func() { _ = proc.Signal(workloads.Kill) }()

	code, err := attend(proc, func() error {
		_, _ = bufio.NewReader(reader).ReadString('\n') // The trap is set.

		signals <- workloads.Interrupt

		return nil
	}, nil, signals)
	if err != nil || code != 3 || <-guest.sent != workloads.Interrupt || len(guest.sent) != 0 {
		t.Fatal(code, err)
	}
}

// The first signal reaches a main process, and the second stops the wait, also if
// the guest never answers the start.
func TestWait(t *testing.T) {
	t.Parallel()
	needsShell(t)

	guest := newHostGuest()
	reader, writer := io.Pipe()
	signals := make(chan workloads.Signal, 2)

	go func() {
		lines := bufio.NewReader(reader)
		for range 2 {
			_, _ = lines.ReadString('\n')

			signals <- workloads.Interrupt
		}

		_, _ = io.Copy(io.Discard, lines)
	}()

	script := `trap echo INT; echo; while :; do sleep 0.05; done`
	proc := guest.started(t, writer, shellArgs(script)...)

	defer func() { _ = proc.Signal(workloads.Kill) }()

	_, err := attend(proc, func() error {
		<-t.Context().Done()

		return nil
	}, nil, signals)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

// greeted is a main process that reads one line as its input.
type greeted struct {
	app.Process

	stdin io.WriteCloser
	input io.Reader
}

func (g greeted) Stdin() io.WriteCloser { return g.stdin }

func (g greeted) Wait() (workloads.Exit, error) {
	data, err := io.ReadAll(g.input)
	if err != nil || string(data) != "hello\n" {
		return workloads.Exit{Code: 0}, fmt.Errorf("got %q: %w", data, err)
	}

	return workloads.Exit{Code: 0}, nil
}

// TestRunInput checks -i alone when a pipe closes before start, and on read error.
func TestRunInput(t *testing.T) {
	t.Parallel()
	needsShell(t)

	pipeR, pipeW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = pipeR.Close() })

	_, _ = io.WriteString(pipeW, "hello\n")
	_ = pipeW.Close()

	inR, inW := io.Pipe()
	proc := greeted{Process: nil, stdin: inW, input: inR}

	code, err := attend(proc, func() error { return nil }, pipeR, nil)
	if err != nil || code != 0 {
		t.Fatalf("code %d, err %v", code, err)
	}

	guest := newHostGuest()
	sleeping := guest.started(t, io.Discard, "sleep", "30")

	_, err = attend(
		sleeping, func() error { return nil }, iotest.ErrReader(io.ErrUnexpectedEOF), nil,
	)
	if err == nil || !strings.Contains(err.Error(), "read standard input") ||
		<-guest.sent != workloads.Kill {
		t.Fatalf("read error: %v", err)
	}
}
