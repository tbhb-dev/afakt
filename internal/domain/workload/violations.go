// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import "time"

const (
	// ViolationLimit is how many protocol violations of a guest, within
	// ViolationWindow, call for action.
	ViolationLimit = 3
	// ViolationWindow is how far back a violation still counts, its end
	// included.
	ViolationWindow = 10 * time.Minute
)

// ViolationCounter counts the protocol violations of the guest of one boot, so
// a new boot needs a new one. The zero value is ready to use. It isn't safe for
// concurrent use.
type ViolationCounter struct {
	times []time.Time // the newest ViolationLimit at most, in order
}

// Record adds a violation at now, and reports whether ViolationLimit or more of
// them, this one included, are within ViolationWindow. A now before the last
// recorded time counts as that time, so a clock that goes back loses nothing.
func (c *ViolationCounter) Record(now time.Time) bool {
	if n := len(c.times); n > 0 && now.Before(c.times[n-1]) {
		now = c.times[n-1]
	}

	c.times = append(c.times, now)
	c.times = c.times[max(0, len(c.times)-ViolationLimit):]

	return len(c.times) == ViolationLimit && now.Sub(c.times[0]) <= ViolationWindow
}
