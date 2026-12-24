// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package watchdog decides from one check to the next whether the server hangs.
package watchdog

import "time"

// State is what the last check found.
type State string

// The states of the server. One or two missed answers in a row are [Silent], and
// three are [Hangs]. A [Paused] process is stopped by a signal or a debugger.
// [Down] means that the process that answered last is gone, or that none ever has.
const (
	Answers State = "answers"
	Silent  State = "silent"
	Hangs   State = "hangs"
	Paused  State = "paused"
	Down    State = "down"
)

const (
	limit = 3 // Misses in a row that make a hang.

	// Checks are 15 seconds apart and wait 5 seconds for an answer. After a longer
	// gap than this, the computer probably slept.
	longestGap = 45 * time.Second
)

// Record is what one check leaves for the next one.
//
//nolint:tagliatelle // The file has the names of the watchdog's plan.
type Record struct {
	State      State     `json:"state"`
	PID        int       `json:"pid"`     // Of the process that answered last.
	Process    string    `json:"process"` // Tells it apart from a later one with the same ID.
	Misses     int       `json:"misses"`
	CheckedAt  time.Time `json:"checked_at"`
	AnsweredAt time.Time `json:"answered_at"`
}

// Next adds a check that saw the server as [Answers], [Silent], [Paused] or [Down].
func (r Record) Next(seen State, now time.Time) Record {
	next := r
	next.State, next.CheckedAt = seen, now

	gap := now.Sub(r.CheckedAt)
	if seen != Silent || gap < 0 || gap > longestGap {
		next.Misses = 0
	}

	if seen == Answers {
		next.AnsweredAt = now
	}

	if seen == Silent {
		next.Misses++
	}

	if next.Misses >= limit {
		next.State = Hangs
	}

	return next
}
