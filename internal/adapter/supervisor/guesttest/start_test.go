// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guesttest_test

import (
	"cmp"
	"context"
	"errors"
	"io"
	"net"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

const (
	noSignIn = "no sign-in from the guest within a minute: the VM image may not belong to this " +
		"afakt, or the computer is busy (last attempt: "
	noContainer = "container did not start: "
	noClock     = "the guest's clock wasn't set: "
	// The guest's text is quoted, so it can't control the terminal.
	quoted = `guest error -32603 internal: "no disk \x1b[2J"`
)

var errDisk = errors.New("no disk \x1b[2J")

// failing is a method that fails.
//
//nolint:ireturn // the method's own type
func failing[P, R any](context.Context, P) (R, error) {
	var result R

	return result, errDisk
}

// silent opens a connection and never signs in on it.
func (v *vm) silent(ctx context.Context) { _, _ = v.dial(ctx) }

// flood signs in with the right certificate, and then breaks HTTP/2: its first
// frame is far above the limit.
func (v *vm) flood(ctx context.Context) {
	conn, err := v.dial(ctx)
	if err != nil {
		return
	}

	secured, err := v.guest.Guest.Connect(ctx, conn)
	if err == nil {
		_, _ = io.WriteString(secured,
			"PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n\xff\xff\xff\x00\x00\x00\x00\x00\x00")
	}
}

// failure is a Start that fails.
type failure struct {
	change func(*vm)                  // of a guest that works
	guest  func(*vm, context.Context) // in its place, if set
	cancel time.Duration              // when ctx ends, if it does
	after  time.Duration              // when Start returns
	want   string
}

func (f failure) check(t *testing.T) {
	t.Helper()

	machine, guest := boot(t), f.guest
	f.change(machine)

	if guest == nil {
		guest = (*vm).run
	}

	go guest(machine, t.Context())

	began := time.Now()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	time.AfterFunc(cmp.Or(f.cancel, time.Hour), cancel)

	_, err := supervisor.Start(ctx, machine, machine.config)
	if err == nil || !strings.Contains(err.Error(), f.want) ||
		errors.Is(err, context.Canceled) != (f.cancel > 0) {
		t.Errorf("got %v, want %s", err, f.want)
	}

	if took := time.Since(began); took != f.after || !machine.shut.Load() {
		t.Errorf("ended after %v, and closed the port: %v", took, machine.shut.Load())
	}
}

// Each failure ends Start at its time, with its text, and leaves no goroutine:
// synctest fails if one stays.
func TestStartFails(t *testing.T) {
	t.Parallel()

	works := func(*vm) {}

	for name, test := range map[string]failure{
		"no guest": {works, func(*vm, context.Context) {}, 0, time.Minute, noSignIn + "none)"},
		"a silent guest": {
			works, (*vm).silent, 0, time.Minute, noSignIn + "guest connection handshake: ",
		},
		"the VM ends": {func(machine *vm) {
			time.AfterFunc(time.Second, func() { _ = machine.Close() })
		}, (*vm).silent, 0, time.Second, "the VM ended before its guest signed in"},
		"a violation": {
			works, (*vm).flood, 0, 0, "the guest didn't sign in: guest exceeded a connection limit",
		},
		"ctx ends before the sign-in": {
			works, (*vm).silent, time.Second, time.Second, "stopped waiting for the guest",
		},
		"the clock": {func(machine *vm) {
			machine.calls.SyncClock = failing
		}, nil, 0, 0, noClock + quoted},
		"a clock that's never set": {func(machine *vm) {
			machine.calls.SyncClock = stuck
		}, nil, 0, time.Minute, noClock},
		"ctx ends before the clock is set": {func(machine *vm) {
			machine.calls.SyncClock = stuck
		}, nil, time.Millisecond, time.Millisecond, noClock},
		"create": {func(machine *vm) {
			machine.calls.ContainerCreate = failing
		}, nil, 0, 0, noContainer + quoted},
		"create and start take too long": {func(machine *vm) {
			machine.pauseCreate(15 * time.Second)
			machine.calls.ContainerStart = stuck
		}, nil, 0, 20 * time.Second, noContainer + "no answer from the guest"},
		"ctx ends during create": {func(machine *vm) {
			machine.calls.ContainerCreate = stuck
		}, nil, time.Second, time.Second, noContainer},
		"ctx ends during start": {func(machine *vm) {
			machine.calls.ContainerStart = stuck
		}, nil, time.Second, time.Second, noContainer},
		"the session ends during create": {func(machine *vm) {
			machine.calls.ContainerCreate = stuck

			time.AfterFunc(time.Second, func() { _ = (<-machine.session).Close() })
		}, nil, 0, time.Second, noContainer + "guest connection lost"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, test.check)
		})
	}
}

// pauseCreate makes container.create take a while.
func (v *vm) pauseCreate(pause time.Duration) {
	create := v.calls.ContainerCreate
	v.calls.ContainerCreate = func(
		ctx context.Context, params guestv1.ContainerCreateParams,
	) (guestv1.ContainerCreateResult, error) {
		time.Sleep(pause)

		return create(ctx, params)
	}
}

// The guest gets the time again when it's too slow for its own time limit, and
// when it doesn't even read the request within the host's.
func TestSlowClock(t *testing.T) {
	t.Parallel()

	for again, pause := range map[string]time.Duration{
		"2000-01-01T00:00:01Z": 0, "2000-01-01T00:00:02Z": 3 * time.Second,
	} {
		t.Run(again, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				machine, got := boot(t), make(chan string, 3)
				machine.config.SignedIn = func() {
					machine.paused.Store(new(time.Now().Add(pause)))
				}
				machine.calls.SyncClock = func(
					ctx context.Context, params guestv1.SyncClockParams,
				) (guestv1.SyncClockResult, error) {
					got <- params.Now

					if len(got) == 1 && pause == 0 {
						<-ctx.Done()
					}

					return guestv1.SyncClockResult{}, nil
				}
				guest, _ := machine.up(t)
				guest.Close()

				// A paused guest then runs both calls at once, in any order.
				if len(got) != 2 || !slices.Contains([]string{<-got, <-got}, again) {
					t.Errorf("no second call with the time %s", again)
				}
			})
		})
	}
}

// Over TCP, because on a pipe the host's alert and the guest's first write would
// block each other. So this runs in real time, until Start returns.
func TestRefused(t *testing.T) {
	t.Parallel()

	_, other, otherErr := shared.New()
	host, guest, hostErr := shared.New()
	port, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")

	err = errors.Join(otherErr, hostErr, err)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	// The right host, and another boot's certificate.
	guest.ClientCertificate, guest.ClientKey = other.ClientCertificate, other.ClientKey
	config := hostconn.Config{
		Guest: guest, SequenceFile: filepath.Join(t.TempDir(), "sequence"),
		Dial: func(ctx context.Context) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "tcp", port.Addr().String())
		},
	}
	ctx, cancel := context.WithCancel(t.Context())
	gone := make(chan struct{})

	go func() {
		defer close(gone)

		_, _ = hostconn.Connect(ctx, config)
	}()

	//nolint:exhaustruct_v5 // it fails before the rest matters
	_, err = supervisor.Start(ctx, port, supervisor.Config{Host: host})
	if err == nil ||
		err.Error() != "the guest and its supervisor refused each other's certificates" {
		t.Errorf("start: %v", err)
	}

	cancel()
	<-gone
}
