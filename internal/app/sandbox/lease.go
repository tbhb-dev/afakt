// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package sandbox manages a guest and its generation-scoped operations.
package sandbox

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/sandbox"
)

// Limits sets holder and proxy limits per lease. Zero heartbeat disables reaping on silence.
type Limits struct {
	Heartbeat                    time.Duration
	Streams, Reserved, PerSecond int
	ProxyIdle                    time.Duration
}

// Session owns one generation. A replacement gets a new Session.
type Session struct {
	mu                 sync.Mutex
	lease              sandbox.Lease
	store              port.LeaseStore
	guest              port.Guest
	limits             Limits
	cancel             context.CancelFunc
	life               context.Context //nolint:containedctx // Owned by this generation, independent of callers.
	timer              *time.Timer
	hard, idle, orphan time.Time
	idleTimeout        time.Duration
	processes          map[string]port.Process
	ports              map[uint16]sandbox.ExposedPort
	forwards           map[*Forward]bool
	opens              []time.Time
	pending            int
	finished           chan struct{}
	result             error
}

// Create records the request and waits for the guest to become healthy.
// The caller supplies a fresh generation for each reuse of an ID.
func Create(
	ctx context.Context,
	driver port.SandboxDriver,
	store port.LeaseStore,
	leaseID string,
	generation uint64,
	spec sandbox.SandboxSpec,
	limits Limits,
) (*Session, error) {
	life, cancel := context.WithCancel(context.WithoutCancel(ctx))

	session := &Session{
		mu:          sync.Mutex{},
		guest:       nil,
		timer:       nil,
		hard:        time.Time{},
		idle:        time.Time{},
		orphan:      time.Time{},
		opens:       nil,
		pending:     0,
		result:      nil,
		lease:       sandbox.Lease{ID: leaseID, Generation: generation, State: sandbox.Requested},
		store:       store,
		limits:      limits,
		cancel:      cancel,
		life:        life,
		finished:    make(chan struct{}),
		idleTimeout: spec.IdleTimeout,
		processes:   make(map[string]port.Process),
		ports:       make(map[uint16]sandbox.ExposedPort),
		forwards:    make(map[*Forward]bool),
	}
	session.configure(spec)

	err := store.RecordLease(ctx, session.lease, "")
	if err != nil {
		cancel()

		return nil, fmt.Errorf("request: %w", err)
	}

	err = session.transition(ctx, sandbox.Provision)
	if err == nil {
		err = session.boot(ctx, driver, spec)
	}

	if err != nil {
		return nil, errors.Join(err, session.end(context.WithoutCancel(ctx), sandbox.BootFailed))
	}

	session.mu.Lock()
	defer session.mu.Unlock()

	session.touch()
	session.beat()

	return session, nil
}

// Wait blocks until cleanup completes, including automatic expiry.
func (s *Session) Wait() error {
	<-s.finished

	return s.result
}

// Terminate releases the guest.
func (s *Session) Terminate(ctx context.Context) error { return s.end(ctx, sandbox.Release) }

// Revoke forcibly withdraws the lease.
func (s *Session) Revoke(ctx context.Context) error { return s.end(ctx, sandbox.Revoke) }

// Check probes for crashes. Caller cancellation is not a crash.
func (s *Session) Check(ctx context.Context) error {
	err := s.guest.Health(ctx)
	if err != nil && ctx.Err() == nil {
		return errors.Join(err, s.end(ctx, sandbox.Crash))
	}

	return errors.Join(err)
}

func (s *Session) boot(
	ctx context.Context,
	driver port.SandboxDriver,
	spec sandbox.SandboxSpec,
) error {
	if !s.hard.IsZero() {
		child, cancel := context.WithDeadline(ctx, s.hard)
		defer cancel()

		ctx = child
	}

	guest, err := driver.Launch(ctx, spec)
	s.guest = guest

	if err != nil {
		return fmt.Errorf("launch: %w", err)
	}

	err = guest.Health(ctx)
	if err != nil {
		return fmt.Errorf("boot: %w", err)
	}

	return s.transition(ctx, sandbox.Booted)
}

func (s *Session) transition(ctx context.Context, action sandbox.Action) error {
	next, err := s.lease.Transition(action)
	if err != nil {
		return fmt.Errorf("lease: %w", err)
	}

	err = s.store.RecordLease(ctx, next, action)
	if err == nil || action != sandbox.Booted {
		s.lease = next
	}

	if err != nil {
		return fmt.Errorf("record lease: %w", err)
	}

	return nil
}

func (s *Session) end(ctx context.Context, action sandbox.Action) error {
	s.mu.Lock()
	if s.lease.State == sandbox.Terminated {
		s.mu.Unlock()

		return s.Wait()
	}

	return s.finish(ctx, action)
}

// finish consumes the lock so expiry and renewal cannot race.
func (s *Session) finish(ctx context.Context, action sandbox.Action) error {
	if s.timer != nil {
		s.timer.Stop()
	}

	s.cancel()
	clear(s.processes)
	clear(s.ports)
	forwards := s.forwards
	s.forwards = nil
	cleanup := context.WithoutCancel(ctx)
	next, err := s.lease.Transition(action)
	s.lease = next
	s.mu.Unlock()

	for f := range forwards {
		_ = f.Close()
	}

	if s.guest != nil {
		if action == sandbox.Release {
			err = errors.Join(err, s.guest.Shutdown(ctx))
		}

		if action != sandbox.Release || err != nil {
			err = errors.Join(err, s.guest.Kill(cleanup))
		}
	}

	err = errors.Join(err, s.store.RecordLease(cleanup, next, action))
	s.result = err
	close(s.finished)

	return err
}

func (s *Session) configure(spec sandbox.SandboxSpec) {
	if spec.TTL > 0 {
		s.hard = time.Now().Add(spec.TTL)
	}

	for _, p := range spec.DeclaredPorts {
		s.ports[p] = sandbox.ExposedPort{Port: p, Authorized: false, Source: sandbox.Declared}
	}
}
