// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package watchdog decides from one check to the next whether the server hangs.
package watchdog

import (
	"errors"
	"time"
)

// State is what the last check found.
type State string

// The states of the server. One or two missed answers in a row are [Silent], and
// three are [Restarted], or [Hangs] if it's too early for a restart. A [Paused]
// process is stopped by a signal or a debugger. [Down] means that the process that
// answered last is gone or about to end, or that none ever has.
const (
	Answers   State = "answers"
	Silent    State = "silent"
	Hangs     State = "hangs"
	Restarted State = "restarted"
	Paused    State = "paused"
	Down      State = "down"
)

const (
	limit = 3 // Misses in a row that make a hang.

	// Checks are 15 seconds apart and wait 5 seconds for an answer. After a longer
	// gap than this, the computer probably slept.
	longestGap = 45 * time.Second

	restartGap = time.Hour // From one restart to the next, at least.
)

// ErrBusy means that another check has the record.
var ErrBusy = errors.New("another check has the record")

// RecordError says why a record can't be read or saved.
type RecordError struct {
	Reason  string // Names no file, so a log can have it.
	Damaged bool   // There is a record, but it makes no sense.
	Err     error
}

func (e *RecordError) Error() string { return e.Err.Error() }

func (e *RecordError) Unwrap() error { return e.Err }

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

	// The next restart has to wait for an hour after this. It's the last restart, or a
	// later time from which nobody knows how long ago that was.
	RestartedAt time.Time `json:"restarted_at"`
}

// Next adds a check that saw the server as [Answers], [Silent], [Paused] or [Down].
// If that leaves [Restarted], the caller has to restart the server.
func (r Record) Next(seen State, now time.Time) Record {
	next := r
	next.State, next.CheckedAt = seen, now

	gap := now.Sub(r.CheckedAt)
	if seen != Silent || gap < 0 || gap > longestGap {
		next.Misses = 0
	}

	if gap < 0 { // Somebody set the clock back.
		next.RestartedAt = now
	}

	if seen == Answers {
		next.AnsweredAt = now
	}

	if seen == Silent {
		next.Misses++
	}

	if next.Misses >= limit {
		next.State = Hangs

		if now.Sub(next.RestartedAt) >= restartGap {
			next.State, next.RestartedAt, next.Misses = Restarted, now, 0
		}
	}

	return next
}

// NotRestarted corrects a [Restarted] record if nothing was restarted after all. The
// server still hangs then, and the next miss may restart it.
func (r Record) NotRestarted(last Record) Record {
	r.State, r.RestartedAt, r.Misses = Hangs, last.RestartedAt, limit

	return r
}
