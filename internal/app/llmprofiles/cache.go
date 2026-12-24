// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmprofiles

import (
	"context"
	"fmt"
	"maps"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/support/safego"
)

// loadLimit leaves time for a person to answer a prompt, and for the ones before it.
const loadLimit = 2 * time.Minute

type loadKey struct {
	secretID string
	version  uint64
}

// load is one running read of a value. Its result is set once done is closed.
type load struct {
	done  chan struct{}
	grant secrets.Grant
	err   error
}

// cache keeps the newest version of each secret in memory. A grant holds its
// value behind a function, so that printing the cache shows no value.
type cache struct {
	mu     sync.Mutex
	grants map[string]secrets.Grant // By secret ID.
	loads  map[loadKey]*load
}

func newCache() *cache {
	return &cache{
		mu: sync.Mutex{}, grants: map[string]secrets.Grant{}, loads: map[loadKey]*load{},
	}
}

// has reports whether memory holds this version of the secret or a newer one.
func (c *cache) has(key loadKey) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	grant, found := c.grants[key.secretID]

	return found && grant.Version >= key.version
}

// get returns this version of the secret or a newer one. Callers that need the
// same load share it, and it goes on when they stop waiting.
func (c *cache) get(
	ctx context.Context, key loadKey, fetch func(context.Context) (secrets.Grant, error),
) (secrets.Grant, error) {
	c.mu.Lock()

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

// drop removes the secret. A load that still runs answers its callers, but no
// longer fills memory.
func (c *cache) drop(secretID string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.grants, secretID)
	maps.DeleteFunc(c.loads, func(key loadKey, _ *load) bool { return key.secretID == secretID })
}

func (c *cache) run(
	ctx context.Context, key loadKey, running *load,
	fetch func(context.Context) (secrets.Grant, error),
) {
	ctx, stop := context.WithTimeout(ctx, loadLimit)
	defer stop()

	running.grant, running.err = safego.Run(ctx, fetch)
	if running.err != nil && ctx.Err() != nil {
		// Otherwise a caller takes the end of the load for its own deadline.
		running.err = fmt.Errorf("%w: %w", port.ErrSecretStoreUnavailable, running.err)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	defer close(running.done)

	if c.loads[key] != running {
		return
	}

	delete(c.loads, key)

	if running.err == nil && c.grants[key.secretID].Version < running.grant.Version {
		c.grants[key.secretID] = running.grant
	}
}
