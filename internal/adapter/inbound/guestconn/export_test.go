// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

// Kept is how much c keeps of its calls and of their streams.
func (c *Control) Kept() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.execs.mu.Lock()
	defer c.execs.mu.Unlock()

	return len(c.execs.tunnels) + len(c.pending) + len(c.starts) + len(c.slots)
}
