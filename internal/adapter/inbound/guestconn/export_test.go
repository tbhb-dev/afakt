// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

// Kept is how much c keeps of its calls.
func (c *Control) Kept() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return len(c.pending) + len(c.starts) + len(c.slots)
}
