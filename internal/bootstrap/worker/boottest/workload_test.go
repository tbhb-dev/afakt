// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package boottest_test runs workloads through the use cases and the workflow
// that the worker will serve, with a fake provider and with real guests.
package boottest_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/vmprovidertest"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

type fixture struct {
	port.Guest

	states []workload.LeaseState
	action workload.Action
	failed bool
	tty    bool
}

func (f *fixture) RecordLease(
	_ context.Context,
	lease workload.Lease,
	action workload.Action,
) error {
	f.states = append(f.states, lease.State)
	f.action = action

	return nil
}

//nolint:ireturn // VMProvider contract.
func (f *fixture) Launch(ctx context.Context, spec workload.WorkloadSpec) (port.Guest, error) {
	guest, err := vmprovidertest.NewFake(0).Launch(ctx, spec)
	f.Guest = guest

	return f, errors.Join(err)
}

func (*fixture) Discard(context.Context, workload.WorkloadSpec) error { return nil }

func (f *fixture) Health(ctx context.Context) error {
	if f.failed {
		return workload.ErrStopped
	}

	return errors.Join(f.Guest.Health(ctx))
}

//nolint:ireturn // Guest contract.
func (f *fixture) Start(
	ctx context.Context,
	cmd workload.Command,
	out, stderr io.Writer,
) (port.Process, error) {
	f.tty = cmd.TTY
	proc, err := f.Guest.Start(ctx, cmd, out, stderr)

	return proc, errors.Join(err)
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) ended(t *testing.T, action workload.Action) {
	t.Helper()

	expected := []workload.LeaseState{workload.Requested, workload.Provisioning}
	if action != workload.BootFailed {
		expected = append(expected, workload.Running)
	}

	expected = append(expected, workload.Terminated)
	if !slices.Equal(f.states, expected) || f.action != action ||
		!errors.Is(f.Guest.Health(t.Context()), workload.ErrStopped) {
		t.Fatalf("states %v, action %v, expected %v and cleanup", f.states, f.action, action)
	}
}

const (
	bootFailure   = "boot"
	heartbeatLoss = "orphan"
	hardExpiry    = "ttl"
	idleExpiry    = "idle"
)

func TestLifecycle(t *testing.T) {
	t.Parallel()

	for _, name := range []string{bootFailure, hardExpiry, idleExpiry, heartbeatLoss, "crash", "revoke", "unlimited"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) { lifecycle(t, name) })
		})
	}
}

func lifecycle(t *testing.T, name string) {
	t.Helper()

	var fake fixture

	fake.failed = name == bootFailure
	spec, limits := timeouts(name)
	ctx := t.Context()

	session, err := app.Create(ctx, &fake, &fake, "lease", 1, spec, limits)
	if name == bootFailure {
		if !errors.Is(err, workload.ErrStopped) {
			t.Fatal(err)
		}

		fake.ended(t, workload.BootFailed)

		return
	}

	if err != nil || session == nil {
		t.Errorf("missing session: %v", err)

		return
	}

	exercise(t, name, session, &fake)
}

func exercise(t *testing.T, name string, session *app.Session, fake *fixture) {
	t.Helper()
	ctx := t.Context()
	action := workload.Expire

	switch name {
	case hardExpiry:
		check(t, session.Extend(time.Hour))
		time.Sleep(time.Hour)
		check(t, session.Heartbeat())
	case heartbeatLoss:
		time.Sleep(time.Minute)
		check(t, session.Heartbeat())
		time.Sleep(time.Hour - time.Minute)
		check(t, session.Check(ctx))

	case "crash":
		fake.failed = true

		if !errors.Is(session.Check(ctx), workload.ErrStopped) {
			t.Fatal("missed crash")
		}

		action = workload.Crash
	case "revoke":
		check(t, session.Revoke(ctx))
		action = workload.Revoke
	case "unlimited":
		time.Sleep(365 * 24 * time.Hour)
		check(t, session.Check(ctx))
		check(t, session.Terminate(ctx))

		action = workload.TerminateLease
	}

	check(t, session.Wait())
	fake.ended(t, action)
}

func TestExec(t *testing.T) {
	t.Parallel()

	var (
		fake   fixture
		spec   workload.WorkloadSpec
		limits app.Limits
		cmd    workload.Command
	)

	ctx := t.Context()

	session, err := app.Create(ctx, &fake, &fake, "lease", 2, spec, limits)
	if err != nil || session == nil {
		t.Errorf("missing session: %v", err)

		return
	}

	var output bytes.Buffer

	exit, err := session.Exec(
		ctx,
		cmd,
		strings.NewReader("hello"),
		&output,
		io.Discard,
	)
	check(t, err)

	if exit.Code != 0 || output.String() != "hello" {
		t.Fatal(exit)
	}

	cmd.TTY = true

	stream, err := session.Start(ctx, "cmd", cmd, &output, io.Discard)
	if err != nil || stream == nil {
		t.Errorf("missing stream: %v", err)

		return
	}

	_, err = stream.Input.Write([]byte("!"))
	check(t, err)

	check(t, session.Signal("cmd", workload.Interrupt))

	_, err = stream.Wait()
	check(t, err)

	if !fake.tty || stream.Generation != 2 || output.String() != "hello!" {
		t.Fatal("stream mismatch")
	}

	check(t, session.Terminate(ctx))
}

func timeouts(name string) (workload.WorkloadSpec, app.Limits) {
	var (
		spec   workload.WorkloadSpec
		limits app.Limits
	)

	switch name {
	case hardExpiry:
		spec.TTL = time.Hour
	case idleExpiry:
		spec.IdleTimeout = time.Hour
	case heartbeatLoss:
		limits.Heartbeat = time.Hour
	}

	return spec, limits
}

func TestStreamActivity(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var (
			fake fixture
			cmd  workload.Command
		)

		spec, limits := timeouts(idleExpiry)
		ctx := t.Context()

		session, err := app.Create(ctx, &fake, &fake, "lease", 1, spec, limits)
		if err != nil || session == nil {
			t.Errorf("missing session: %v", err)

			return
		}

		stream, err := session.Start(ctx, "shell", cmd, io.Discard, io.Discard)
		if err != nil || stream == nil {
			t.Errorf("missing stream: %v", err)

			return
		}

		time.Sleep(time.Minute)

		_, err = stream.Input.Write([]byte("x"))
		check(t, err)

		synctest.Wait()
		time.Sleep(time.Hour - time.Minute)
		check(t, session.Heartbeat())
		check(t, session.Wait())

		_, err = stream.Wait()
		check(t, err)

		if session.Signal("shell", workload.Kill) == nil {
			t.Fatal("the process survived the lease")
		}

		fake.ended(t, workload.Expire)
	})
}
