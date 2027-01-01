// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package audit

import (
	"strconv"
	"testing"
	"time"
)

// A stranger gets a record at once, then one for all repeats in a minute, and never
// more than the limit for all kinds together.
func TestRefusalLimit(t *testing.T) {
	t.Parallel()

	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	limit := NewRefusalLimit(func() time.Time { return now })

	if first, again := limit.Take("a"), limit.Take("a"); first != 1 || again != 0 {
		t.Errorf("the first and the second: %d and %d", first, again)
	}

	written := 1

	for i := range 2 * refusalRecords {
		if limit.Take(strconv.Itoa(i)) > 0 {
			written++
		}
	}

	if written != refusalRecords {
		t.Errorf("%d records in one minute", written)
	}

	now = now.Add(refusalWindow)

	if counted := limit.Take("a"); counted != 2 {
		t.Errorf("after a minute: %d", counted)
	}

	now = now.Add(2 * refusalWindow)

	if counted := limit.Take("b"); counted != 1 || len(limit.seen) != 1 {
		t.Errorf("after three: %d, and %d kinds kept", counted, len(limit.seen))
	}

	// A repeat that no record has yet doesn't keep its kind forever.
	limit.Take("b")

	now = now.Add(refusalKept)

	limit.Take("c")

	if len(limit.seen) != 1 {
		t.Errorf("after an hour: %d kinds kept", len(limit.seen))
	}
}

// A known kind waits too while others fill the minute, and a new minute alone doesn't
// get a kind its next record.
func TestRefusalLimitKnownKind(t *testing.T) {
	t.Parallel()

	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	limit := NewRefusalLimit(func() time.Time { return now })

	limit.Take("a")
	limit.Take("a")

	now = now.Add(refusalWindow)

	for i := range refusalRecords {
		limit.Take(strconv.Itoa(i))
	}

	if full := limit.Take("a"); full != 0 {
		t.Errorf("in a full minute: %d", full)
	}

	now = now.Add(refusalWindow)

	if counted := limit.Take("a"); counted != 3 {
		t.Errorf("in the next one: %d", counted)
	}

	now = now.Add(refusalWindow / 2)

	limit.Take("b")

	now = now.Add(refusalWindow / 2)

	if early := limit.Take("b"); early != 0 {
		t.Errorf("half a minute after its record: %d", early)
	}
}
