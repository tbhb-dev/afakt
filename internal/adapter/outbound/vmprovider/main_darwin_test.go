// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

package vmprovider //nolint:testpackage // Exercise the private main process protocol.

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

func TestMainProcess(t *testing.T) {
	t.Parallel()

	if got := mainProcess(nil); !slices.Equal(got, []string{"sleep", "infinity"}) {
		t.Fatal(got)
	}

	want := []string{"/bin/sh", "-c", gate, "sh", "echo", "-n", "a b"}
	if got := mainProcess([]string{"echo", "-n", "a b"}); !slices.Equal(got, want) {
		t.Fatal(got)
	}
}

// The gate runs in this Mac's sh. The guest's busybox also reads a leading - as
// an option and drops --, but gives 126 rather than 127 for an empty word.
func TestGate(t *testing.T) {
	t.Parallel()

	plain := filepath.Join(t.TempDir(), "plain")

	err := os.WriteFile(plain, nil, privateFile)
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name    string
		command []string
		status  int
		output  string
	}{
		// exec takes these two for options, so create refuses them.
		{name: "leading dash", command: []string{"-x"}, status: 2, output: "invalid option"},
		{name: "separator", command: []string{"--", "echo", "ran"}, status: 0, output: "ran\n"},
		{name: "empty word", command: []string{""}, status: 127, output: "not found"},
		{name: "missing", command: []string{"no-such-command"}, status: 127, output: "not found"},
		{name: "can't execute", command: []string{plain}, status: 126, output: "denied"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			argv := mainProcess(test.command)
			//nolint:gosec // The test chooses every argument.
			shell := exec.CommandContext(t.Context(), argv[0], argv[1:]...)
			shell.Stdin = strings.NewReader("\n")

			out, _ := shell.CombinedOutput()
			if shell.ProcessState.ExitCode() != test.status ||
				!strings.Contains(string(out), test.output) {
				t.Fatal(shell.ProcessState.ExitCode(), string(out))
			}
		})
	}
}

func TestRelease(t *testing.T) {
	t.Parallel()

	host, peer := net.Pipe()

	defer func() { _ = host.Close(); _ = peer.Close() }()

	released := make(chan error, 1)
	go func() { released <- release(host, attachment{}) }()

	line, lineErr := rpc.Read(peer)
	end, endErr := rpc.Read(peer)

	err := <-released
	if err != nil || lineErr != nil || endErr != nil ||
		line.Kind != "stdin" || string(line.Data) != "\n" || end.Kind != "eof" {
		t.Fatal(line, end, err, lineErr, endErr)
	}
}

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
		"ends by TERM":  {ends: 0, want: "TERM", after: 0},
		"ends by KILL":  {ends: disconnectGrace, want: "TERM KILL", after: disconnectGrace},
		"outlives KILL": {ends: never, want: "TERM KILL off", after: disconnectGrace + killLimit},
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

				attached.abandon(func(signal workload.Signal, deadline time.Time) bool {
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

// A guest with 16 open calls refuses the signals of a supervisor, and also the
// request to save, so its machine can still be turned off. It takes a signal once
// a call has ended. The session's timers can't be in a synctest bubble.
func TestDisconnectBusyGuest(t *testing.T) {
	t.Parallel()

	open, finish := make(chan struct{}), make(chan struct{})
	signals := make(chan workload.Signal, 1)
	host := guestSession(t, func(_ net.Conn, operation string, req rpc.Request) error {
		switch operation {
		case "Exec":
			open <- struct{}{}

			<-finish
		case "Signal":
			signals <- req.Signal
		}

		return nil
	})

	for range maxOpens {
		var empty rpc.Request

		_, err := host.Call("Exec", empty, time.Hour)
		if err != nil {
			t.Fatal(err)
		}

		<-open
	}

	send, deadline := sender(host), time.Now().Add(stopLimit)
	if send(workload.Terminate, deadline) || send(workload.Kill, deadline) {
		t.Fatal("a 17th call was taken")
	}

	vm := &endingVM{exited: make(chan workload.VMExit, 1)}
	stopping, done := newHalt(), make(chan error, 1)

	go func() { done <- supervise(vm, rpcSession{host}, stopping, pingEvery, io.Discard) }()

	stopping.stop()

	err := <-done
	if err != nil || !vm.destroyed.Load() || stopping.saved {
		t.Fatalf("machine left on: %v, saved: %v", err, stopping.saved)
	}

	close(finish)

	for !send(workload.Terminate, deadline) {
		if time.Now().After(deadline) {
			t.Fatal("refused after the calls had ended")
		}
	}

	if got := <-signals; got != workload.Terminate {
		t.Fatal(got)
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

					go attached.abandon(takesTerm(t, time.After(test.starts), ended), ended)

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

// guestSession is the host's end of a session with a guest that handle answers.
func guestSession(t *testing.T, handle rpc.Handler) rpc.Session {
	t.Helper()

	near, far := net.Pipe()

	host, hostErr := rpc.New(near, false)
	peer, peerErr := rpc.New(far, true)
	if hostErr != nil || peerErr != nil {
		t.Fatal(hostErr, peerErr)
	}

	t.Cleanup(func() { _ = host.Close(); _ = peer.Close() })

	go func() { _ = peer.Serve(handle) }()

	return host
}

// A call that ends before the process does is made again from where it ended.
func TestFollow(t *testing.T) {
	t.Parallel()

	offsets := make(chan uint64, 2)
	host := guestSession(t, func(conn net.Conn, _ string, req rpc.Request) error {
		offsets <- req.Offset

		if req.Offset == 0 {
			return rpc.Send(conn, rpc.Frame{Kind: "stdout", Data: []byte("a"), Offset: 0})
		}

		return rpc.Send(conn, rpc.Frame{Kind: "exit", Data: []byte("7"), Offset: req.Offset})
	})

	var req rpc.Request

	job, err := host.Call("RunContainer", req, stopLimit)
	if err != nil || job == nil {
		t.Fatal(err)

		return
	}

	status, ended := follow(host, req, job)
	if status != 7 || !ended || <-offsets != 0 || <-offsets != 1 {
		t.Fatal(status, ended)
	}
}

func TestFollowFailsGuest(t *testing.T) {
	t.Parallel()

	host := guestSession(t, func(conn net.Conn, _ string, _ rpc.Request) error {
		return rpc.Send(conn, rpc.Frame{Kind: "exit", Data: []byte("seven"), Offset: 0})
	})

	var req rpc.Request

	job, err := host.Call("RunContainer", req, stopLimit)
	if err != nil || job == nil {
		t.Fatal(err)

		return
	}

	_, known := follow(host, req, job)
	if known || !host.IsClosed() {
		t.Fatal("status taken or session open")
	}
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

// A guest that needs more than a second to set its clock gets the newer time, and
// the start goes on. This one then refuses the next step, which ends the test.
func TestLateClock(t *testing.T) {
	t.Chdir(t.TempDir()) // prepare writes to the workload's folder.

	times := make(chan int64, 3)
	host := guestSession(t, func(_ net.Conn, operation string, req rpc.Request) error {
		if operation != "SyncClock" {
			return workload.ErrUnsupported
		}

		times <- req.Unix

		if len(times) == 1 {
			// ast-grep-ignore: go-testing-024 -- yamux's timers can't be in a synctest bubble.
			time.Sleep(lateClock + lateClock/2)
		}

		return nil
	})

	var plan boot

	ended := make(chan error, 1)

	go func() { ended <- plan.prepare(host, attachment{}) }()

	select {
	case err := <-ended:
		if err == nil || !strings.HasPrefix(err.Error(), errContainer.Error()) {
			t.Fatalf("the start ended at the clock: %v", err)
		}
	case <-time.After(time.Minute):
		t.Fatal("the start hangs")
	}

	if len(times) != 2 {
		t.Fatalf("the guest got the time %d times", len(times))
	}

	if first, second := <-times, <-times; second <= first {
		t.Fatalf("the guest got %d after %d", second, first)
	}
}

// The guest's reason is in the error, and can't fill or command a terminal.
func TestPrepareGivesReason(t *testing.T) {
	t.Chdir(t.TempDir()) // prepare writes to the workload's folder.

	//nolint:err113 // A guest's text.
	reason := errors.New("no /srv\x1b[2J\n" + strings.Repeat("x", 1000))

	const want = `container did not start: "no /srv\x1b[2J\nxxx`

	for _, refused := range []string{"EnsureImage", "RunContainer"} {
		host := guestSession(t, func(_ net.Conn, operation string, _ rpc.Request) error {
			switch operation {
			case refused:
				return reason
			case "Exec":
				return workload.ErrUnsupported // There's no container to enter.
			case "WatchPorts":
				<-t.Context().Done() // It never ends by itself.
			}

			return nil
		})

		var plan boot

		err := plan.prepare(host, attachment{})
		if err == nil || !strings.HasPrefix(err.Error(), want) || len(err.Error()) > 300 {
			t.Errorf("%s: %.99v", refused, err)
		}
	}
}
