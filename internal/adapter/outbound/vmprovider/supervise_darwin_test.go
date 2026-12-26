// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

package vmprovider //nolint:testpackage // Exercise private supervision.

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/sys/unix"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/domain/workload"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

var (
	errGone = errors.New("the guest is gone")
	errFull = errors.New("the disk is full")
)

// standIn is a guest without a protocol.
type standIn struct {
	control.Backend

	ended chan struct{}
	save  func(context.Context) error
}

func (s standIn) Ended() <-chan struct{}         { return s.ended }
func (standIn) Err() error                       { return errGone }
func (s standIn) Save(ctx context.Context) error { return s.save(ctx) }

func (standIn) Watch(ctx context.Context, _ time.Duration, _ io.Writer) { <-ctx.Done() }

// guestThat is a guest that lives, and saves its disks as save does.
func guestThat(save func(context.Context) error) standIn {
	return standIn{Backend: nil, ended: make(chan struct{}), save: save}
}

func saves(context.Context) error { return nil }

func fails(context.Context) error { return errFull }

func hangs(ctx context.Context) error {
	<-ctx.Done()

	return errors.Join(ctx.Err())
}

type superviseCase struct {
	save  func(context.Context) error
	end   func(standIn, *endingVM, *halt)
	saved bool
	log   string
	want  string
}

func superviseCases() map[string]superviseCase {
	const forcing = "forcing vz stop\n"

	return map[string]superviseCase{
		"a save that works": {
			saves, func(_ standIn, _ *endingVM, h *halt) { h.stop() }, true,
			forcing, "",
		},
		"a save that fails": {
			fails, func(_ standIn, _ *endingVM, h *halt) { h.stop() }, false,
			"save: the disk is full\n" + forcing, "",
		},
		"a kill": {
			saves, func(_ standIn, _ *endingVM, h *halt) { h.request(true, nil) }, false,
			forcing, "",
		},
		"a kill during a save": {
			hangs, func(_ standIn, _ *endingVM, h *halt) {
				h.stop()
				time.AfterFunc(100*time.Millisecond, h.force)
			}, false,
			forcing, "",
		},
		"the guest goes away": {
			saves, func(guest standIn, _ *endingVM, _ *halt) { close(guest.ended) }, false,
			"ending the VM: the guest is gone\n" + forcing,
			"the workload ended: the guest is gone",
		},
		"the VM ends": {
			saves, func(_ standIn, vm *endingVM, _ *halt) {
				vm.exited <- workload.VMExit{Status: 0, Reason: workload.VMStopped}
			}, false,
			"ending the VM: the VM ended by itself\n",
			"the workload ended: the VM ended by itself",
		},
	}
}

// Supervision ends for each of its reasons, and only a save that the guest
// confirmed counts. It returns the reason only if nobody asked for the end.
func TestSuperviseEnds(t *testing.T) {
	t.Parallel()

	for name, test := range superviseCases() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			guest := guestThat(test.save)
			machine := newEndingVM()
			stopping := newHalt()

			var log strings.Builder

			test.end(guest, machine, stopping)

			err := supervise(machine, guest, stopping, pingEvery, &log)
			checkSuperviseEnd(t, err, machine, stopping.saved, log.String(), test)
		})
	}
}

func TestMainExitStopsVM(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		attached, stalled, unwritable bool
		wait                          time.Duration
	}{
		"unattached":  {},
		"drained":     {attached: true, wait: time.Second},
		"stalled":     {attached: true, stalled: true, wait: mainOutputLimit},
		"write fails": {unwritable: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				dir := t.TempDir()
				if test.unwritable {
					if err := os.Mkdir(dir+"/"+exitedRecord+".new", privateDir); err != nil {
						t.Fatal(err)
					}
				}

				var output chan struct{}
				if test.attached {
					output = make(chan struct{})
				}

				main, over, stopping := newMainExit(), make(chan struct{}), newHalt()
				defer close(over)
				defer stopping.stop()
				vm := &endingVM{exited: make(chan workload.VMExit, 1)}
				began := time.Now()
				guest := guestThat(func(context.Context) error {
					code, ended, err := readExit(dir)
					if vm.destroyed.Load() || ended == test.unwritable ||
						(ended && code != 7) || err != nil || time.Since(began) != test.wait {
						t.Errorf("save after %v: exit %d, %v, %v, VM destroyed %v",
							time.Since(began), code, ended, err, vm.destroyed.Load())
					}
					vm.exited <- workload.VMExit{Status: 0, Reason: workload.VMStopped}

					return nil
				})
				done := make(chan error, 1)
				go main.keep(over, dir)
				go stopAfterExit(main.tried, over, output, stopping.stop)
				go func() { done <- supervise(vm, guest, stopping, pingEvery, io.Discard) }()
				synctest.Wait()
				if stopping.stopped.Err() != nil {
					t.Fatal("stopped without an exit report")
				}

				main.report(7)
				if test.attached && !test.stalled {
					time.Sleep(test.wait)
					close(output)
				}

				select {
				case err := <-done:
					destroyed := vm.destroyed.Load()
					if err != nil || !destroyed || !stopping.saved {
						t.Fatalf(
							"shutdown: %v, destroyed %v, saved %v",
							err,
							destroyed,
							stopping.saved,
						)
					}
				case <-time.After(test.wait + powerLimit):
					t.Fatal("the VM stayed up after the main process exited")
				}
			})
		})
	}
}

func checkSuperviseEnd(
	t *testing.T, err error, machine *endingVM, saved bool, log string, test superviseCase,
) {
	t.Helper()

	got := ""
	if err != nil {
		got = err.Error()
	}

	if got != test.want || !machine.destroyed.Load() || saved != test.saved || log != test.log {
		t.Fatalf("%v, saved %v: %s", err, saved, log)
	}
}

func newEndingVM() *endingVM {
	machine := new(endingVM)
	machine.exited = make(chan workload.VMExit, 1)

	return machine
}

// A VM that fails takes its guest along. Whichever shows first, the VM is the reason.
func TestSuperviseNamesTheVM(t *testing.T) {
	t.Parallel()

	for range 20 {
		guest := guestThat(saves)
		machine := newEndingVM()

		close(guest.ended)

		machine.exited <- workload.VMExit{Status: -1, Reason: workload.VMFailed}

		err := supervise(machine, guest, newHalt(), pingEvery, io.Discard)
		if !errors.Is(err, errEnded) || !errors.Is(err, errVMFailed) {
			t.Fatal(err)
		}
	}
}

// A stop during the boot counts as saved only if no user code can have run, or once
// the guest has saved. The caller always gets its answer in time.
func TestStopDuringBoot(t *testing.T) {
	t.Parallel()

	const never = time.Hour

	for name, test := range map[string]struct {
		signedIn bool
		ready    time.Duration // When the guest has started its container.
		save     func(context.Context) error
		stuck    bool // The boot can't be canceled.
		reply    string
		took     time.Duration
	}{
		"before the sign-in": {false, never, nil, false, "Ss", 0},
		"stuck early":        {false, never, nil, true, "Ss", abortLimit},
		"unanswered start":   {true, never, nil, false, "Su", bootGrace},
		"stuck start": {
			true, never, nil, true, "Su", bootGrace + abortLimit,
		},
		"started, saved":   {true, time.Second, saves, false, "Ss", 2 * time.Second},
		"started, unsaved": {true, time.Second, fails, false, "Su", time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				room, stopping := newReception(), newHalt()
				machine := newEndingVM()
				local, remote := net.Pipe()
				began := time.Now()

				room.signedIn.Store(test.signedIn)

				go func() { stopping.request(false, local); _ = local.Close() }()

				ended := make(chan error, 1)

				run := testBoot(room, test.ready, test.stuck, func() error {
					return supervise(machine, guestThat(test.save), stopping, pingEvery, io.Discard)
				})
				go func() { ended <- stopping.see(room, run) }()

				reply, _ := io.ReadAll(remote)
				err := <-ended

				if took := time.Since(
					began,
				); string(reply) != test.reply || err != nil ||
					took != test.took {
					t.Fatalf("reply %q after %v: %v", reply, took, err)
				}

				time.Sleep(never) // For a boot that's stuck.
			})
		})
	}
}

func testBoot(
	room *reception,
	ready time.Duration,
	stuck bool,
	supervise func() error,
) func(context.Context) error {
	return func(ctx context.Context) error {
		booted := time.After(ready)

		if stuck {
			<-booted
		}

		select {
		case <-ctx.Done():
			return errors.Join(ctx.Err())
		case <-booted:
		}

		close(room.ready)

		return supervise()
	}
}

// A boot that fails says why, also if a stop comes too late for it. A forced stop
// doesn't wait for a start that hangs.
func TestBootFails(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		err := newHalt().see(newReception(), func(context.Context) error { return errFull })
		if !errors.Is(err, errFull) {
			t.Error(err)
		}

		stopping, room, began := newHalt(), newReception(), time.Now()
		room.signedIn.Store(true)
		stopping.request(true, nil)

		err = stopping.see(room, func(context.Context) error {
			time.Sleep(time.Hour)

			return nil
		})
		if err != nil || stopping.saved || time.Since(began) != abortLimit {
			t.Errorf("a forced stop took %v: %v", time.Since(began), err)
		}

		time.Sleep(time.Hour) // For the boot that hangs.
	})
}

// stuckGuest waits forever at one place of an exec: for its answer, for output, or
// for the command to read its input.
type stuckGuest struct {
	control.Backend

	answers bool
	given   chan struct{} // Closes when the streams have been given up.
	give    func()        // Closes given, once.
}

//nolint:ireturn // It implements control.Backend.
func (g stuckGuest) Exec(
	ctx context.Context, params guestv1.ExecParams,
) (guestv1.ExecResult, control.Tunnel, error) {
	if !g.answers {
		<-ctx.Done()
		g.give()
	}

	return guestv1.ExecResult{ExecId: params.Id, Started: true}, g, errors.Join(ctx.Err())
}

func (g stuckGuest) ReadFrame() (shared.Frame, error) {
	<-g.given

	return shared.Frame{}, io.EOF
}

func (g stuckGuest) WriteFrame(shared.Frame) error {
	<-g.given

	return io.EOF
}

func (g stuckGuest) Close() error {
	g.give()

	return nil
}

// A client that's killed gives up its request, wherever the supervisor waits. The
// router itself doesn't see it go. Another process holds the client's end.
func TestKilledClient(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct{ boots, answers, writes bool }{
		"boot":   {boots: false, answers: false, writes: false},
		"answer": {boots: true, answers: false, writes: false},
		"output": {boots: true, answers: true, writes: false},
		"input":  {boots: true, answers: true, writes: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			local, remote := unixPair(t)
			held := exec.CommandContext(t.Context(), "/bin/sleep", "60")
			given := make(chan struct{})
			guest := stuckGuest{nil, test.answers, given, sync.OnceFunc(func() { close(given) })}
			room, served := newReception(), make(chan struct{})

			router, err := control.NewRouter(guest, slog.New(slog.DiscardHandler))
			if err != nil {
				t.Fatal(err)
			}

			holdPeer(t, held, local)

			room.router = router

			if test.boots {
				close(room.ready)
			}

			go func() { defer close(served); room.serve(t.Context(), remote) }()

			ctx, cancel := context.WithTimeout(t.Context(), 10*hangupPoll)
			defer cancel()

			var params guestv1.ExecParams

			params.Id, params.Tunnel = randomID(), control.TunnelIDs()
			params.Container, params.Command.Args = new(mainName), []string{"cat"}

			checkExecOnHeldPeer(ctx, t, local, params, test.writes, test.answers)

			_ = local.Close()

			checkHeldPeer(t, held, served)

			if test.boots {
				<-given
			}
		})
	}
}

func holdPeer(t *testing.T, held *exec.Cmd, local net.Conn) {
	t.Helper()

	socket, ok := local.(*net.UnixConn)
	if !ok {
		t.Fatal("the peer is not a Unix socket")
	}

	file, err := socket.File()
	if err != nil {
		t.Fatal(err)
	}

	held.ExtraFiles = []*os.File{file}
	// Start makes the socket block, for both processes.
	err = errors.Join(held.Start(), unix.SetNonblock(int(file.Fd()), true), file.Close())
	if err != nil {
		t.Fatal(err)
	}
}

func checkExecOnHeldPeer(
	ctx context.Context,
	t *testing.T,
	local net.Conn,
	params guestv1.ExecParams,
	writes, answers bool,
) {
	t.Helper()

	err := control.Call(ctx, local, "exec", params, nil)
	for range 4 {
		if err == nil && writes {
			_, err = control.NewStream(local).Write([]byte("input"))
		}
	}

	if (err == nil) != answers {
		t.Fatal(err)
	}
}

func checkHeldPeer(t *testing.T, held *exec.Cmd, served <-chan struct{}) {
	t.Helper()

	select {
	case <-served:
		t.Fatal("given up while the client lives")
	case <-time.After(10 * hangupPoll):
	}

	_ = held.Process.Kill()
	_ = held.Wait()

	select {
	case <-served:
	case <-time.After(stopLimit):
		t.Fatal("the request goes on")
	}
}

// unixPair returns two connected Unix sockets, which report a hangup.
func unixPair(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()

	// A child that another test starts meanwhile must not keep a copy open.
	syscall.ForkLock.RLock()

	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err == nil {
		unix.CloseOnExec(fds[0])
		unix.CloseOnExec(fds[1])
	}

	syscall.ForkLock.RUnlock()

	if err != nil {
		t.Fatal(err)
	}

	var ends [2]net.Conn

	for i, fd := range fds {
		file := os.NewFile(uintptr(fd), "socket")
		ends[i], err = net.FileConn(file) // It takes a copy of the descriptor.
		_ = file.Close()

		if err != nil {
			t.Fatal(err)
		}
	}

	return ends[0], ends[1]
}
