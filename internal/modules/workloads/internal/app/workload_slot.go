// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// recheck is how long a gate waits before it looks at a held lock again.
const recheck = 2 * time.Second

// Slot has the locks that supervisors hold while their workloads take a worker's slot.
type Slot interface {
	// Held tries each lock once, without waiting, and lets go of it at once. An error
	// means that it couldn't look for the locks.
	Held(ctx context.Context) (workloads.Locks, error)
}

// IntentRecorder durably saves the intent while the gate holds the slot.
type IntentRecorder interface {
	Intend(ctx context.Context, intent workloads.Intent) error
}

// Slots is the slot of a worker whose room more than one kind of workload takes.
type Slots []Slot

// Held returns what each kind holds, and why one of them couldn't be looked at.
func (s Slots) Held(ctx context.Context) (workloads.Locks, error) {
	var (
		all    workloads.Locks
		unread []error
	)

	for _, slot := range s {
		locks, err := slot.Held(ctx)
		if err != nil {
			return all, errors.Join(err)
		}

		all.Held = append(all.Held, locks.Held...)
		unread = append(unread, locks.Unread)
	}

	all.Unread = errors.Join(unread...)

	return all, nil
}

// Gate guards the one slot of a named worker. A launch gets in with a permit, once no
// other has one and no supervisor holds a lock.
type Gate struct {
	slot     Slot
	launches Slot
	platform string
	log      *slog.Logger
	permit   chan struct{} // Full while a launch's permit is out.
	running  atomic.Bool   // The permit's holder runs a launch.

	taking sync.Mutex // Serializes launch admission with writes of instance intents.
	taken  bool

	mu   sync.Mutex
	said string // What the log last said about the locks. Empty means that they're free.
}

// NewGate returns the gate of a worker on platform, which a release names such as
// darwin_arm64.
func NewGate(launches, instances Slot, platform string, log *slog.Logger) *Gate {
	gate := new(Gate)
	gate.slot, gate.launches = Slots{launches, instances}, launches
	gate.platform, gate.log = platform, log
	gate.permit = make(chan struct{}, 1)

	return gate
}

// Open refuses a platform whose workers take no launches, before it looks at any lock.
// Otherwise it looks at the locks once, without waiting.
func (g *Gate) Open(ctx context.Context) error {
	err := domain.CheckWorkerPlatform(g.platform)
	if err != nil {
		return errors.Join(err)
	}

	locks, err := g.slot.Held(ctx)
	if err != nil {
		return errors.Join(err)
	}

	g.note(ctx, locks, nil)

	return nil
}

// Busy reports whether the worker can't take a launch now: one runs, a supervisor holds a
// lock, or a lock can't be tried. It looks at the locks, and trusts no older look.
func (g *Gate) Busy(ctx context.Context) bool {
	if g.running.Load() { // Its own supervisor holds a lock.
		return true
	}

	free := g.free(ctx)

	return !free || g.running.Load()
}

// Wait returns once a look finds no lock held. It has no limit of time, so only the end
// of ctx gives an error.
func (g *Gate) Wait(ctx context.Context) error {
	for ctx.Err() == nil {
		if g.free(ctx) {
			return nil
		}

		select {
		case <-ctx.Done():
		case <-time.After(recheck):
		}
	}

	return errors.Join(ctx.Err())
}

// Acquire gives the one permit, once no other is out and a look right then finds no lock
// held. Only the end of ctx gives an error, and then there's no permit.
func (g *Gate) Acquire(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return errors.Join(ctx.Err())
	case g.permit <- struct{}{}:
	}

	err := g.Wait(ctx)
	if err != nil {
		<-g.permit
	}

	return err
}

// Run says that the permit's holder now runs a launch.
func (g *Gate) Run() { g.running.Store(true) }

// Release takes the permit back, after a launch or after a poll that got none.
func (g *Gate) Release() {
	g.taking.Lock()
	g.taken = false
	g.running.Store(false)
	g.taking.Unlock()

	<-g.permit
}

// Take gives the permit's holder the slot before its launch may start.
func (g *Gate) Take(ctx context.Context) error {
	for ctx.Err() == nil {
		g.taking.Lock()
		g.taken = g.free(ctx)
		taken := g.taken
		g.taking.Unlock()

		if taken {
			return nil
		}

		select {
		case <-ctx.Done():
		case <-time.After(recheck):
		}
	}

	return errors.Join(ctx.Err())
}

// Reserve saves the intent if neither a launch nor another instance holds the slot.
func (g *Gate) Reserve(
	ctx context.Context,
	recorder IntentRecorder,
	intent workloads.Intent,
) error {
	g.taking.Lock()
	defer g.taking.Unlock()

	if g.taken || !g.free(ctx) {
		return nil
	}

	return recorder.Intend(ctx, intent)
}

// Free says whether launches leave the slot available for an instance to boot.
func (g *Gate) Free(ctx context.Context) bool {
	g.taking.Lock()
	defer g.taking.Unlock()

	locks, err := g.launches.Held(ctx)

	return ctx.Err() == nil && !g.taken && err == nil && locks.Unread == nil && len(locks.Held) == 0
}

// free looks at the locks once.
func (g *Gate) free(ctx context.Context) bool {
	locks, err := g.slot.Held(ctx)

	// A look that the end of ctx cut off says nothing about the locks.
	return ctx.Err() == nil && g.note(ctx, locks, err)
}

// note logs what a look found when it differs from the last one, and reports whether
// the locks are free.
func (g *Gate) note(ctx context.Context, locks workloads.Locks, err error) bool {
	ids, failed := strings.Join(locks.Held, " "), errors.Join(locks.Unread, err)
	said := ids

	if failed != nil {
		said += " " + failed.Error()
	}

	free := len(locks.Held) == 0 && failed == nil

	g.mu.Lock()
	defer g.mu.Unlock()

	if said == g.said {
		return free
	}

	g.said = said

	switch {
	case free:
		g.log.InfoContext(ctx, "worker slot free")
	case failed != nil:
		g.log.WarnContext(ctx, "worker slot check", "workload", ids, "error", failed)
	default:
		g.log.InfoContext(ctx, "worker slot check", "workload", ids)
	}

	return free
}
