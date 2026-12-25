// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hosttest_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"pgregory.net/rapid"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/guest/agent"
)

// When the host cancels an exec.
const (
	stalled  = "while the guest is paused"
	starting = "while containerd starts it"
	started  = "when the start no longer looks for a cancel"
)

// Whenever the host cancels an exec whose command hasn't ended, nothing of that runs
// on, and a save works meanwhile. If the host still gets the answer, there's no cancel.
func TestCancelExec(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		moment := rapid.SampledFrom([]string{stalled, starting, started}).Draw(run, "moment")
		delay := time.Duration(rapid.IntRange(0, 3000).Draw(run, "µs")) * time.Microsecond

		if wrong := cancelExec(t, moment, delay); wrong != "" {
			run.Fatal(wrong)
		}
	})
}

// cancelExec cancels one exec, saves, and returns what went wrong.
//
//nolint:cyclop,funlen,exhaustruct_v5 // One conversation. The calls have the required fields.
func cancelExec(t *testing.T, moment string, delay time.Duration) string {
	t.Helper()

	until := new(atomic.Pointer[time.Time])
	guest := signIn(t, func(config *agent.Config, _ *guestconn.Config) {
		dial := config.Dial
		config.Dial = func(ctx context.Context) (net.Conn, error) {
			conn, err := dial(ctx)
			for err != nil { // At once, to have time for more cases.
				conn, err = dial(ctx)
			}

			return newPausing(conn, until), err
		}
	})

	// Each process of the command holds this pipe open.
	name := guest.folder + "/alive"
	made := syscall.Mkfifo(name, 0o600)

	pipe, err := os.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0) //nolint:gosec // Its own.
	if made != nil || err != nil {
		t.Fatal(made, err)
	}

	defer func() { _, _ = pipe.Close(), os.Remove(name) }()

	_, _ = guest.start(t, main, "while test -p alive; do sleep 0.1; done")
	guest.script = "exec 3>alive; sleep 60 & echo >&3; wait"

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	running := func() {
		for count := 0; count == 0; { // It reads nothing before the command opens the pipe.
			count, _ = pipe.Read(make([]byte, 1))
		}

		cancel()
		time.Sleep(delay)
	}

	switch moment {
	case starting:
		guest.started = running
	case started:
		guest.asked = running
	default:
		until.Store(new(time.Now().Add(delay + 10*time.Millisecond)))
		time.AfterFunc(delay, cancel)
	}

	streams := guest.OpenExec("a")
	defer func() { _ = streams.Close() }()

	err = guest.Call(ctx, "exec", guestv1.ExecParams{
		Id: "a", Command: guestv1.Command{Args: []string{"sh"}}, Tunnel: &streams.Tunnel,
	}, nil)
	if err == nil { // The answer came first, so the command goes on.
		_ = guest.ask(t, "signal", guestv1.SignalParams{TaskId: new("a"), Signal: "KILL"})
	}

	saved := guest.ask(t, "shutdown", struct{}{}) // Nothing starts after this.

	_ = pipe.SetReadDeadline(time.Now().Add(time.Second))
	_, alive := io.Copy(io.Discard, pipe)

	if alive != nil || saved != "map[saved:[workspace]] <nil>" {
		return fmt.Sprintf("canceled %s: %v, alive: %v, saved: %s", moment, err, alive, saved)
	}

	return ""
}
