// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"maps"
	"slices"
	"time"
)

// Kept is how much c keeps of its calls and of their streams.
func (c *Control) Kept() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.execs.mu.Lock()
	defer c.execs.mu.Unlock()

	return len(c.execs.tunnels) + len(c.pending) + len(c.starts) + len(c.slots) + len(c.checks)
}

// Abandoned reports how many sent-and-abandoned call IDs c keeps.
func (c *Control) Abandoned() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.abandoned.len()
}

// PendingIDs returns the IDs of calls currently waiting in pending.
func (c *Control) PendingIDs() []string {
	c.mu.Lock()
	defer c.mu.Unlock()

	return slices.Collect(maps.Keys(c.pending))
}

// SetAbandonedLimit sets the maximum number of retained abandoned IDs.
func (c *Control) SetAbandonedLimit(limit int) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.abandoned.limit = limit
}

// Notices reports queued cancel notices and occupied call slots.
func (c *Control) Notices() (int, int) { return len(c.cancels), len(c.slots) }

// DelayLimits lets the timers of the streams that aren't open fire after delay, as
// on a busy machine.
func (c *Control) DelayLimits(delay time.Duration) {
	c.execs.mu.Lock()
	defer c.execs.mu.Unlock()

	for _, entry := range c.execs.tunnels {
		entry.limit.Reset(delay)
	}
}
