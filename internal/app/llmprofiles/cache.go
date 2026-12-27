// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmprofiles

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/support/safego"
)

// loadLimit leaves time for a person to answer a prompt, and for the ones before it.
const loadLimit = 2 * time.Minute

// failurePause is how long a failed load answers for its secret. Without it, each
// request of a guest could open another prompt and write another audit record. A
// failure of the database or the audit log does neither, so it has no pause.
const failurePause = time.Minute

// ErrLoadPaused marks the error of a failed load that answers until its pause is
// over. A new version of the secret ends the pause at once.
var ErrLoadPaused = errors.New("secret load paused")

type loadKey struct {
	secretID string
	version  uint64
}

type fetchFunc func(context.Context) (secrets.Grant, error)

// load is one read of a value, which runs or has failed. Its result is set once
// done is closed.
type load struct {
	done   chan struct{}
	grant  secrets.Grant
	err    error
	failed time.Time // Zero while the load runs. The cache's lock guards it.
}

// cache keeps the newest version of each secret in memory. A grant holds its
// value behind a function, so that printing the cache shows no value.
type cache struct {
	mu      sync.Mutex
	grants  map[string]secrets.Grant // By secret ID.
	loads   map[loadKey]*load
	refused map[string]uint64 // The version that the provider refused, by secret ID.
}

func newCache() *cache {
	return &cache{
		sync.Mutex{}, map[string]secrets.Grant{}, map[loadKey]*load{}, map[string]uint64{},
	}
}

// noteAnswer keeps the newest version that the provider refused, until it accepts
// that one. A late answer to an older version changes nothing.
func (c *cache) noteAnswer(key loadKey, refused bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	switch noted := c.refused[key.secretID]; {
	case refused:
		c.refused[key.secretID] = max(noted, key.version)
	case noted == key.version:
		delete(c.refused, key.secretID)
	}
}

// wasRefused reports whether the provider refused this version last.
func (c *cache) wasRefused(key loadKey) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.refused[key.secretID] == key.version
}

// has reports whether memory holds this version of the secret or a newer one.
func (c *cache) has(key loadKey) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	grant, found := c.grants[key.secretID]

	return found && grant.Version >= key.version
}

// get returns this version of the secret or a newer one. Callers that need the
// same load share it, and it goes on when they stop waiting. A failed load gives
// them its error until the pause is over, if it has one.
func (c *cache) get(ctx context.Context, key loadKey, fetch fetchFunc) (secrets.Grant, error) {
	c.mu.Lock()
	c.forgetFailures(key)

	grant, found := c.grants[key.secretID]
	if found && grant.Version >= key.version {
		c.mu.Unlock()

		return grant, nil
	}

	// The record has moved on, so nobody may use the older version anymore.
	delete(c.grants, key.secretID)

	running, found := c.loads[key]
	if !found {
		running = new(load)
		running.done = make(chan struct{})
		c.loads[key] = running

		go c.run(context.WithoutCancel(ctx), key, running, fetch)
	}

	c.mu.Unlock()

	select {
	case <-running.done:
		return running.grant, running.err
	case <-ctx.Done():
		return secrets.Grant{}, fmt.Errorf("wait for the secret: %w", ctx.Err())
	}
}

// forgetFailures removes the failed loads whose pause is over, and those of older
// versions of the secret. The caller holds the lock.
func (c *cache) forgetFailures(current loadKey) {
	maps.DeleteFunc(c.loads, func(key loadKey, one *load) bool {
		outdated := key.secretID == current.secretID && key.version < current.version

		return !one.failed.IsZero() && (outdated || time.Since(one.failed) >= failurePause)
	})
}

// drop removes the secret, and forgets a failure to load it. A load that still runs
// answers its callers, but no longer fills memory.
func (c *cache) drop(secretID string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.grants, secretID)
	delete(c.refused, secretID)
	maps.DeleteFunc(c.loads, func(key loadKey, _ *load) bool { return key.secretID == secretID })
}

func (c *cache) run(ctx context.Context, key loadKey, running *load, fetch fetchFunc) {
	ctx, stop := context.WithTimeout(ctx, loadLimit)
	defer stop()

	running.grant, running.err = safego.Run(ctx, fetch)
	if running.err != nil && ctx.Err() != nil {
		// Without the context's error, which a caller could take for its own.
		running.err = fmt.Errorf("%w for %s", secret.ErrSecretStoreUnavailable, loadLimit)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	defer close(running.done)

	if c.loads[key] != running {
		return
	}

	if running.err != nil && !errors.Is(running.err, secret.ErrDatabaseUnavailable) &&
		!errors.Is(running.err, secrets.ErrAuditUnavailable) {
		running.failed = time.Now()
		running.err = fmt.Errorf("%w: %w", ErrLoadPaused, running.err)

		return
	}

	delete(c.loads, key)

	if c.grants[key.secretID].Version < running.grant.Version {
		c.grants[key.secretID] = running.grant
	}
}
