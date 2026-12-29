// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package terminaltool_test

import (
	"context"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/term"

	"go.tbhb.dev/afakt/internal/adapter/outbound/terminaltool"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// attend runs a main process on a real terminal.
func attend(
	ctx context.Context, attached app.Attached, stdin io.Reader, stdout, stderr io.Writer,
	signals <-chan workload.Signal,
) (int, error) {
	var opts workload.LocalRun

	opts.Streams.Terminal = xterm

	code, err := app.Attend(ctx, attached, terminaltool.Terminal{}, "", opts,
		stdin, stdout, stderr, signals)

	return code, errors.Join(err)
}

// standIn is a main process that a test plays.
type standIn struct {
	shellProcess

	follow  func(*workload.TerminalSize, io.Writer) error
	signals chan workload.Signal
}

func (p standIn) Follow(_ context.Context, size *workload.TerminalSize, out, _ io.Writer) error {
	return p.follow(size, out)
}

func (standIn) Remove(context.Context) error { return nil }
func (standIn) Close() error                 { return nil }

func (p standIn) Signal(sig workload.Signal) error {
	p.signals <- sig

	return nil
}

// newStandIn is a main process that starts at once. raw gets a value once the
// terminal is in raw mode, because only then does a size follow.
func newStandIn() (standIn, chan struct{}, *io.PipeReader) {
	reader, writer := io.Pipe()
	raw := make(chan struct{}, 1)
	proc := standIn{
		Process: nil, stdin: writer, wait: nil, killable: false,
		resize: func(workload.TerminalSize) error {
			select {
			case raw <- struct{}{}:
			default:
			}

			return nil
		},
		follow:  func(*workload.TerminalSize, io.Writer) error { return nil },
		signals: make(chan workload.Signal, 8),
	}

	return proc, raw, reader
}

// The output of a run with -t reaches stdout, and none of it reaches stderr.
// The stand-in writes only to the writer that attend hands it. A PTY as the
// input makes attend take the path of an interactive run.
func TestRunTerminalOutput(t *testing.T) {
	t.Parallel()

	const output = "hi\r\n"

	_, slave := openSized(t)
	proc, _, input := newStandIn()

	t.Cleanup(func() { _ = input.Close(); _ = proc.stdin.Close() })

	// Both run on another goroutine, so they report without ending the test.
	proc.follow = func(size *workload.TerminalSize, dest io.Writer) error {
		if size == nil || *size != (workload.TerminalSize{Rows: 32, Columns: 100}) {
			t.Errorf("the program starts with the size %v", size)
		}

		if dest == nil {
			t.Error("the program's output has no destination")

			return io.ErrClosedPipe
		}

		count, err := io.WriteString(dest, output)
		if count != len(output) {
			t.Errorf("wrote %d of %d bytes", count, len(output))
		}

		return errors.Join(err)
	}
	proc.wait = func() (workload.Exit, error) { return workload.Exit{Code: 3}, nil }

	var stdout, stderr strings.Builder

	code, err := attend(t.Context(), proc, slave, &stdout, &stderr, nil)
	if code != 3 || err != nil || stdout.String() != output || stderr.Len() != 0 {
		t.Fatalf("status %d, error %v, stdout %q, stderr %q",
			code, err, stdout.String(), stderr.String())
	}
}

// Keys, the leave keys of shell among them, output, the first size and the exit
// status pass between the terminal and the program.
func TestRunTerminal(t *testing.T) {
	t.Parallel()

	master, slave := openSized(t)
	proc, raw, input := newStandIn()

	before, err := term.GetState(int(slave.Fd()))
	if err != nil {
		t.Fatal(err)
	}

	proc.follow = func(size *workload.TerminalSize, _ io.Writer) error {
		if size == nil || *size != (workload.TerminalSize{Rows: 32, Columns: 100}) {
			t.Errorf("the program starts with the size %v", size)
		}

		return nil
	}

	var out strings.Builder

	proc.wait = func() (workload.Exit, error) {
		<-raw
		checkRaw(t, int(slave.Fd()), before)

		const keys = plainP + plainQ + "\x03\x04\x1aexit 3\r"

		typeKeys(t, master, keys)

		got := make([]byte, len(keys))
		_, err := io.ReadFull(input, got)

		if err != nil || string(got) != keys {
			t.Errorf("the program got %q: %v", got, err)
		}

		_, _ = io.WriteString(&out, "hi\r\n")

		return workload.Exit{Code: 3}, nil
	}

	code, err := attend(t.Context(), proc, slave, &out, io.Discard, nil)
	if code != 3 || err != nil || out.String() != "hi\r\n" {
		t.Fatalf("status %d, error %v, output %q", code, err, out.String())
	}
}

// checkMode fails the test if the terminal's mode isn't the one from before.
func checkMode(t *testing.T, terminal *os.File, before *term.State) {
	t.Helper()

	now, err := term.GetState(int(terminal.Fd()))
	if err != nil || !reflect.DeepEqual(before, now) {
		t.Errorf("the terminal's mode changed: %v", err)
	}
}

// However run returns, the terminal has its old mode again.
//
//nolint:cyclop,funlen,gocognit,goconst // Each way that run ends.
func TestRunRestoresTerminal(t *testing.T) {
	t.Parallel()

	for _, scenario := range []string{
		"failed start", "lost workload", "slow start", "second signal", "panic", "terminal gone",
	} {
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()

			master, slave := openSized(t)

			before, err := term.GetState(int(slave.Fd()))
			if err != nil {
				t.Fatal(err)
			}

			proc, raw, _ := newStandIn()
			signals := make(chan workload.Signal, 2)
			stuck := make(chan struct{})

			defer close(stuck)

			proc.wait = func() (workload.Exit, error) {
				<-raw
				checkRaw(t, int(slave.Fd()), before)

				switch scenario {
				case "lost workload":
					return workload.Exit{Code: 0}, io.ErrUnexpectedEOF
				case "panic":
					panic(scenario)
				case "second signal":
					signals <- workload.Terminate

					signals <- workload.Terminate
				case "terminal gone":
					_ = master.Close()
				}

				<-stuck

				return workload.Exit{Code: 0}, nil
			}

			switch scenario {
			case "second signal": // A size that waits for the program must not hold up run.
				proc.resize = func(workload.TerminalSize) error {
					raw <- struct{}{}

					<-stuck

					return nil
				}
			case "failed start":
				proc.follow = func(*workload.TerminalSize, io.Writer) error { return io.ErrUnexpectedEOF }
			case "slow start": // Ctrl-C twice while the guest starts the program.
				proc.follow = func(*workload.TerminalSize, io.Writer) error {
					checkMode(t, slave, before)

					signals <- workload.Interrupt

					signals <- workload.Interrupt

					<-stuck

					return nil
				}
			}

			var recovered any

			func() {
				defer func() { recovered = recover() }()

				_, err = attend(t.Context(), proc, slave, io.Discard, io.Discard, signals)
			}()

			panics := scenario == "panic"
			if panics != (recovered != nil) || !panics && err == nil {
				t.Fatalf("error %v, panic %v", err, recovered)
			}

			// The supervisor hangs up a program whose terminal is gone. run doesn't kill it.
			if scenario != "terminal gone" {
				checkMode(t, slave, before)
			} else if !strings.HasPrefix(err.Error(), stoppedWaiting) || len(proc.signals) != 0 {
				t.Fatalf("error %v, %d signals", err, len(proc.signals))
			}
		})
	}
}
