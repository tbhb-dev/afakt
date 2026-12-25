// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private boot plan.

import (
	"errors"
	"net"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

// fakeGuest answers every call with the exit status code and reports the request.
func fakeGuest(t *testing.T, code string) (rpc.Session, <-chan rpc.Request) {
	t.Helper()

	hostConn, guestConn := net.Pipe()

	host, hostErr := rpc.New(hostConn, false)
	peer, peerErr := rpc.New(guestConn, true)

	err := errors.Join(hostErr, peerErr)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = host.Close(); _ = peer.Close() })

	requests := make(chan rpc.Request, 1)

	go func() {
		_ = peer.Serve(func(conn net.Conn, _ string, req rpc.Request) error {
			requests <- req

			return rpc.Send(conn, rpc.Frame{Offset: 0, Kind: "exit", Data: []byte(code)})
		})
	}()

	return host, requests
}

// Safety: once the start goes on, the guest's clock is behind by less than the last
// call took plus the second that the whole seconds cut off. Only a guest that
// answered in time gets a single call. An error ends the calls at once.
func TestSyncClock(t *testing.T) {
	t.Parallel()

	wait := rapid.OneOf(rapid.SampledFrom([]int{1000, 999, 0}), rapid.IntRange(0, 19_000))

	rapid.Check(t, func(draw *rapid.T) {
		var waits [2]time.Duration
		for call := range waits {
			waits[call] = time.Duration(wait.Draw(draw, "ms of a call")) * time.Millisecond
		}

		start := time.Duration(rapid.IntRange(0, 999).Draw(draw, "ms into the second")) *
			time.Millisecond

		for refused := range 3 { // 0 stands for none.
			calls, behind, err := lateGuest(t, start, waits, refused)

			switch failed := calls == refused; {
			case failed != errors.Is(err, workload.ErrUnsupported) || failed != (err != nil):
				draw.Fatalf("call %d was refused, and %d ran: %v", refused, calls, err)
			case failed:
			case behind >= waits[calls-1]+time.Second:
				draw.Fatalf("the clock is %v behind after %d calls", behind, calls)
			case calls == 1 && waits[0] >= lateClock:
				draw.Fatalf("a guest that took %v got the time once", waits[0])
			}
		}
	})
}

// lateGuest sets the clock of a guest that takes waits for its calls and refuses
// one of them. It returns the number of calls, and how far the clock is behind.
func lateGuest(
	t *testing.T, start time.Duration, waits [2]time.Duration, refused int,
) (int, time.Duration, error) {
	t.Helper()

	var (
		calls  int
		behind time.Duration
		err    error
	)

	// The bubble's own test can't fail, or rapid wouldn't find a shorter case.
	synctest.Test(t, func(*testing.T) {
		time.Sleep(start) // The bubble starts on a whole second.

		err = syncClock(func(now int64) error {
			time.Sleep(waits[calls])

			calls, behind = calls+1, time.Since(time.Unix(now, 0))
			if calls == refused {
				return workload.ErrUnsupported
			}

			return nil
		})
	})

	return calls, behind, err
}

func TestOwnWorkspace(t *testing.T) {
	t.Parallel()

	for code, want := range map[string]error{"0": nil, "1": errWorkspaceOwner} {
		session, requests := fakeGuest(t, code)

		var plan boot

		err := plan.ownWorkspace(session)
		if !errors.Is(err, want) {
			t.Fatalf("exit %s: got %v, want %v", code, err, want)
		}

		req := <-requests
		want := []string{"chown", "1000:1000", "/workspace"}

		if !req.Root || !slices.Equal(req.Command.Args, want) {
			t.Fatalf("request: %+v", req)
		}
	}
}

func TestOwnWorkspaceLeavesManaged(t *testing.T) {
	t.Parallel()

	session, requests := fakeGuest(t, "0")

	var plan boot

	plan.Managed = true

	err := plan.ownWorkspace(session)
	if err != nil || len(requests) != 0 {
		t.Fatalf("managed workload: %d requests, %v", len(requests), err)
	}
}

// The guest's words about the workspace can end up on a terminal, so they come cut
// and quoted.
func TestOwnWorkspaceQuotesGuest(t *testing.T) {
	t.Parallel()

	local, remote := net.Pipe()
	host, hostErr := rpc.New(local, false)
	guest, guestErr := rpc.New(remote, true)

	if errors.Join(hostErr, guestErr) != nil {
		t.Fatal(hostErr, guestErr)
	}

	t.Cleanup(func() { _ = host.Close(); _ = guest.Close() })

	go func() {
		_ = guest.Serve(func(net.Conn, string, rpc.Request) error {
			//nolint:err113 // A guest's text.
			return errors.New("no\x1b[2J\n" + strings.Repeat("x", 1000))
		})
	}()

	err := new(boot).ownWorkspace(host)
	if err == nil || len(err.Error()) > 300 ||
		!strings.HasPrefix(err.Error(), `workspace owner was not set: "no\x1b[2J\nxxx`) {
		t.Fatalf("%.99v", err)
	}
}
