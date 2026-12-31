// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package serverlinktest stands in for the server and the computer's clock in tests of a proxy's way to the server.
package serverlinktest

import (
	"slices"
	"sync"
	"time"
)

// Clock is a clock that a test sets. It stands still until [Clock.Advance].
type Clock struct {
	mutex   sync.Mutex
	now     time.Duration
	waiting []*timer
	asked   []time.Duration
}

type timer struct {
	at    time.Duration
	fires chan time.Time
}

// NewClock returns a clock that stands at one hour.
func NewClock() *Clock {
	return &Clock{mutex: sync.Mutex{}, now: time.Hour, waiting: nil, asked: nil}
}

// Now is the time that the test has set.
func (c *Clock) Now() time.Duration {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	return c.now
}

// After receives once the clock has moved on by wait.
func (c *Clock) After(wait time.Duration) <-chan time.Time {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	made := &timer{at: c.now + wait, fires: make(chan time.Time, 1)}
	c.asked = append(c.asked, wait)

	if wait <= 0 {
		made.fires <- time.Time{}
	} else {
		c.waiting = append(c.waiting, made)
	}

	return made.fires
}

// Advance moves the clock on, and fires each timer that's due.
func (c *Clock) Advance(by time.Duration) {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	c.now += by
	c.waiting = slices.DeleteFunc(c.waiting, func(waiting *timer) bool {
		due := waiting.at <= c.now
		if due {
			waiting.fires <- time.Time{}
		}

		return due
	})
}

// Waits returns how long each timer so far was for, in order.
func (c *Clock) Waits() []time.Duration {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	return slices.Clone(c.asked)
}
