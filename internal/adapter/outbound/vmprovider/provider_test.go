// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private supervisor protocol.

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
	"go.tbhb.dev/afakt/internal/support/files"
)

// Each of these is refused before anything reaches a supervisor.
func TestEarlyRefusals(t *testing.T) {
	t.Parallel()

	handle, plan, provider := new(guest), new(boot), new(Provider)

	// Nothing can be made under a device.
	handle.logPath, plan.Socket = "/dev/null/log", "/dev/null/a/control"
	provider.Sockets = strings.Repeat("x", maxSocketPath)

	_, logErr := handle.openSupervisorLog()
	_, listenErr := plan.listen(nil)
	deep := provider.CheckControlPath()

	if logErr == nil || listenErr == nil || !errors.Is(deep, os.ErrInvalid) {
		t.Fatal(logErr, listenErr, deep)
	}
}

func TestSignalRetriesUnregisteredProcess(t *testing.T) {
	// Keep the socket path below the Unix address limit under Bazel.
	t.Setenv("TMPDIR", "/tmp")
	dir := t.TempDir()
	addr := &net.UnixAddr{Name: filepath.Join(dir, "control"), Net: unixNet}

	listener, err := net.ListenUnix(unixNet, addr)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = listener.Close() }()

	handle := new(guest)
	handle.dir, handle.done, handle.key = dir, make(chan struct{}), make([]byte, control.KeySize)
	proc := &guestProcess{
		g: handle, execID: "exec", done: make(chan struct{}),
		conn: nil, exit: workload.Exit{Code: 0}, err: nil,
	}

	// containerd reports each of these until it has started the process.
	replies := []rpc.Frame{
		{Offset: 0, Kind: "error", Data: []byte("ctr: process does not exist: not found")},
		{Offset: 0, Kind: "error", Data: []byte("ctr: process not created: failed precondition")},
		{Offset: 0, Kind: doneFrame, Data: nil},
	}

	result := make(chan error, 1)
	go func() { result <- proc.Signal(workload.Kill) }()

	for _, reply := range replies {
		_ = listener.SetDeadline(time.Now().Add(stopLimit))

		conn, err := listener.AcceptUnix()
		if err != nil || conn == nil {
			t.Fatalf("expected another signal attempt: %v, result %v", err, <-result)

			return
		}

		control.Authenticate(conn, handle.key, func(conn net.Conn, _ byte) {
			_, err = rpc.Read(conn)
			if err == nil {
				err = rpc.Send(conn, reply)
			}
		})

		if err != nil {
			t.Fatal(err)
		}
	}

	err = <-result
	if err != nil {
		t.Fatal(err)
	}
}

func TestLaunchRefusesOpenEgress(t *testing.T) {
	t.Parallel()

	var spec workload.WorkloadSpec

	spec.Egress = workload.EgressOpen

	_, err := new(Provider).Launch(t.Context(), spec)
	if !errors.Is(err, workload.ErrUnsupported) {
		t.Fatal(err)
	}
}

// A start that finds a live supervisor with its boot record adopts it, and
// removes the folder once that supervisor lets go of the lock.
func TestStartAdopts(t *testing.T) {
	t.Parallel()

	var plan boot

	plan.Key = make([]byte, control.KeySize)
	handle := new(guest)
	handle.dir, handle.done = t.TempDir(), make(chan struct{})
	lock := filepath.Join(handle.dir, ownerLock)

	err := errors.Join(writeBoot(handle.dir, plan), files.Create(lock))
	if err != nil {
		t.Fatal(err)
	}

	held, err := files.TryLock(lock, files.Exclusive)
	if err != nil || held == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	live, err := liveSupervisor(handle.dir)
	if !live || err != nil {
		t.Fatal("a held lock isn't a live supervisor", err)
	}

	err = new(Provider).start(t.Context(), handle, plan.Spec)
	if err != nil {
		t.Fatal(err)
	}

	err = held.Unlock()
	if err != nil {
		t.Fatal(err)
	}

	<-handle.done

	_, err = os.Stat(handle.dir)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the folder stayed", err)
	}
}

// Safety: whatever closes the owner lock leaves it free, even while a process
// that was forked meanwhile still has a copy of the open file.
func TestOwnerLockIsReleased(t *testing.T) {
	t.Parallel()

	for name, use := range map[string]func(Provider, *guest){
		"reap": func(_ Provider, handle *guest) {
			lock, _ := files.TryLock(filepath.Join(handle.dir, ownerLock), files.Exclusive)
			go handle.reap(new(exec.Cmd), handle.dir, lock, nil) // Its supervisor is gone.

			<-handle.done
		},
		"monitor": func(_ Provider, handle *guest) {
			go handle.monitor(handle.dir)

			<-handle.done
		},
		"watch": func(_ Provider, handle *guest) {
			go handle.watch(handle.dir)

			<-handle.done
		},
		"start": func(provider Provider, handle *guest) {
			_ = provider.start(t.Context(), handle, new(boot).Spec)
		},
		"live supervisor": func(_ Provider, handle *guest) { _, _ = liveSupervisor(handle.dir) },
		"lost":            func(provider Provider, _ *guest) { _, _ = provider.Lost("one") },
		"adopt":           func(provider Provider, _ *guest) { _, _ = provider.Adopt("one") },
		"discard":         func(provider Provider, _ *guest) { _ = provider.DiscardLost("one") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			provider, end := localFolder(t)
			end()

			// These keep the folder, so that each round finds it as it was.
			dir := provider.Folder("one")

			err := errors.Join(
				os.WriteFile(filepath.Join(dir, "managed"), nil, privateFile),
				os.WriteFile(filepath.Join(dir, "spec"), []byte("unreadable"), privateFile),
			)
			if err != nil {
				t.Fatal(err)
			}

			checkReleased(t, filepath.Join(dir, ownerLock), func() {
				handle := new(guest)
				handle.dir, handle.done = dir, make(chan struct{})
				handle.owner.Generation = 1

				use(provider, handle)
			})
		})
	}
}

// checkReleased calls use until 20 calls had their lock file copied while they
// ran. The lock has to be free after each call.
func checkReleased(t *testing.T, path string, use func()) {
	t.Helper()

	var (
		calls  atomic.Int64 // Odd while use runs.
		copies = make(chan int)
	)

	go copyOpen(t.Context(), path, &calls, copies)

	for seen := 0; seen < 20; {
		calls.Add(1)
		use()
		calls.Add(1)

		lock, err := files.TryLock(path, files.Exclusive)
		if err != nil || lock == nil {
			t.Fatalf("the lock isn't free after %d copies: %v", seen, err)

			return // For the nil analyzer.
		}

		_ = lock.Unlock()

		select {
		case copied := <-copies:
			_ = unix.Close(copied)
			seen++
		default:
		}
	}
}

// copyOpen looks for descriptors of the file at path in this process, and copies
// them. It sends each copy that it made during a single call.
func copyOpen(ctx context.Context, path string, calls *atomic.Int64, copies chan<- int) {
	var want unix.Stat_t

	_ = unix.Stat(path, &want)

	for number := 0; ctx.Err() == nil; number = (number + 1) % 64 {
		call := calls.Load()

		copied, ok := copyOf(number, &want)
		if !ok {
			continue
		}

		if call%2 == 1 && calls.Load() == call {
			select {
			case copies <- copied:
				continue
			case <-ctx.Done():
			}
		}

		_ = unix.Close(copied)
	}
}

// copyOf copies a descriptor as a fork does, if it's open on the file want.
func copyOf(number int, want *unix.Stat_t) (int, bool) {
	if !isOpenOn(number, want) {
		return 0, false
	}

	// Close-on-exec, so that no other test's child gets the copy.
	copied, err := unix.FcntlInt(uintptr(number), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return 0, false
	}

	if !isOpenOn(copied, want) { // Another file took the number meanwhile.
		_ = unix.Close(copied)

		return 0, false
	}

	return copied, true
}

func isOpenOn(number int, want *unix.Stat_t) bool {
	var got unix.Stat_t

	return unix.Fstat(number, &got) == nil && got.Dev == want.Dev && got.Ino == want.Ino
}
