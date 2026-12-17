// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sandboxtest

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/sandbox"
)

const (
	timeout      = 10 * time.Second
	listenerPort = 8080
)

// Fixture supplies guest commands and a way to start and stop a test listener.
type Fixture struct {
	Driver port.SandboxDriver
	Spec   sandbox.SandboxSpec
	Echo   sandbox.Command                               // Copy stdin to stdout and exit 7.
	Block  sandbox.Command                               // Wait for stdin.
	Listen func(context.Context, port.Guest, bool) error // Toggle port 8080.
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// Run verifies both teardown paths against fresh launches.
func Run(t *testing.T, fixture Fixture) {
	t.Helper()

	for _, force := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(t.Context(), timeout)
		runGuest(ctx, t, fixture, force)
		cancel()
	}
}

func runGuest(ctx context.Context, t *testing.T, fixture Fixture, force bool) {
	t.Helper()

	guest, err := fixture.Driver.Launch(ctx, fixture.Spec)
	if err != nil || guest == nil {
		t.Errorf("missing guest: %v", err)

		return
	}
	defer func() {
		if t.Failed() {
			_ = guest.Kill(context.WithoutCancel(ctx))
		}
	}()

	check(t, guest.Health(ctx))

	checkExec(ctx, t, fixture, guest)
	events := checkPorts(ctx, t, fixture, guest)

	active, err := guest.Start(ctx, fixture.Block, io.Discard, io.Discard)
	if err != nil || active == nil {
		t.Errorf("start before teardown: %v", err)

		return
	}

	if force {
		check(t, guest.Kill(ctx))
	} else {
		check(t, guest.Shutdown(ctx))
	}

	checkExit(t, active)

	checkStopped(ctx, t, guest, events)
}

func checkStopped(
	ctx context.Context,
	t *testing.T,
	guest port.Guest,
	events <-chan sandbox.PortEvent,
) {
	t.Helper()
	check(t, ctx.Err())

	if !errors.Is(guest.Health(ctx), sandbox.ErrStopped) {
		t.Fatal("guest still healthy")
	}

	select {
	case _, ok := <-events:
		if ok {
			t.Fatal("watch survived teardown")
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

func checkExit(t *testing.T, proc port.Process) {
	t.Helper()

	exit, err := proc.Wait()
	if err != nil {
		t.Fatal(err)
	}

	if exit.Code == 0 {
		t.Fatal("expected interrupted command")
	}
}

func checkExec(ctx context.Context, t *testing.T, fixture Fixture, guest port.Guest) {
	t.Helper()

	var out bytes.Buffer

	exit, err := guest.Exec(ctx, fixture.Echo, strings.NewReader("hello\n"), &out, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	if exit.Code != 7 || out.String() != "hello\n" {
		t.Fatalf("exec: %q, exit %d", out.String(), exit.Code)
	}

	proc, err := guest.Start(ctx, fixture.Block, io.Discard, io.Discard)
	if err != nil || proc == nil {
		t.Errorf("start before signal: %v", err)

		return
	}

	_, err = io.WriteString(proc.Stdin(), "stream\n")
	check(t, err)
	check(t, proc.Signal(sandbox.Kill))
	checkExit(t, proc)
}

func checkPorts(
	ctx context.Context,
	t *testing.T,
	fixture Fixture,
	guest port.Guest,
) <-chan sandbox.PortEvent {
	t.Helper()

	events, err := guest.WatchPorts(ctx)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []sandbox.PortEvent{
		sandbox.PortListening{Port: listenerPort},
		sandbox.PortClosed{Port: listenerPort},
	} {
		_, listen := want.(sandbox.PortListening)
		check(t, fixture.Listen(ctx, guest, listen))

		select {
		case got := <-events:
			if got != want {
				t.Fatalf("port event %v, want %v", got, want)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}

	return events
}
