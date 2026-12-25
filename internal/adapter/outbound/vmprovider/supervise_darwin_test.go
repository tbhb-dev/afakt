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
	"go.tbhb.dev/afakt/internal/guest/rpc"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// freezer is the guest's end of the connection. While frozen, the guest neither
// reads nor writes, as when its VM doesn't run.
type freezer struct {
	net.Conn

	frozen sync.RWMutex
}

func (f *freezer) Read(data []byte) (int, error) {
	count, err := f.Conn.Read(data)
	f.frozen.RLock()
	defer f.frozen.RUnlock()

	return count, err //nolint:wrapcheck // The transport compares io.EOF itself.
}

func (f *freezer) Write(data []byte) (int, error) {
	f.frozen.RLock()
	defer f.frozen.RUnlock()

	return f.Conn.Write(data) //nolint:wrapcheck // As above.
}

type supervision struct {
	host, guest rpc.Session
	conn        *freezer
	machine     *endingVM
	stopping    *halt
	done        chan error
	mu          sync.Mutex
	log         strings.Builder
}

func (s *supervision) Write(data []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.log.Write(data) //nolint:wrapcheck // It never fails.
}

func (s *supervision) logs() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.log.String()
}

// superviseGuest supervises a guest with the published limit of 16 calls. It
// answers an Exec once finish closes, and anything else at once.
func superviseGuest(t *testing.T, finish <-chan struct{}) *supervision {
	t.Helper()

	local, remote := net.Pipe()
	s := &supervision{
		conn:     &freezer{Conn: remote},
		machine:  &endingVM{exited: make(chan workload.VMExit, 1)},
		stopping: newHalt(),
		done:     make(chan error, 1),
	}

	var hostErr, guestErr error

	s.host, hostErr = rpc.New(local, false)
	s.guest, guestErr = rpc.New(s.conn, true)

	if hostErr != nil || guestErr != nil {
		t.Fatal(hostErr, guestErr)
	}

	t.Cleanup(func() { _ = s.host.Close(); _ = s.guest.Close() })

	go func() {
		_ = s.guest.Serve(func(_ net.Conn, operation string, _ rpc.Request) error {
			if operation == "Exec" {
				<-finish
			}

			return nil
		})
	}()
	go func() { s.done <- supervise(s.machine, rpcSession{s.host}, s.stopping, 100*time.Millisecond, s) }()

	return s
}

// call opens a call, which the host session must allow.
func (s *supervision) call(t *testing.T, operation string) net.Conn {
	t.Helper()

	var empty rpc.Request

	conn, err := s.host.Call(operation, empty, time.Hour)
	if err != nil || conn == nil {
		t.Fatal(err)
	}

	return conn
}

func (s *supervision) running(t *testing.T) {
	t.Helper()

	if len(s.done) != 0 || s.machine.destroyed.Load() {
		t.Fatal("supervision ended the workload")
	}
}

// A guest that pauses for 30 seconds keeps running, and so does its command,
// though a new command connects during the pause. A refused 17th call ends
// nothing either. The log reports the silence once each way.
func TestSupervisePausedGuest(t *testing.T) {
	t.Parallel()

	finish := make(chan struct{})
	s := superviseGuest(t, finish)

	var calls []net.Conn
	for range maxOpens {
		calls = append(calls, s.call(t, "Exec"))
	}

	_, err := rpc.Read(s.call(t, "Health")) // The guest has no 17th slot.
	if err == nil {
		t.Fatal("the guest took a 17th call")
	}

	s.conn.frozen.Lock()

	var empty rpc.Request

	connected := make(chan struct{})

	go func() { // It can fail: the pipe to a frozen guest holds nothing.
		defer close(connected)

		conn, err := s.host.Call("Health", empty, time.Second)
		if err == nil {
			_ = conn.Close()
		}
	}()

	time.Sleep(30 * time.Second)
	s.conn.frozen.Unlock() // First, or a failure here hangs the cleanup.
	s.running(t)
	<-connected
	time.Sleep(time.Second)
	close(finish)

	answered := 0

	for _, conn := range calls {
		_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))

		frame, err := rpc.Read(conn)
		if err == nil && frame.Kind == doneFrame {
			answered++
		}
	}

	s.running(t)
	s.stopping.request(true, discard())

	if <-s.done != nil || answered != maxOpens {
		t.Fatalf("%d of %d calls answered", answered, maxOpens)
	}

	if log := s.logs(); strings.Count(log, "doesn't answer") != 1 ||
		strings.Count(log, "answers again") != 1 {
		t.Fatal(log)
	}
}

// discard is a client that reads and drops a stop's reply.
func discard() net.Conn {
	local, remote := net.Pipe()
	go func() { _, _ = io.Copy(io.Discard, remote) }()

	return local
}

// A guest that closes its end takes its VM with it.
func TestSuperviseClosedGuest(t *testing.T) {
	t.Parallel()

	s := superviseGuest(t, nil)
	_ = s.guest.Close()

	err := <-s.done
	if !errors.Is(err, errEnded) || !errors.Is(err, errGuestClosed) ||
		!s.machine.destroyed.Load() ||
		!strings.Contains(s.logs(), "ending the VM: the guest closed its connection\n") {
		t.Fatalf("%v: %s", err, s.logs())
	}
}

var (
	errGone = errors.New("the guest is gone")
	errFull = errors.New("the disk is full")
)

// standIn is a guest without a protocol.
type standIn struct {
	ended chan struct{}
	save  func(context.Context) error
}

func (s standIn) Ended() <-chan struct{}         { return s.ended }
func (standIn) Err() error                       { return errGone }
func (s standIn) Save(ctx context.Context) error { return s.save(ctx) }

func (standIn) Watch(ctx context.Context, _ time.Duration, _ io.Writer) { <-ctx.Done() }

// guestThat is a guest that lives, and saves its disks as save does.
func guestThat(save func(context.Context) error) standIn {
	return standIn{ended: make(chan struct{}), save: save}
}

func saves(context.Context) error { return nil }

func fails(context.Context) error { return errFull }

func hangs(ctx context.Context) error {
	<-ctx.Done()

	return errors.Join(ctx.Err())
}

// Supervision ends for each of its reasons, and only a save that the guest
// confirmed counts. It returns the reason only if nobody asked for the end.
func TestSuperviseEnds(t *testing.T) {
	t.Parallel()

	const forcing = "forcing vz stop\n"

	for name, test := range map[string]struct {
		save  func(context.Context) error
		end   func(standIn, *endingVM, *halt)
		saved bool
		log   string
		want  string
	}{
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
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			guest := guestThat(test.save)
			vm := &endingVM{exited: make(chan workload.VMExit, 1)}
			stopping := newHalt()

			var log strings.Builder

			test.end(guest, vm, stopping)

			got := ""

			err := supervise(vm, guest, stopping, pingEvery, &log)
			if err != nil {
				got = err.Error()
			}

			if got != test.want || !vm.destroyed.Load() || stopping.saved != test.saved ||
				log.String() != test.log {
				t.Fatalf("%v, saved %v: %s", err, stopping.saved, log.String())
			}
		})
	}
}

// A VM that fails takes its guest along. Whichever shows first, the VM is the reason.
func TestSuperviseNamesTheVM(t *testing.T) {
	t.Parallel()

	for range 20 {
		guest := guestThat(saves)
		vm := &endingVM{exited: make(chan workload.VMExit, 1)}

		close(guest.ended)
		vm.exited <- workload.VMExit{Status: -1, Reason: workload.VMFailed}

		err := supervise(vm, guest, newHalt(), pingEvery, io.Discard)
		if !errors.Is(err, errEnded) || !errors.Is(err, errVMFailed) {
			t.Fatal(err)
		}
	}
}

// Abandoned stream opens return on client hangup or after limit instead of
// blocking behind a silent guest's full open backlog, and late streams close
// unused once the guest answers again.
func TestBridgeDropsAbandonedOpens(t *testing.T) {
	t.Parallel()

	s := superviseGuest(t, nil)
	s.conn.frozen.Lock()

	// Fill yamux's 16 unanswered stream opens, so that further opens block.
	opens := make(chan struct{}, maxOpens)

	var finished, filling sync.WaitGroup
	for range maxOpens + 1 {
		filling.Go(func() {
			remote, openErr := s.host.Open()
			if openErr == nil {
				_ = remote.Close()
			}
		})
	}

	time.Sleep(100 * time.Millisecond)

	const (
		hungUpCount = 24
		shortLimit  = 200 * time.Millisecond
	)

	// bridged returns the client's end of a bridge that waits at most limit.
	bridged := func(limit time.Duration) net.Conn {
		client, server := unixPair(t)

		finished.Go(func() {
			defer func() { _ = server.Close() }()

			bridge(server, s.host, opens, limit)
		})

		return client
	}

	// Hang up 24 clients while sending a frame before closing, mirroring exec.
	for range hungUpCount {
		client := bridged(5 * time.Second)
		_, _ = client.Write([]byte("pending-frame"))
		_ = client.Close()
	}

	// Leave one client open past the limit.
	waiter := bridged(shortLimit)
	t.Cleanup(func() { _ = waiter.Close() })

	start := time.Now()
	finished.Wait() // Each bridge has a limit, so this ends.
	blocked := time.Since(start)

	s.conn.frozen.Unlock()
	filling.Wait()

	if blocked > 2*time.Second {
		t.Fatal("abandoned bridge calls stayed blocked for", blocked)
	}

	// Late streams hold the guest's 16 slots until both ends close them.
	for start = time.Now(); len(opens) > 0 || s.host.NumStreams() > 0; {
		if time.Since(start) > 5*time.Second {
			t.Fatalf("%d streams never closed", s.host.NumStreams())
		}

		time.Sleep(10 * time.Millisecond)
	}

	frame, err := rpc.Read(s.call(t, "Health"))
	if err != nil || frame.Kind != doneFrame {
		t.Fatalf("health after thaw: %v, %v", frame, err)
	}

	s.stopping.request(true, discard())
	<-s.done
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
		"before the sign-in": {ready: never, reply: "Ss"},
		"stuck early":        {ready: never, stuck: true, reply: "Ss", took: abortLimit},
		"unanswered start":   {signedIn: true, ready: never, reply: "Su", took: bootGrace},
		"stuck start": {
			signedIn: true, ready: never, stuck: true, reply: "Su", took: bootGrace + abortLimit,
		},
		"started, saved":   {signedIn: true, ready: time.Second, save: saves, reply: "Ss", took: 2 * time.Second},
		"started, unsaved": {signedIn: true, ready: time.Second, save: fails, reply: "Su", took: time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				room, stopping := newReception(), newHalt()
				vm := &endingVM{exited: make(chan workload.VMExit, 1)}
				local, remote := net.Pipe()
				began := time.Now()

				room.signedIn.Store(test.signedIn)

				go func() { stopping.request(false, local); _ = local.Close() }()

				ended := make(chan error, 1)

				go func() {
					ended <- stopping.see(room, func(ctx context.Context) error {
						booted := time.After(test.ready)

						if test.stuck {
							<-booted
						}

						select {
						case <-ctx.Done():
							return errors.Join(ctx.Err())
						case <-booted:
						}

						close(room.ready)

						return supervise(vm, guestThat(test.save), stopping, pingEvery, io.Discard)
					})
				}()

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

		err = stopping.see(room, func(context.Context) error { time.Sleep(time.Hour); return nil })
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
		"boot":   {},
		"answer": {boots: true},
		"output": {boots: true, answers: true},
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

			if socket, ok := local.(*net.UnixConn); ok && err == nil {
				file, fileErr := socket.File()
				held.ExtraFiles = []*os.File{file}
				// Start makes the socket block, for both processes.
				err = errors.Join(
					fileErr,
					held.Start(),
					unix.SetNonblock(int(file.Fd()), true),
					file.Close(),
				)
			}

			if err != nil {
				t.Fatal(err)
			}

			if room.router = router; test.boots {
				close(room.ready)
			}

			go func() { defer close(served); room.serve(t.Context(), remote) }()

			ctx, cancel := context.WithTimeout(t.Context(), 10*hangupPoll)
			defer cancel()

			var params guestv1.ExecParams

			params.Id, params.Tunnel = randomID(), control.TunnelIDs()
			params.Container, params.Command.Args = new(mainName), []string{"cat"}

			err = control.Call(ctx, local, "exec", params, nil)
			for range 4 {
				if err == nil && test.writes {
					_, err = control.NewStream(local).Write([]byte("input"))
				}
			}

			if (err == nil) != test.answers {
				t.Fatal(err)
			}

			_ = local.Close()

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

			if test.boots {
				<-given
			}
		})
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
