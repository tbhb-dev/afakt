// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const interrupt = "INT"

// deaf is a main process that gets signals, and ends only with KILL.
type deaf struct {
	mu    sync.Mutex
	got   []string
	ended chan struct{}
}

func (d *deaf) send(_ context.Context, signal string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.got = append(d.got, signal)
	if signal == signalKill {
		close(d.ended)
	}

	return true
}

func (d *deaf) signals() []string {
	d.mu.Lock()
	defer d.mu.Unlock()

	return slices.Clone(d.got)
}

// startedMain is an attachment whose main process has leave to start, and a
// supervisor that can't signal it until ready is called.
func startedMain() (attachment, *halt, *deaf, func()) {
	claimed := new(atomic.Bool)
	claimed.Store(true)

	stopping, process := newHalt(), &deaf{mu: sync.Mutex{}, got: nil, ended: make(chan struct{})}
	ready := func() {
		end := func(signal string) {
			endProcess(stopping.graceOver, process.send, process.ended, signal)
		}
		stopping.main.Store(&end)
		close(stopping.mainSet)
	}

	return attachment{gone: nil, turnOff: nil, claimed: claimed}, stopping, process, ready
}

func await(t *testing.T, done <-chan struct{}, what string) {
	t.Helper()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("no " + what)
	}
}

// Safety: a later stop sends no second signal. It only brings the KILL nearer.
func TestLaterStopOnlyShortens(t *testing.T) {
	t.Parallel()

	attached, stopping, process, ready := startedMain()
	ready()

	first := make(chan struct{})

	go func() {
		attached.endMain(stopping, interrupt, time.Minute)
		close(first)
	}()

	for deadline := time.Now().Add(10 * time.Second); len(process.signals()) == 0; {
		if time.Now().After(deadline) {
			t.Fatal("no signal")
		}

		time.Sleep(time.Millisecond)
	}

	attached.endMain(stopping, interrupt, time.Minute)

	if stopping.stopped.Err() != nil {
		t.Fatal("a repeated stop turned the machine off while the process runs")
	}

	attached.endMain(stopping, "TERM", 0)
	await(t, first, "end")

	if got := process.signals(); !slices.Equal(got, []string{interrupt, signalKill}) ||
		stopping.stopped.Err() == nil {
		t.Errorf("got the signals %q", got)
	}
}

// Liveness: a stop right after the claim, before the process can take a signal,
// still sends it its signal.
func TestStopWaitsForTheStartingProcess(t *testing.T) {
	t.Parallel()

	attached, stopping, process, ready := startedMain()
	done := make(chan struct{})

	go func() {
		attached.endMain(stopping, interrupt, 100*time.Millisecond)
		close(done)
	}()

	time.Sleep(10 * time.Millisecond)

	if stopping.stopped.Err() != nil {
		t.Fatal("the machine stopped before the process got its signal")
	}

	ready()
	await(t, done, "end")

	if got := process.signals(); !slices.Equal(got, []string{interrupt, signalKill}) {
		t.Errorf("got the signals %q", got)
	}
}

// Liveness: a process that never gets ready doesn't keep the machine past the
// grace.
func TestStopGivesUpOnAStartingProcess(t *testing.T) {
	t.Parallel()

	attached, stopping, process, _ := startedMain()
	attached.endMain(stopping, interrupt, 0)

	if got := process.signals(); len(got) != 0 || stopping.stopped.Err() == nil {
		t.Errorf("got the signals %q", got)
	}
}

// Safety: a process that hasn't started gets no signal and never starts.
func TestStopBeforeTheProcessStarts(t *testing.T) {
	t.Parallel()

	attached, stopping, process, ready := startedMain()
	attached.claimed.Store(false)
	ready()

	attached.endMain(stopping, interrupt, time.Minute)

	if got := process.signals(); len(got) != 0 || attached.start() ||
		stopping.stopped.Err() == nil {
		t.Errorf("got the signals %q", got)
	}
}

// trapping starts a command that exits with 5 at an INT and with 6 at a TERM, and
// returns it once it has set its traps.
func trapping(t *testing.T) *exec.Cmd {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c",
		"trap 'exit 5' INT; trap 'exit 6' TERM; echo ready; while :; do sleep 0.05; done")

	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}

	err = cmd.Start()
	if err != nil {
		t.Fatal(err)
	}

	_, err = bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}

	return cmd
}

// A command that traps INT and TERM gets the signal of its stop, and ends with
// its own status, long before the KILL.
func TestStopReachesACommandThatTrapsTheSignal(t *testing.T) {
	t.Parallel()

	// Windows has no such shell, and can't send a process INT or TERM.
	_, err := os.Stat("/bin/sh")
	if err != nil {
		t.Skip(err)
	}

	for signal, status := range map[string]int{interrupt: 5, signalTerminate: 6} {
		t.Run(signal, func(t *testing.T) {
			t.Parallel()

			cmd, ended := trapping(t), make(chan struct{})

			go func() {
				_ = cmd.Wait()

				close(ended)
			}()

			signals := map[string]os.Signal{
				interrupt: os.Interrupt, signalTerminate: syscall.SIGTERM, signalKill: os.Kill,
			}
			send := func(_ context.Context, name string) bool {
				return cmd.Process.Signal(signals[name]) == nil
			}
			attached, stopping, _, _ := startedMain()
			end := func(name string) { endProcess(stopping.graceOver, send, ended, name) }
			stopping.main.Store(&end)
			close(stopping.mainSet)

			attached.endMain(stopping, signal, time.Minute)
			await(t, ended, "end")

			if got := cmd.ProcessState.ExitCode(); got != status {
				t.Errorf("status %d", got)
			}
		})
	}
}

// The signal of a stop reaches the supervisor as it was asked.
func TestSignalBytes(t *testing.T) {
	t.Parallel()

	for _, signal := range []string{interrupt, signalTerminate, signalHangup} {
		if got := byteSignal(signalByte(workloads.Signal(signal))); got != signal {
			t.Errorf("%s became %s", signal, got)
		}
	}

	if got := byteSignal(signalByte("")); got != signalTerminate {
		t.Errorf("without a signal: %s", got)
	}
}
