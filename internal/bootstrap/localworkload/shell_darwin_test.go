// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload //nolint:testpackage // Exercise the terminal lifecycle with a fake guest.

import (
	"context"
	"io"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/term"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

type shellGuest struct {
	port.Guest

	start func(context.Context, workload.Command, io.Writer) (port.Process, error)
}

//nolint:ireturn // Guest.Start returns the process port.
func (g shellGuest) Start(
	ctx context.Context,
	cmd workload.Command,
	stdout, _ io.Writer,
) (port.Process, error) {
	return g.start(ctx, cmd, stdout)
}

type shellProcess struct {
	port.Process

	stdin io.WriteCloser
	wait  func() (workload.Exit, error)
}

func (p shellProcess) Stdin() io.WriteCloser        { return p.stdin }
func (p shellProcess) Wait() (workload.Exit, error) { return p.wait() }

const normalExit = "exit"

func TestShellRestoresTerminal(t *testing.T) {
	t.Parallel()

	for _, scenario := range []string{normalExit, "start error", "VM stopped", "supervisor disconnected", "canceled"} {
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()

			checkShell(t, scenario)
		})
	}
}

func checkShell(t *testing.T, scenario string) {
	t.Helper()

	master, slave := openShellPTY(t)

	terminalFD := int(slave.Fd())

	before, err := term.GetState(terminalFD)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	guest := shellGuest{
		Guest: nil,
		start: func(ctx context.Context, cmd workload.Command, stdout io.Writer) (port.Process, error) {
			checkRawCommand(t, terminalFD, before, cmd)

			if scenario == "start error" {
				return nil, io.ErrUnexpectedEOF
			}

			reader, writer := io.Pipe()
			stop := context.AfterFunc(ctx, func() { _ = reader.Close() })

			t.Cleanup(func() { stop(); _ = reader.Close(); _ = writer.Close() })

			return shellProcess{Process: nil, stdin: writer, wait: func() (workload.Exit, error) {
				switch scenario {
				case normalExit:
					return checkInput(t, master, reader, stdout)
				case "canceled":
					cancel()
					<-ctx.Done()

					return workload.Exit{}, ctx.Err()
				default:
					return workload.Exit{}, io.ErrUnexpectedEOF
				}
			}}, nil
		},
	}

	var stdout strings.Builder

	code, err := interact(ctx, guest, "xterm", slave, &stdout, io.Discard)
	checkShellResult(t, scenario, code, err, stdout.String())

	after, stateErr := term.GetState(terminalFD)
	if stateErr != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("terminal was not restored: %v", stateErr)
	}
}

func checkInput(
	t *testing.T,
	master io.StringWriter,
	reader io.Reader,
	stdout io.Writer,
) (workload.Exit, error) {
	t.Helper()

	const keys = "\x03\x04\x1aecho hi\nexit 3\n"

	_, err := master.WriteString(keys)
	if err != nil {
		t.Fatal(err)
	}

	data := make([]byte, len(keys))

	_, err = io.ReadFull(reader, data)
	if err != nil || string(data) != keys {
		t.Fatalf("guest input %q: %v", data, err)
	}

	_, _ = io.WriteString(stdout, "hi\r\n")

	return workload.Exit{Code: 3}, nil
}

func checkRawCommand(t *testing.T, terminalFD int, before *term.State, cmd workload.Command) {
	t.Helper()

	raw, err := term.GetState(terminalFD)
	if err != nil || reflect.DeepEqual(raw, before) {
		t.Fatalf("terminal did not enter raw mode: %v", err)
	}

	if !cmd.TTY || len(cmd.Env) != 0 || !slices.Equal(cmd.Args[4:], []string{"xterm"}) ||
		cmd.Size == nil || *cmd.Size != (workload.TerminalSize{Rows: 32, Columns: 100}) {
		t.Fatalf("shell command: %+v", cmd)
	}
}

func checkShellResult(t *testing.T, scenario string, code int, err error, output string) {
	t.Helper()

	if scenario == normalExit && (code != 3 || err != nil || output != "hi\r\n") ||
		scenario != normalExit && err == nil {
		t.Fatalf("shell status %d, error %v, output %q", code, err, output)
	}
}

func openShellPTY(t *testing.T) (*os.File, *os.File) {
	t.Helper()

	master, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = master.Close(); _ = slave.Close() })

	err = pty.Setsize(slave, &pty.Winsize{Rows: 32, Cols: 100, X: 0, Y: 0})
	if err != nil {
		t.Fatal(err)
	}

	return master, slave
}
