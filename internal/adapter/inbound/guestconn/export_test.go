// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import "time"

// Kept is how much c keeps of its calls and of their streams.
func (c *Control) Kept() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.execs.mu.Lock()
	defer c.execs.mu.Unlock()

	return len(c.execs.tunnels) + len(c.pending) + len(c.starts) + len(c.slots) + len(c.checks)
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
