// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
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
	ref    string
	tty    bool

	adopted bool
	kills   int
}

func (f *fixture) Adopted() bool { return f.adopted }

func (f *fixture) Kill(ctx context.Context) error {
	f.kills++

	return errors.Join(f.Guest.Kill(ctx))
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

func (*fixture) Dial(context.Context, uint16) (net.Conn, error) {
	client, server := net.Pipe()

	go func() {
		defer func() { _ = server.Close() }()

		_, _ = io.Copy(server, server)
	}()

	return client, nil
}

func (f *fixture) PushWIP(_ context.Context, _ port.Guest, ref string) error {
	f.ref = ref

	return nil
}

func (*fixture) ExtractArchive(_ context.Context, limit int64, dst io.Writer) error {
	if limit < 1 {
		return workload.ErrArchiveTooLarge
	}

	_, err := fmt.Fprint(dst, "x")

	return errors.Join(err)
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

	if f.ref != "" {
		expected = append(expected, workload.Checkpointing)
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

		action = workload.Release
	}

	check(t, session.Wait())
	fake.ended(t, action)
}

// A failed boot stops the guest that it started, and leaves an adopted one.
func TestFailedBootSparesAdopted(t *testing.T) {
	t.Parallel()

	for _, adopted := range []bool{false, true} {
		var (
			fake   fixture
			spec   workload.WorkloadSpec
			limits app.Limits
		)

		fake.failed, fake.adopted = true, adopted

		_, err := app.Create(t.Context(), &fake, &fake, "lease", 1, spec, limits)
		if !errors.Is(err, workload.ErrStopped) || (fake.kills == 0) != adopted ||
			(fake.Guest.Health(t.Context()) == nil) != adopted {
			t.Fatalf("adopted %t: %d kills, %v", adopted, fake.kills, err)
		}
	}
}

func TestCheckpoint(t *testing.T) {
	t.Parallel()

	for _, limit := range []int64{0, 1} {
		var (
			fake   fixture
			spec   workload.WorkloadSpec
			limits app.Limits
		)

		ctx := t.Context()

		session, err := app.Create(
			ctx,
			&fake,
			&fake,
			"lease",
			1,
			spec,
			limits,
		)
		if err != nil || session == nil {
			t.Errorf("missing session: %v", err)

			return
		}

		var archive bytes.Buffer

		err = session.Checkpoint(ctx, &fake, "refs/wip/test", &archive, limit)
		if limit == 0 && !errors.Is(err, workload.ErrArchiveTooLarge) {
			t.Fatal(err)
		}

		if limit == 1 && (err != nil || archive.String() != "x") {
			t.Fatalf("archive %q: %v", archive.String(), err)
		}

		if fake.ref != "refs/wip/test" {
			t.Fatal(fake.ref)
		}

		fake.ended(t, workload.Release)
	}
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

func proxy(t *testing.T) *app.Session {
	t.Helper()

	var (
		fake fixture
		spec workload.WorkloadSpec
	)

	limits := app.Limits{
		Heartbeat: 0,
		Streams:   4,
		Reserved:  1,
		PerSecond: 8,
		ProxyIdle: time.Minute,
	}

	session, err := app.Create(t.Context(), &fake, &fake, "lease", 3, spec, limits)
	if err != nil || session == nil {
		t.Errorf("missing session: %v", err)

		return nil
	}

	session.Observe(workload.PortListening{Port: 80})

	_, err = session.Open(t.Context(), 80, false)
	if err == nil {
		t.Fatal("discovery granted access")
	}

	check(t, session.Authorize(80))

	return session
}

func TestFlood(t *testing.T) {
	t.Parallel()

	session := proxy(t)
	if session == nil {
		return
	}

	ctx := t.Context()

	var cmd workload.Command

	stream, err := session.Start(ctx, "shell", cmd, io.Discard, io.Discard)
	if err != nil || stream == nil {
		t.Errorf("missing stream: %v", err)

		return
	}

	interactive, err := session.Open(ctx, 80, true)
	if err != nil || interactive == nil {
		t.Errorf("missing interactive: %v", err)

		return
	}

	if interactive.Generation != 3 {
		t.Fatal("wrong generation")
	}

	check(t, interactive.SetDeadline(time.Now().Add(time.Second)))

	flood(t, session, interactive)

	_, err = session.Open(ctx, 80, true)
	check(t, err)

	_, err = session.Open(ctx, 80, true)
	if !errors.Is(err, app.ErrLimited) {
		t.Fatal("stream cap")
	}

	check(t, session.Revoke(ctx))

	_, err = stream.Wait()
	check(t, err)

	_, err = interactive.Write([]byte("x"))
	if err == nil || session.Signal("shell", workload.Kill) == nil {
		t.Fatal("resources survived revoke")
	}
}

func TestRateAndIdle(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		session := proxy(t)
		if session == nil {
			return
		}

		ctx := t.Context()
		for range 8 {
			conn, err := session.Open(ctx, 80, false)
			if err != nil || conn == nil {
				t.Errorf("missing conn: %v", err)

				return
			}

			check(t, conn.Close())
		}

		_, err := session.Open(ctx, 80, false)
		if !errors.Is(err, app.ErrLimited) {
			t.Fatal("open rate")
		}

		time.Sleep(time.Second)

		conn, err := session.Open(ctx, 80, false)
		if err != nil || conn == nil {
			t.Errorf("missing conn: %v", err)

			return
		}

		time.Sleep(time.Minute)
		synctest.Wait()

		_, err = conn.Write([]byte("x"))
		if err == nil {
			t.Fatal("idle connection survived")
		}

		check(t, session.Terminate(ctx))
	})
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

func flood(t *testing.T, session *app.Session, interactive *app.Forward) {
	t.Helper()
	ctx := t.Context()
	results := make(chan error, 48)

	for range 48 {
		go func() {
			_, err := session.Open(ctx, 80, false)
			results <- err
		}()
	}

	start := time.Now()

	_, err := interactive.Write([]byte("x"))
	check(t, err)

	var buf [1]byte

	_, err = io.ReadFull(interactive, buf[:])
	check(t, err)

	t.Logf("interactive echo took %v", time.Since(start))

	accepted := 0

	for range 48 {
		err = <-results
		if err == nil {
			accepted++
		} else if !errors.Is(err, app.ErrLimited) {
			t.Fatal(err)
		}
	}

	if accepted != 2 || buf[0] != 'x' {
		t.Fatalf("accepted %d, echo %q", accepted, buf)
	}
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

		fake.ended(t, workload.Expire)
	})
}
