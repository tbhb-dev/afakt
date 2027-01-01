// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The limit on the records of repeated refusals. A cmd/ package uses it, so it's in the
// module's root: Go lets nothing outside the module import internal/, and a program's
// package exports only the names that RFC 0018 lists.

package audit

import (
	"sync"
	"time"
)

const (
	// Repeated refusals of one rule from one address count together for this long,
	// and all of them get at most this many records in it. A stranger can't fill
	// the disk that way.
	refusalWindow  = time.Minute
	refusalRecords = 100
	// A count that no later refusal has written is dropped after this long, so that
	// a stranger can't fill the server's memory either.
	refusalKept = time.Hour
)

// RefusalLimit counts repeated refusals together.
type RefusalLimit struct {
	now func() time.Time

	// The mutex guards the rest.
	mutex   sync.Mutex
	seen    map[string]*refusalSeen
	since   time.Time // The start of the present window.
	written int       // Records in it.
}

type refusalSeen struct {
	written time.Time // Of its last record.
	counted uint64    // Refusals since then.
}

// NewRefusalLimit makes a limit that reads the time from now.
func NewRefusalLimit(now func() time.Time) *RefusalLimit {
	limit := new(RefusalLimit)
	limit.now, limit.seen = now, map[string]*refusalSeen{}

	return limit
}

// Take counts one refusal of a kind. It returns how many refusals the record of this
// one stands for, or 0 if it gets none.
func (l *RefusalLimit) Take(kind string) uint64 {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	now := l.now()
	if now.Sub(l.since) >= refusalWindow {
		l.since, l.written = now, 0

		for old, seen := range l.seen {
			idle := now.Sub(seen.written)
			if idle >= refusalKept || idle >= refusalWindow && seen.counted == 0 {
				delete(l.seen, old)
			}
		}
	}

	seen := l.seen[kind]
	if seen == nil {
		if l.written >= refusalRecords {
			return 0
		}

		seen = new(refusalSeen)
		l.seen[kind] = seen
	}

	seen.counted++

	if l.written >= refusalRecords || now.Sub(seen.written) < refusalWindow {
		return 0
	}

	counted := seen.counted
	seen.written, seen.counted = now, 0
	l.written++

	return counted
}
