// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

package vmprovider //nolint:testpackage // Exercise the private boot listener.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

func TestAcceptGuest(t *testing.T) {
	t.Parallel()

	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil || listener == nil {
		t.Fatalf("listen: %v", err)

		return
	}
	defer func() { _ = listener.Close() }()

	client, err := new(net.Dialer).DialContext(t.Context(), "tcp4", listener.Addr().String())
	if err != nil || client == nil {
		t.Fatalf("dial: %v", err)

		return
	}
	defer func() { _ = client.Close() }()

	conn, err := acceptGuest(listener, time.Second)
	if err != nil || conn == nil {
		t.Fatalf("accept: %v", err)

		return
	}
	defer func() { _ = conn.Close() }()

	_ = listener.SetDeadline(time.Now().Add(time.Second))
	_, err = listener.Accept()
	if !errors.Is(err, net.ErrClosed) {
		t.Fatalf("boot listener is still open: %v", err)
	}

	if err = conn.SetDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err = client.Write([]byte{1}); err != nil {
		t.Fatal(err)
	}

	var received [1]byte
	if _, err = conn.Read(received[:]); err != nil || received[0] != 1 {
		t.Fatalf("accepted connection failed: %v, %v", received, err)
	}
}

func TestAcceptGuestTimeout(t *testing.T) {
	t.Parallel()

	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil || listener == nil {
		t.Fatalf("listen: %v", err)

		return
	}
	defer func() { _ = listener.Close() }()

	conn, err := acceptGuest(listener, time.Millisecond)
	if conn != nil || !errors.Is(err, errNoGuest) {
		t.Fatalf("boot timeout: %v, %v", conn, err)
	}
}

// A VM that ended explains a failed boot, unless the guest gave its own reason or
// never connected.
func TestBootFailure(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		exit      workload.VMExitReason
		err, want error
	}{
		"VM ended":       {workload.VMStopped, net.ErrClosed, errVMEnded},
		"VM failed":      {workload.VMFailed, net.ErrClosed, errVMFailed},
		"VM runs":        {"", io.EOF, io.EOF},
		"guest's reason": {workload.VMStopped, errContainer, errContainer},
		"no guest":       {workload.VMStopped, errNoGuest, errNoGuest},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			exited := make(chan workload.VMExit, 1)
			if test.exit != "" {
				exited <- workload.VMExit{Status: 0, Reason: test.exit}
			}

			err := bootFailure(exited, test.err, t.Context())
			if !errors.Is(err, test.want) {
				t.Fatalf("got %v; want %v", err, test.want)
			}
		})
	}
}

// The guest formats the scratch disk on the host's word, so the host has to look
// at the very copy that it attaches.
//
//nolint:paralleltest // The supervisor makes the disks in its working folder.
func TestMachineChecksScratch(t *testing.T) {
	var plan boot

	plan.Assets = t.TempDir()

	err := errors.Join(PrepareDisks(plan.Assets),
		os.WriteFile(filepath.Join(plan.Assets, baseDisk), nil, privateFile))
	if err != nil {
		t.Fatal(err)
	}

	t.Chdir(t.TempDir())

	spec, err := plan.machine()
	if err != nil || !strings.Contains(spec.CommandLine, " afakt.scratch.blank=1 ") ||
		!strings.Contains(spec.CommandLine, " afakt.packs=fuse ") {
		t.Fatalf("empty disks: %q, %v", spec.CommandLine, err)
	}

	writeLate(t, filepath.Join(plan.Assets, scratchDisk))
	t.Chdir(t.TempDir())

	spec, err = plan.machine()
	if !errors.Is(err, errScratch) || spec.Disks != nil {
		t.Fatalf("a scratch disk with data: %+v, %v", spec, err)
	}
}

// The launching owner can stop a boot it hasn't adopted. A shutdown that's
// waiting on the guest doesn't block a kill.
func TestAuthorityDuringBoot(t *testing.T) {
	t.Parallel()

	owner := workload.Owner{WorkloadID: "workload", Generation: 1}
	fence := &authority{owner: owner}
	local, remote := net.Pipe()

	t.Cleanup(func() { _ = local.Close(); _ = remote.Close() })

	go func() {
		var reply [1]byte
		for {
			if _, err := remote.Read(reply[:]); err != nil {
				return
			}
		}
	}()

	if !fence.apply(local, [1]byte{'S'}, owner) || !fence.apply(local, [1]byte{'K'}, owner) {
		t.Fatal("the launching owner couldn't stop the boot")
	}

	adopting := &authority{owner: owner}
	adopting.apply(local, [1]byte{'B'}, owner)

	if !adopting.adopted {
		t.Fatal("the launching owner couldn't adopt")
	}
}

func TestHaltReportsTheSync(t *testing.T) {
	t.Parallel()

	for saved, want := range map[bool]byte{true: savedResult, false: 'u'} {
		stopping := newHalt()
		local, remote := net.Pipe()

		go stopping.request(false, local)

		var reply [2]byte

		_, err := io.ReadFull(remote, reply[:1])
		<-stopping.stopped.Done()

		settled := make(chan struct{})
		go func() { stopping.settle(saved); close(settled) }()

		if err == nil {
			_, err = io.ReadFull(remote, reply[1:])
		}

		if err != nil || reply != [2]byte{'S', want} || stopping.forced.Err() != nil {
			t.Fatalf("saved %v: %q, %v", saved, reply, err)
		}

		<-settled

		_ = remote.SetReadDeadline(time.Now().Add(stopLimit))

		// Nothing waits for a reply now, so a shutdown isn't accepted.
		go func() { stopping.request(false, local); _ = local.Close() }()

		count, err := remote.Read(reply[:])
		if count != 0 || !errors.Is(err, io.EOF) {
			t.Fatalf("after the end: %q, %v", reply[:count], err)
		}

		_ = remote.Close()
	}
}

// savingGuest answers shutdown and health calls over a real session.
func savingGuest(t *testing.T, handle func(operation string)) rpc.Session {
	t.Helper()

	local, remote := net.Pipe()
	host, err := rpc.New(local, false)
	if err != nil {
		t.Fatal(err)
	}

	guest, err := rpc.New(remote, true)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = host.Close(); _ = guest.Close() })

	go func() {
		_ = guest.Serve(func(_ net.Conn, operation string, _ rpc.Request) error {
			handle(operation)

			return nil
		})
	}()

	return host
}

// A guest that answers has [saveLimit] to save. One that stops answering
// doesn't.
func TestSave(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		saves, silent   time.Duration // Zero is never.
		slow, kill      time.Duration // Each check's delay, and a kill's time.
		saved           bool
		atLeast, atMost time.Duration
	}{
		"every answer slow": {
			saves: 5 * time.Second, slow: 1500 * time.Millisecond, saved: true,
			atLeast: 5 * time.Second, atMost: 6 * time.Second,
		},
		"endless save":   {atLeast: saveLimit, atMost: saveLimit + time.Second},
		"silent at once": {silent: 1, atLeast: silenceLimit, atMost: 5 * time.Second},
		"silent midway": {
			silent: 2 * time.Second, atLeast: 4 * time.Second, atMost: 6 * time.Second,
		},
		"killed midway": {kill: time.Second, atLeast: time.Second, atMost: 2 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			over := t.Context().Done()
			start := time.Now()
			session := savingGuest(t, func(operation string) {
				if operation == "Health" {
					time.Sleep(test.slow)
				}

				switch {
				case operation == "Shutdown" && test.saves != 0:
					time.Sleep(test.saves)
				case operation == "Shutdown",
					test.silent != 0 && time.Since(start) >= test.silent:
					<-over
				}
			})

			forced, force := context.WithCancel(t.Context())
			defer force()

			if test.kill != 0 {
				time.AfterFunc(test.kill, force)
			}

			err := save(session, forced)

			took := time.Since(start)
			if (err == nil) != test.saved || took < test.atLeast || took > test.atMost {
				t.Fatalf("save: %v after %v", err, took)
			}
		})
	}
}

// A managed shutdown's command arrives under a deadline that the save outlasts.
func TestSaveOutlastsTheCommand(t *testing.T) {
	t.Parallel()

	owner := workload.Owner{WorkloadID: "workload", Generation: 1}
	fence := &authority{owner: owner}
	stopping := newHalt()
	local, remote := net.Pipe()

	t.Cleanup(func() { _ = local.Close(); _ = remote.Close() })

	go fence.command(local, stopping.request)

	_ = remote.SetDeadline(time.Now().Add(resultLimit))
	_, err := remote.Write([]byte{'S'})
	if err == nil {
		err = json.NewEncoder(remote).Encode(owner)
	}

	var reply [2]byte
	if err == nil {
		_, err = io.ReadFull(remote, reply[:1])
	}

	time.AfterFunc(stopLimit+time.Second, func() { stopping.settle(true) })

	if err == nil {
		_, err = io.ReadFull(remote, reply[1:])
	}

	if err != nil || reply != [2]byte{'S', savedResult} {
		t.Fatalf("reply %q: %v", reply, err)
	}
}

// endingVM is a VM whose guest never powers it off.
type endingVM struct {
	exited    chan workload.VMExit
	destroyed atomic.Bool
}

func (*endingVM) Guest() net.Listener              { return new(net.TCPListener) }
func (v *endingVM) Exited() <-chan workload.VMExit { return v.exited }

func (v *endingVM) Destroy(context.Context) error {
	v.destroyed.Store(true)

	return nil
}

// The supervisor doesn't leave a VM running, and reports one that failed.
func TestSuperviseEndsTheVM(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		failed bool
		want   error
	}{
		"saved and stuck": {failed: false, want: nil},
		"failed":          {failed: true, want: errVMFailed},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			vm := &endingVM{exited: make(chan workload.VMExit, 1)}
			if test.failed {
				vm.exited <- workload.VMExit{Status: -1, Reason: workload.VMFailed}
			}

			stopping := newHalt()
			stopping.stop()

			guest := standIn{ended: make(chan struct{}), save: saves}

			err := supervise(vm, guest, stopping, pingEvery, io.Discard)
			// A VM that failed can win over the request, and then nothing saves.
			saved := test.failed || stopping.saved
			if !errors.Is(err, test.want) || !vm.destroyed.Load() || !saved {
				t.Fatalf("supervise: %v, destroyed %v", err, vm.destroyed.Load())
			}
		})
	}
}
