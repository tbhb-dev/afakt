// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package signals_test

import (
	"context"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/signals"
)

const (
	programEnv = "AFAKT_TEST_SIGNALS"
	limit      = 10 * time.Second
)

// child runs the test in a process of its own, because its signals reach the whole
// process. There, it returns true. The shell can prepare how the process starts.
func child(t *testing.T, prepare string) bool {
	t.Helper()

	if os.Getenv(programEnv) != "" {
		return true
	}

	command := exec.CommandContext(t.Context(), "/bin/sh")
	command.Env = append(os.Environ(), programEnv+"="+os.Args[0], "AFAKT_TEST_NAME=^"+t.Name()+"$")
	command.Stdin = strings.NewReader(prepare +
		`; exec "$AFAKT_TEST_SIGNALS" "-test.run=$AFAKT_TEST_NAME" -test.timeout=1m`)

	output, err := command.CombinedOutput()
	if err != nil {
		t.Errorf("%v: %s", err, output)
	}

	return false
}

func raise(t *testing.T, sig os.Signal) {
	t.Helper()

	self, err := os.FindProcess(os.Getpid())
	if err == nil {
		err = self.Signal(sig)
	}

	if err != nil {
		t.Fatal(err)
	}
}

func arrive[T comparable](t *testing.T, signals <-chan T, want T) {
	t.Helper()

	select {
	case got := <-signals:
		if got != want {
			t.Errorf("got %v, want %v", got, want)
		}
	case <-time.After(limit):
		t.Fatalf("%v didn't arrive", want)
	}
}

func TestSignals(t *testing.T) {
	t.Parallel()

	if !child(t, ":") {
		return
	}

	driver := signals.Driver{}

	interrupts, ignore := driver.Interrupts()
	// Both fit, before anyone reads one.
	raise(t, os.Interrupt)
	arriveLater(t, interrupts, 1)
	raise(t, syscall.SIGTERM)
	arriveLater(t, interrupts, 2)
	arrive(t, interrupts, "INT")
	arrive(t, interrupts, "TERM")

	quits, stop := driver.Quit()

	raise(t, syscall.SIGQUIT)
	arrive(t, quits, os.Signal(syscall.SIGQUIT))
	stop()

	if sig, open := <-quits; open {
		t.Errorf("after the end, %v arrived", sig)
	}

	ctx, cancel, heard := driver.Hangup(t.Context())
	if ctx == nil || !heard || ctx.Err() != nil {
		t.Fatalf("before SIGHUP: %v, heard %t", ctx, heard)

		return
	}

	defer cancel()

	raise(t, syscall.SIGHUP)

	select {
	case <-ctx.Done():
	case <-time.After(limit):
		t.Error("SIGHUP doesn't cancel the context")
	}

	if t.Context().Err() != nil || len(interrupts) != 0 {
		t.Error("SIGHUP reaches more than its context")
	}

	ignore()
}

// arriveLater waits until count signals are in the channel.
func arriveLater[T any](t *testing.T, signals <-chan T, count int) {
	t.Helper()

	for start := time.Now(); len(signals) < count; {
		if time.Since(start) > limit {
			t.Fatalf("%d of %d signals arrived", len(signals), count)
		}

		<-time.After(time.Millisecond) // Reading one would make room for the next.
	}
}

func TestHangupIgnored(t *testing.T) {
	t.Parallel()

	// As nohup does, which can fail on macOS without a terminal.
	if !child(t, `trap "" HUP`) {
		return
	}

	parent, end := context.WithCancel(t.Context())
	defer end()

	ctx, cancel, heard := signals.Driver{}.Hangup(parent)
	// A subscription would take the signal from here on, and could still be slow to cancel.
	if !signal.Ignored(syscall.SIGHUP) {
		t.Error("the program doesn't ignore SIGHUP anymore")
	}

	raise(t, syscall.SIGHUP)

	if ctx == nil || heard || ctx.Err() != nil {
		t.Fatalf("an ignored SIGHUP: %v, heard %t", ctx, heard)

		return
	}

	defer cancel()

	end()

	if ctx.Err() == nil {
		t.Error("the end of the parent doesn't cancel the context")
	}
}

// A stop returns at once, with nothing caught and with a full channel.
func TestInterruptsStop(t *testing.T) {
	t.Parallel()

	if !child(t, ":") {
		return
	}

	driver := signals.Driver{}

	_, ignore := driver.Interrupts()
	ignore()

	interrupts, ignore := driver.Interrupts()
	kept, keep := driver.Interrupts() // Another one keeps a third INT from ending the test.

	defer keep()

	// Equal signals that wait together can arrive as one.
	raise(t, os.Interrupt)
	arriveLater(t, interrupts, 1)
	raise(t, syscall.SIGTERM)
	arriveLater(t, interrupts, 2)
	arrive(t, kept, signals.Interrupt) // Reading these two makes room for the third.
	arrive(t, kept, signals.Terminate)
	raise(t, os.Interrupt)
	ignore()
	// The signal can be late. Once nobody listens, it ends the program.
	arrive(t, kept, signals.Interrupt)
}
