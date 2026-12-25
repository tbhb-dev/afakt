// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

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

// The end of the command that waits gets the main process TERM, then KILL. The
// guest gets each one every second until it takes it. A process that outlives
// both ends with its machine.
func TestDisconnect(t *testing.T) {
	t.Parallel()

	const never = time.Hour

	for name, test := range map[string]struct {
		first       workload.Signal
		takes, ends time.Duration // When the guest first takes a signal, and what that ends.
		silent      bool
		want        string
		after       time.Duration
	}{
		"ends by TERM": {first: workload.Terminate, ends: 0, want: "TERM", after: 0},
		"ends by HUP":  {first: workload.Hangup, ends: 0, want: "HUP", after: 0},
		"ends by KILL": {
			first: workload.Terminate, ends: disconnectGrace,
			want: "TERM KILL", after: disconnectGrace,
		},
		"terminal ends by KILL": {
			first: workload.Hangup, ends: disconnectGrace,
			want: "HUP KILL", after: disconnectGrace,
		},
		"outlives KILL": {
			first: workload.Terminate, ends: never,
			want: "TERM KILL off", after: disconnectGrace + killLimit,
		},
		"refused at first": {
			first: workload.Terminate, takes: 2 * time.Second,
			want: "TERM TERM TERM", after: 2 * time.Second,
		},
		"always refused": {
			first: workload.Terminate, takes: never, after: disconnectGrace + killLimit,
			want: strings.Repeat("TERM ", 10) + strings.Repeat("KILL ", 30) + "off",
		},
		"no answer": {
			first: workload.Terminate, silent: true,
			want: "TERM KILL off", after: disconnectGrace + killLimit,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				sent := make(chan string, 64)
				life, lifeEnd := io.Pipe()
				removed, ended := false, make(chan struct{})
				attached := attach(life, func() { t.Error("discarded") },
					func() { removed = true }, func() { sent <- "off" })
				attached.start()

				_ = lifeEnd.Close()
				start := time.Now()

				attached.abandon(test.first, func(signal workload.Signal, deadline time.Time) bool {
					sent <- string(signal)

					if test.silent {
						time.Sleep(time.Until(deadline))
					}

					if test.silent || time.Since(start) < test.takes {
						return false
					}

					if time.Since(start) >= test.ends {
						close(ended)
					}

					return true
				}, ended)

				took := time.Since(start)

				time.Sleep(time.Minute) // Whatever still tries has given up by then.
				synctest.Wait()
				close(sent)

				var got []string
				for signal := range sent {
					got = append(got, signal)
				}

				if strings.Join(got, " ") != test.want || took != test.after || !removed {
					t.Fatalf("%v after %v, removed: %v", got, took, removed)
				}
			})
		})
	}
}

// takesTerm sends to a guest that takes a signal once its main process has started,
// which ends the process.
func takesTerm(t *testing.T, starts <-chan time.Time, ended chan struct{}) sendFunc {
	t.Helper()

	return func(signal workload.Signal, deadline time.Time) bool {
		select {
		case <-starts:
			if signal != workload.Terminate {
				t.Errorf("signal %s", signal)
			}

			close(ended)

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
		stopped time.Duration // When the machine ends without --rm.
	}{
		"before the start":     {early: true, stopped: 0},
		"during a slow start":  {starts: disconnectGrace / 2, stopped: never},
		"after the start":      {starts: 0, stopped: never},
		"during a stuck start": {starts: never, stopped: disconnectGrace + killLimit},
	} {
		for _, remove := range []bool{true, false} {
			t.Run(fmt.Sprint(name, ", --rm ", remove), func(t *testing.T) {
				t.Parallel()
				synctest.Test(t, func(t *testing.T) {
					life, lifeEnd := io.Pipe()
					stopping, ended := newHalt(), make(chan struct{})
					attached, discard := attachClient(life, Client{Remove: remove}, stopping)
					started := !test.early && attached.start()
					want, began := test.stopped, time.Now()

					if remove && test.stopped == never {
						want = test.starts
					}

					go attached.abandon(
						workload.Terminate,
						takesTerm(t, time.After(test.starts), ended),
						ended,
					)

					_ = lifeEnd.Close()

					select {
					case <-stopping.stopped.Done():
					case <-time.After(never):
					}

					took := time.Since(began)

					synctest.Wait()

					if took != want || started == test.early || attached.start() ||
						discard.Load() != (remove || test.early) ||
						(stopping.forced.Err() != nil) != (remove || test.early) {
						t.Fatalf("stopped after %v, want %v, started %v, delete %v, forced %v",
							took, want, started, discard.Load(), stopping.forced.Err())
					}

					time.Sleep(never) // Whatever still waits has given up by then.
				})
			})
		}
	}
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

		if taken || time.Since(began) != killLimit || params.Signal != "KILL" ||
			params.Container == nil || *params.Container != mainName {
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
		exit.keep(over, provider.Folder("one"))

		got, ended, err := provider.Exited("one")
		if got != code || !ended || err != nil {
			t.Fatalf("exit code %d, %v: %v", got, ended, err)
		}
	}

	over := make(chan struct{})
	close(over)
	newMainExit().keep(over, "/nowhere") // It returns without a code.
}

// A status that can't be written is written once there's space again. If the
// machine ends first, one last try is left. After that, the status is unknown.
func TestKeepExit(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		"space again": "one exited 3 ;", "machine ends": "one lost - ;",
		"space at the end": "one exited 3 ;",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				provider, end := localFolder(t)
				dir := provider.Folder("one")
				kept, ended := make(chan struct{}), make(chan struct{})

				allow := func(mode os.FileMode) {
					err := os.Chmod(dir, mode)
					if err != nil {
						t.Fatal(err)
					}
				}

				allow(0o500) // Stands for a Mac without space on its disk.

				go func() { defer close(kept); keepExit(ended, dir, 3) }()

				time.Sleep(time.Minute)

				select {
				case <-kept:
					t.Error("gave up")
				default:
				}

				if name != "machine ends" {
					allow(privateDir)
				}

				if name != "space again" {
					close(ended)
				}

				<-kept
				allow(privateDir) // For the cleanup too.

				if name == "machine ends" {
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
