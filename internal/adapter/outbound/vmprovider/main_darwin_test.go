// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

package vmprovider //nolint:testpackage // Exercise the private main process protocol.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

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
		"ends by TERM":          {ends: 0, want: "TERM", after: 0},
		"ends by HUP":           {ends: 0, want: "HUP", after: 0},
		"ends by KILL":          {ends: disconnectGrace, want: "TERM KILL", after: disconnectGrace},
		"terminal ends by KILL": {ends: disconnectGrace, want: "HUP KILL", after: disconnectGrace},
		"outlives KILL":         {ends: never, want: "TERM KILL off", after: disconnectGrace + killLimit},
		"refused at first": {
			takes: 2 * time.Second, want: "TERM TERM TERM", after: 2 * time.Second,
		},
		"always refused": {
			takes: never, after: disconnectGrace + killLimit,
			want: strings.Repeat("TERM ", 10) + strings.Repeat("KILL ", 30) + "off",
		},
		"no answer": {silent: true, want: "TERM KILL off", after: disconnectGrace + killLimit},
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
				first := workload.Signal(strings.Fields(test.want)[0])

				attached.abandon(first, func(signal workload.Signal, deadline time.Time) bool {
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
		exit.keep(over, provider.Folder("one"), func() {})

		got, ended, err := provider.Exited("one")
		if got != code || !ended || err != nil {
			t.Fatalf("exit code %d, %v: %v", got, ended, err)
		}
	}

	over := make(chan struct{})
	close(over)
	newMainExit().keep(over, "/nowhere", func() { t.Error("recorded") })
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

// The VM of a retained workload stops once its command's status is recorded and no
// command has a connection open, never before, and the folder stays. The client of
// a run, with a terminal or without, goes after that and changes nothing.
func TestCommandExitStopsTheVM(t *testing.T) {
	t.Parallel()

	for name, first := range map[string]workload.Signal{
		"without a terminal": workload.Terminate, "with a terminal": workload.Hangup,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) { exitStopsTheVM(t, first) })
		})
	}
}

func exitStopsTheVM(t *testing.T, first workload.Signal) {
	t.Helper()

	provider, _ := localFolder(t)
	dir := provider.Folder("one")
	room, stopping, exit := newReception(), newHalt(), newMainExit()
	vm := &endingVM{exited: make(chan workload.VMExit, 1)}
	over, ended := make(chan struct{}), make(chan error, 1)
	life, lifeEnd := io.Pipe()
	attached, discard := attachClient(life, Client{Remove: false}, stopping)

	router, err := control.NewRouter(guestThat(saves), slog.New(slog.DiscardHandler))
	if err != nil || !attached.start() || os.Chmod(dir, 0o500) != nil { // No record yet.
		t.Fatal(err)
	}

	room.router = router
	close(room.ready)

	local, remote := net.Pipe() // A command whose output isn't out yet.
	go room.serve(t.Context(), remote)
	go exit.keep(over, dir, func() { room.ending.note(0, true) })
	go func() {
		ended <- supervise(vm, guestThat(saves), stopping, room.ending.due, pingEvery, io.Discard)
	}()

	running := func(when string) {
		t.Helper()
		synctest.Wait()

		if vm.destroyed.Load() {
			t.Fatal("the VM stopped", when)
		}
	}

	synctest.Wait() // The command's connection is open.
	exit.report(3)
	_ = local.Close()
	running("before the status was recorded")

	local, remote = net.Pipe()
	go room.serve(t.Context(), remote)

	synctest.Wait()

	err = os.Chmod(dir, privateDir)
	if err != nil {
		t.Fatal(err)
	}

	time.Sleep(2 * followDelay)
	running("with a command's connection open")

	_ = local.Close()

	err = <-ended
	close(over)

	_ = lifeEnd.Close()

	attached.abandon(first, func(workload.Signal, time.Time) bool { return true }, exit.ended)

	status, recorded, readErr := provider.Exited("one")
	if err != nil || !vm.destroyed.Load() || !stopping.saved || status != 3 || !recorded ||
		readErr != nil || discard.Load() || stopping.forced.Err() != nil {
		t.Fatalf("supervise: %v, saved %v, status %d %v %v",
			err, stopping.saved, status, recorded, readErr)
	}
}

// Whatever the order, the VM may stop from the first moment at which the status is
// recorded and no connection is open, and from then on. It never stops before.
func TestEndingDue(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		end := newEnding()
		open, recorded, want := 0, false, false

		for range rapid.IntRange(1, 30).Draw(run, "steps") {
			opened, records := 0, false

			switch rapid.SampledFrom([]string{"open", "close", "record"}).Draw(run, "step") {
			case "open":
				opened = 1
			case "close":
				opened = -min(open, 1)
			default:
				records = true
			}

			end.note(opened, records)
			open, recorded = open+opened, recorded || records
			want = want || recorded && open == 0

			select {
			case <-end.due:
				if !want {
					run.Fatalf("due with %d open, recorded %v", open, recorded)
				}
			default:
				if want {
					run.Fatalf("not due with %d open, recorded %v", open, recorded)
				}
			}
		}
	})
}

// A workload from create may end before create has its first answer. Its folder
// then stays, and create succeeds. A kill and a failed start still remove it.
func TestEndedCommandKeepsItsFolder(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		detached, record, killed, stays bool
	}{
		"its command ended":   {detached: true, record: true, stays: true},
		"the start failed":    {detached: true},
		"a kill":              {detached: true, record: true, killed: true},
		"a run that keeps no": {record: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handle := new(guest)
			handle.dir, handle.detached = t.TempDir(), test.detached
			handle.logPath, handle.done = filepath.Join(handle.dir, "log"), make(chan struct{})
			close(handle.done)

			if test.record {
				err := recordExit(handle.dir, 0)
				if err != nil {
					t.Fatal(err)
				}
			}

			started := handle.ready(t.Context(), time.Minute)
			if test.killed {
				handle.kills.Add(1)
			}

			handle.removeFiles(handle.dir)

			_, err := os.Stat(handle.dir)
			if (started == nil) != (test.detached && test.record) || (err == nil) != test.stays {
				t.Fatalf("start: %v, folder: %v", started, err)
			}

			lost := handle.explain(t.Context(), errGone)
			if strings.Contains(lost.Error(), "command has ended") != test.stays {
				t.Fatal(lost)
			}
		})
	}
}
