// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workload manages a guest and its generation-scoped operations.
package workload

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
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
	owner              workload.Owner
	lease              workload.Lease
	store              port.LeaseStore
	guest              port.Guest
	limits             Limits
	cancel             context.CancelFunc
	life               context.Context //nolint:containedctx // Owned by this generation, independent of callers.
	timer              *time.Timer
	hard, idle, orphan time.Time
	idleTimeout        time.Duration
	processes          map[string]port.Process
	ports              map[uint16]workload.ExposedPort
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
	provider port.VMProvider,
	store port.LeaseStore,
	leaseID string,
	generation uint64,
	spec workload.WorkloadSpec,
	limits Limits,
) (*Session, error) {
	life, cancel := context.WithCancel(context.WithoutCancel(ctx))

	session := &Session{
		owner:       spec.Owner,
		mu:          sync.Mutex{},
		guest:       nil,
		timer:       nil,
		hard:        time.Time{},
		idle:        time.Time{},
		orphan:      time.Time{},
		opens:       nil,
		pending:     0,
		result:      nil,
		lease:       workload.Lease{ID: leaseID, Generation: generation, State: workload.Requested},
		store:       store,
		limits:      limits,
		cancel:      cancel,
		life:        life,
		finished:    make(chan struct{}),
		idleTimeout: spec.IdleTimeout,
		processes:   make(map[string]port.Process),
		ports:       make(map[uint16]workload.ExposedPort),
		forwards:    make(map[*Forward]bool),
	}
	session.configure(spec)

	err := store.RecordLease(ctx, session.lease, "")
	if err != nil {
		cancel()

		return nil, fmt.Errorf("request: %w", err)
	}

	err = session.transition(ctx, workload.Provision)
	if err == nil {
		err = session.boot(ctx, provider, spec)
	}

	if err != nil {
		session.spareAdopted()

		return nil, errors.Join(err, session.end(context.WithoutCancel(ctx), workload.BootFailed))
	}

	session.mu.Lock()
	defer session.mu.Unlock()

	session.touch()
	session.beat()

	session.monitor(ctx)

	return session, nil
}

// Owner returns the immutable workload fence bound at creation.
func (s *Session) Owner() workload.Owner { return s.owner }

// Wait blocks until cleanup completes, including automatic expiry.
func (s *Session) Wait() error {
	<-s.finished

	return s.result
}

// Terminate releases the guest.
func (s *Session) Terminate(ctx context.Context) error { return s.end(ctx, workload.Release) }

// Revoke forcibly withdraws the lease.
func (s *Session) Revoke(ctx context.Context) error { return s.end(ctx, workload.Revoke) }

// Check probes for crashes. Caller cancellation is not a crash.
func (s *Session) Check(ctx context.Context) error {
	err := s.guest.Health(ctx)
	if err != nil && ctx.Err() == nil {
		return errors.Join(err, s.end(ctx, workload.Crash))
	}

	return errors.Join(err)
}

func (s *Session) boot(
	ctx context.Context,
	provider port.VMProvider,
	spec workload.WorkloadSpec,
) error {
	if !s.hard.IsZero() {
		child, cancel := context.WithDeadline(ctx, s.hard)
		defer cancel()

		ctx = child
	}

	guest, err := provider.Launch(ctx, spec)
	s.guest = guest

	if err != nil {
		return fmt.Errorf("launch: %w", err)
	}

	err = guest.Health(ctx)
	if err != nil {
		return fmt.Errorf("boot: %w", err)
	}

	return s.transition(ctx, workload.Booted)
}

// spareAdopted lets go of a guest that was running before this boot, so that a
// failed boot doesn't stop it.
func (s *Session) spareAdopted() {
	if guest, ok := s.guest.(interface{ Adopted() bool }); ok && guest.Adopted() {
		s.guest = nil
	}
}

func (s *Session) transition(ctx context.Context, action workload.Action) error {
	next, err := s.lease.Transition(action)
	if err != nil {
		return fmt.Errorf("lease: %w", err)
	}

	err = s.store.RecordLease(ctx, next, action)
	if err == nil || action != workload.Booted {
		s.lease = next
	}

	if err != nil {
		return fmt.Errorf("record lease: %w", err)
	}

	return nil
}

func (s *Session) end(ctx context.Context, action workload.Action) error {
	s.mu.Lock()
	if s.lease.State == workload.Terminated {
		s.mu.Unlock()

		return s.Wait()
	}

	return s.finish(ctx, action)
}

// finish consumes the lock so expiry and renewal cannot race.
func (s *Session) finish(ctx context.Context, action workload.Action) error {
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
		if action == workload.Release {
			err = errors.Join(err, s.guest.Shutdown(ctx))
		}

		if action != workload.Release || err != nil {
			err = errors.Join(err, s.guest.Kill(cleanup))
		}
	}

	err = errors.Join(err, s.store.RecordLease(cleanup, next, action))
	s.result = err
	close(s.finished)

	return err
}

func (s *Session) configure(spec workload.WorkloadSpec) {
	if spec.TTL > 0 {
		s.hard = time.Now().Add(spec.TTL)
	}

	for _, p := range spec.DeclaredPorts {
		s.ports[p] = workload.ExposedPort{Port: p, Authorized: false, Source: workload.Declared}
	}
}

func (s *Session) monitor(ctx context.Context) {
	if child, ok := s.guest.(interface{ Done() <-chan struct{} }); ok {
		go func() {
			select {
			case <-child.Done():
				_ = s.end(context.WithoutCancel(ctx), workload.Crash)
			case <-s.life.Done():
			}
		}()
	}
}
