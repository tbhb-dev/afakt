// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovidertest

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const defaultTimeout = 10 * time.Second

// Fixture supplies a provider and guest commands.
type Fixture struct {
	Timeout    time.Duration // Per guest. Zero uses the ten-second default.
	VMProvider interface {
		Launch(ctx context.Context, spec workload.WorkloadSpec) (app.Guest, error)
	}
	Spec  workload.WorkloadSpec
	Echo  workload.Command // Copy stdin to stdout and exit 7.
	Block workload.Command // Wait for stdin.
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

	if fixture.Timeout == 0 {
		fixture.Timeout = defaultTimeout
	}

	for _, force := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(t.Context(), fixture.Timeout)
		runGuest(ctx, t, fixture, force)
		cancel()
	}
}

func runGuest(ctx context.Context, t *testing.T, fixture Fixture, force bool) {
	t.Helper()

	guest, err := fixture.VMProvider.Launch(ctx, fixture.Spec)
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

	checkStopped(ctx, t, guest)
}

func checkStopped(ctx context.Context, t *testing.T, guest app.Guest) {
	t.Helper()
	check(t, ctx.Err())

	if !errors.Is(guest.Health(ctx), workload.ErrStopped) {
		t.Fatal("guest still healthy")
	}
}

func checkExit(t *testing.T, proc app.Process) {
	t.Helper()

	exit, err := proc.Wait()
	if err != nil {
		t.Fatal(err)
	}

	if exit.Code == 0 {
		t.Fatal("expected interrupted command")
	}
}

func checkExec(ctx context.Context, t *testing.T, fixture Fixture, guest app.Guest) {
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
	check(t, proc.Signal(workload.Kill))
	checkExit(t, proc)
}
