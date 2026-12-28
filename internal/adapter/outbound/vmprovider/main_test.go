// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private main process protocol.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const machineEnds = "machine ends"

// The end of the command that waits gets the main process TERM, then KILL. The
// guest gets each one every second until it takes it. A process that outlives
// both ends with its machine.
func TestDisconnect(t *testing.T) {
	t.Parallel()

	const never = time.Hour

	for name, test := range map[string]struct {
		takes, ends time.Duration // When the guest first takes a signal, and what that ends.
		silent      bool
		want        string
		after       time.Duration
	}{
		"ends by TERM":          {0, 0, false, "TERM", 0},
		"ends by HUP":           {0, 0, false, "HUP", 0},
		"ends by KILL":          {0, disconnectGrace, false, "TERM KILL", disconnectGrace},
		"terminal ends by KILL": {0, disconnectGrace, false, "HUP KILL", disconnectGrace},
		"outlives KILL":         {0, never, false, "TERM KILL off", disconnectGrace + killLimit},
		"refused at first": {
			2 * time.Second, 0, false, strings.Repeat("TERM ", 2) + "TERM", 2 * time.Second,
		},
		"always refused": {
			never, 0, false, strings.Repeat("TERM ", 10) + strings.Repeat("KILL ", 30) + "off",
			disconnectGrace + killLimit,
		},
		"no answer": {0, 0, true, "TERM KILL off", disconnectGrace + killLimit},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				sent := make(chan string, 64)
				life, lifeEnd := io.Pipe()
				ended := make(chan struct{})
				attached := attach(life, func() { t.Error("discarded") }, func() { sent <- "off" })
				attached.start()

				_ = lifeEnd.Close()
				start := time.Now()
				first := workload.Signal(strings.Fields(test.want)[0])

				attached.abandon(
					first,
					disconnectSender(sent, ended, start, test.takes, test.ends, test.silent),
					ended,
				)

				took := time.Since(start)

				time.Sleep(time.Minute) // Whatever still tries has given up by then.
				synctest.Wait()
				close(sent)

				var got []string
				for signal := range sent {
					got = append(got, signal)
				}

				if strings.Join(got, " ") != test.want || took != test.after {
					t.Fatalf("%v after %v", got, took)
				}
			})
		})
	}
}

func disconnectSender(
	sent chan<- string,
	ended chan<- struct{},
	start time.Time,
	takes, ends time.Duration,
	silent bool,
) sendFunc {
	return func(signal workload.Signal, deadline time.Time) bool {
		sent <- string(signal)

		if silent {
			time.Sleep(time.Until(deadline))
		}

		if silent || time.Since(start) < takes {
			return false
		}

		if time.Since(start) >= ends {
			close(ended)
		}

		return true
	}
}

// takesTerm sends to a guest that takes a signal once its main process has started,
// which ends the process.
func takesTerm(t *testing.T, starts <-chan time.Time, report func(int)) sendFunc {
	t.Helper()

	return func(signal workload.Signal, deadline time.Time) bool {
		select {
		case <-starts:
			if signal != workload.Terminate {
				t.Errorf("signal %s", signal)
			}

			report(0)

			return true
		case <-time.After(time.Until(deadline)):
			return false
		}
	}
}

// A command that goes before its main process starts leaves nothing to start. If it
// goes later, the process gets its signal once it runs, and a start that hangs ends
// with the machine. Only --rm deletes the disks of a workload that may have run.
func TestAbandonedRun(t *testing.T) {
	t.Parallel()

	const never = time.Hour

	for name, test := range map[string]struct {
		starts  time.Duration // Zero is before the command goes.
		early   bool          // The command goes before it could start anything.
		stopped time.Duration // When the machine ends.
	}{
		"before the start":     {starts: 0, early: true, stopped: 0},
		"during a slow start":  {starts: disconnectGrace / 2, early: false, stopped: disconnectGrace / 2},
		"after the start":      {starts: 0, early: false, stopped: 0},
		"during a stuck start": {starts: never, early: false, stopped: disconnectGrace + killLimit},
	} {
		for _, remove := range []bool{true, false} {
			t.Run(fmt.Sprint(name, ", --rm ", remove), func(t *testing.T) {
				t.Parallel()
				synctest.Test(t, func(t *testing.T) {
					life, lifeEnd := io.Pipe()
					stopping, exit, over := newHalt(), newMainExit(), make(chan struct{})
					attached, discard := attachClient(life, Client{Remove: remove}, stopping)
					started := !test.early && attached.start()
					began := time.Now()
					dir := t.TempDir()

					go func() { _ = exit.keep(over, dir) }()
					go stopAfterExit(exit.tried, over, attached.gone, stopping.stop)

					go attached.abandon(
						workload.Terminate,
						takesTerm(t, time.After(test.starts), exit.report),
						exit.ended,
					)

					_ = lifeEnd.Close()

					took := awaitTestStop(stopping.stopped, began, never)

					close(over)

					synctest.Wait()

					wantCleanup := remove || test.early

					if took != test.stopped || started == test.early || attached.start() ||
						discard.Load() != wantCleanup || (stopping.forced.Err() != nil) != test.early {
						t.Fatalf("stopped after %v, want %v, started %v, delete %v, forced %v",
							took, test.stopped, started, discard.Load(), stopping.forced.Err())
					}

					time.Sleep(never) // Whatever still waits has given up by then.
				})
			})
		}
	}
}

func awaitTestStop(ctx context.Context, began time.Time, limit time.Duration) time.Duration {
	select {
	case <-ctx.Done():
	case <-time.After(limit):
	}

	return time.Since(began)
}

// silentGuest notes a signal, and never answers.
type silentGuest struct {
	standIn

	sent chan guestv1.SignalParams
}

func (g silentGuest) Signal(
	ctx context.Context, params guestv1.SignalParams,
) (guestv1.SignalResult, error) {
	g.sent <- params

	<-ctx.Done()

	return guestv1.SignalResult{}, errors.Join(ctx.Err())
}

// A signal goes to the main process's container, and has a time limit.
func TestSender(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		guest := silentGuest{guestThat(saves), make(chan guestv1.SignalParams, 1)}
		began := time.Now()
		taken := sender(guest)(workload.Kill, began.Add(killLimit))
		params := <-guest.sent

		if taken || time.Since(began) != killLimit || !isMainKill(params) {
			t.Fatalf("taken %v after %v: %+v", taken, time.Since(began), params)
		}
	})
}

// An exit code that has come by the end of the session is kept, always.
func TestMainExit(t *testing.T) {
	t.Parallel()

	provider, _ := localFolder(t)

	for code := range 100 {
		exit, over := newMainExit(), make(chan struct{})
		exit.report(code)
		close(over)

		keepErr := exit.keep(over, provider.Folder("one"))

		got, ended, err := provider.Exited("one")
		if got != code || !ended || errors.Join(keepErr, err) != nil {
			t.Fatalf("exit code %d, %v: %v, %v", got, ended, keepErr, err)
		}
	}

	over := make(chan struct{})
	close(over)

	err := newMainExit().keep(over, "/nowhere")
	if err != nil {
		t.Fatalf("without a code: %v", err)
	}
}

// A status that can't be written is written once there's space again. If the
// machine ends first, one last try is left. After that, the status is unknown.
func TestKeepExit(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		"space again": "one exited 3 ;", machineEnds: "one lost - ;",
		"space at the end": "one exited 3 ;",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				provider, end := localFolder(t)
				dir := provider.Folder("one")
				kept, ended, tried := make(chan struct{}), make(chan struct{}), make(chan struct{})

				allow := func(mode os.FileMode) {
					err := os.Chmod(dir, mode)
					if err != nil {
						t.Fatal(err)
					}
				}

				allow(0o500) // Stands for a Mac without space on its disk.

				var keepErr error

				go func() { defer close(kept); keepErr = keepExit(ended, dir, 3, tried) }()

				<-tried

				finishExitRetry(t, name, kept, ended, allow)

				<-kept
				allow(privateDir) // For the cleanup too.

				if (Status(keepErr) == unrecorded) != (name == machineEnds) {
					t.Errorf("the record's error: %v", keepErr)
				}

				if name == machineEnds {
					end()
				}

				found, _, err := provider.List()
				if got := summarize(found); err != nil || got != want {
					t.Fatalf("list: %q, %v", got, err)
				}

				checkView(t, provider, want)
			})
		})
	}
}

func finishExitRetry(
	t *testing.T, name string, kept <-chan struct{}, ended chan<- struct{}, allow func(os.FileMode),
) {
	t.Helper()
	time.Sleep(time.Minute)

	select {
	case <-kept:
		t.Error("gave up")
	default:
	}

	if name != machineEnds {
		allow(privateDir)
	}

	if name != "space again" {
		close(ended)
	}
}
