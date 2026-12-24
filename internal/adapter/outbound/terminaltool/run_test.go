// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux || darwin

package terminaltool_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/term"

	"go.tbhb.dev/afakt/internal/adapter/outbound/terminaltool"
)

const (
	childArg  = "terminaltool-child"
	probeEnv  = "AFAKT_TERMINALTOOL_TEST"
	interrupt = "interrupt"
	terminate = "terminate"
	ignore    = "ignore"
)

var errStop = errors.New("terminal tool test cancelled")

//coverage:ignore TestMain dispatches to the helper only in the child process.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == childArg {
		os.Exit(child(os.Args[2], os.Args[3]))
	}

	os.Exit(m.Run())
}

//coverage:ignore Only the child changes terminal modes and handles signals.
func child(mode, group string) int {
	if strconv.Itoa(syscall.Getpgrp()) != group {
		return 98
	}

	switch mode {
	case interrupt:
		signal.Reset(os.Interrupt)

		_ = syscall.Kill(os.Getpid(), syscall.SIGINT)

		<-time.After(5 * time.Second)
	case terminate, ignore:
		return waitForTermination(mode)
	default:
		for _, file := range []*os.File{os.Stdin, os.Stdout, os.Stderr} {
			if !term.IsTerminal(int(file.Fd())) {
				return 97
			}
		}

		_, _ = fmt.Fprintln(os.Stdout, os.Getenv(probeEnv))
		_, _ = fmt.Fprintln(os.Stderr, "from stderr")
		status, _ := strconv.Atoi(mode)

		return status
	}

	return 96
}

//coverage:ignore The parent test must keep its own signal handling and terminal state.
func waitForTermination(mode string) int {
	signals := make(chan os.Signal, 1)

	if mode == ignore {
		signal.Ignore(syscall.SIGTERM)
	} else {
		signal.Notify(signals, syscall.SIGTERM)
		defer signal.Stop(signals)
	}

	_, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		return 95
	}

	_, _ = fmt.Fprintln(os.Stdout, "ready")

	select {
	case <-signals:
		_, _ = fmt.Fprintln(os.Stdout, "received SIGTERM")

		return 0
	case <-time.After(15 * time.Second):
		return 94
	}
}

func TestRunStatusAndStreams(t *testing.T) {
	t.Setenv(probeEnv, "from stdout")

	for mode, want := range map[string]int{"0": 0, "1": 1, "130": 130, interrupt: 130} {
		_, terminal := openTerminal(t)
		output, out := openTerminal(t)

		code, err := runChild(t.Context(), terminal, out, mode)
		if code != want || err != nil {
			t.Fatalf("Run in mode %q = (%d, %v), want (%d, nil)", mode, code, err, want)
		}

		if mode != interrupt {
			// out stays open until here, because macOS drops unread output when it closes.
			lines := bufio.NewReader(output)
			assertLine(t, lines, "from stdout")
			assertLine(t, lines, "from stderr")
			check(t, out.Close())
		}
	}
}

func TestRunCancellation(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{terminate, ignore} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()

			_, terminal := openTerminal(t)
			terminalFD := int(terminal.Fd())
			before, err := term.GetState(terminalFD)
			check(t, err)

			output, out, err := os.Pipe()
			check(t, err)
			t.Cleanup(func() { _ = output.Close(); _ = out.Close() })
			check(t, output.SetReadDeadline(time.Now().Add(10*time.Second)))

			ctx, cancel := context.WithCancelCause(t.Context())
			done := make(chan struct{})

			var runErr error

			t.Cleanup(func() { cancel(errStop); <-done })

			go func() {
				defer close(done)

				_, runErr = runChild(ctx, terminal, out, mode)
			}()

			lines := bufio.NewReader(output)
			assertLine(t, lines, "ready")

			raw, err := term.GetState(terminalFD)
			check(t, err)

			if reflect.DeepEqual(raw, before) {
				t.Fatal("child did not change the terminal mode")
			}

			started := time.Now()

			cancel(errStop)
			<-done
			checkCancellation(t, mode, time.Since(started), runErr, lines)

			after, err := term.GetState(terminalFD)
			check(t, err)

			if !reflect.DeepEqual(after, before) {
				t.Fatal("terminal mode was not restored")
			}
		})
	}
}

func TestRunStartErrors(t *testing.T) {
	t.Parallel()

	_, terminal := openTerminal(t)
	for path, want := range map[string]error{
		"relative":                 os.ErrInvalid,
		t.TempDir() + "/not-found": os.ErrNotExist,
	} {
		_, err := terminaltool.Run(t.Context(), terminal, terminal, path)
		if !errors.Is(err, want) {
			t.Errorf("Run(%q) error = %v, want %v", path, err, want)
		}
	}
}

func checkCancellation(
	t *testing.T,
	mode string,
	elapsed time.Duration,
	err error,
	lines *bufio.Reader,
) {
	t.Helper()

	if !errors.Is(err, errStop) {
		t.Fatalf("Run error = %v, want %v", err, errStop)
	}

	if mode == terminate {
		assertLine(t, lines, "received SIGTERM")
	} else if elapsed < 5*time.Second || elapsed > 10*time.Second {
		t.Errorf("forceful termination took %v, want about 5s", elapsed)
	}
}

func runChild(ctx context.Context, terminal, out *os.File, mode string) (int, error) {
	path, err := os.Executable()
	if err != nil {
		return 0, fmt.Errorf("find test binary: %w", err)
	}

	status, err := terminaltool.Run(
		ctx,
		terminal,
		out,
		path,
		childArg,
		mode,
		strconv.Itoa(syscall.Getpgrp()),
	)
	if err != nil {
		return status, fmt.Errorf("run test child: %w", err)
	}

	return status, nil
}

func openTerminal(t *testing.T) (*os.File, *os.File) {
	t.Helper()

	master, slave, err := pty.Open()
	check(t, err)
	t.Cleanup(func() { _ = master.Close(); _ = slave.Close() })

	return master, slave
}

func assertLine(t *testing.T, lines *bufio.Reader, want string) {
	t.Helper()

	line, err := lines.ReadString('\n')
	if err != nil || strings.TrimRight(line, "\r\n") != want {
		t.Fatalf("read (%q, %v), want line %q", line, err, want)
	}
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
