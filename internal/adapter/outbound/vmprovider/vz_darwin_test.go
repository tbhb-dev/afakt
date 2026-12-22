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
	"sync"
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
	if conn != nil || !errors.Is(err, net.ErrClosed) {
		t.Fatalf("boot timeout: %v, %v", conn, err)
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

		<-stopping.stopped.Done()

		go stopping.settle(saved)

		var reply [1]byte

		_, err := remote.Read(reply[:])
		if err != nil || reply[0] != want || stopping.forced.Err() != nil {
			t.Fatalf("saved %v: %q, %v", saved, reply, err)
		}

		_ = local.Close()
		_ = remote.Close()
	}
}

// fakeGuest answers shutdown and health calls over a real session.
func fakeGuest(t *testing.T, handle func(operation string)) rpc.Session {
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

// A guest that answers has [rpc.SaveLimit] to save. One that stops answering
// doesn't.
func TestSave(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		saves, silent   time.Duration // Zero is never.
		slow, kill      time.Duration // The first check's delay, and a kill's time.
		saved           bool
		atLeast, atMost time.Duration
	}{
		"slow save": {
			saves: 3 * time.Second, saved: true,
			atLeast: 3 * time.Second, atMost: 4 * time.Second,
		},
		"one slow answer": {
			saves: 3 * time.Second, slow: 600 * time.Millisecond, saved: true,
			atLeast: 3 * time.Second, atMost: 4 * time.Second,
		},
		"endless save": {atLeast: rpc.SaveLimit, atMost: rpc.SaveLimit + time.Second},
		"silent midway": {
			silent: 2 * time.Second, atLeast: 2 * time.Second, atMost: 4 * time.Second,
		},
		"killed midway": {kill: time.Second, atLeast: time.Second, atMost: 2 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			over := t.Context().Done()
			start := time.Now()
			first := sync.OnceFunc(func() { time.Sleep(test.slow) })
			session := fakeGuest(t, func(operation string) {
				if operation == "Health" {
					first()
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

			saved := save(session, forced)

			took := time.Since(start)
			if saved != test.saved || took < test.atLeast || took > test.atMost {
				t.Fatalf("saved %v after %v", saved, took)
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
