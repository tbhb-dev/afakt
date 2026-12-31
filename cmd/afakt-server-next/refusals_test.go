// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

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
	limit := newRefusalLimit(func() time.Time { return now })

	if first, again := limit.take("a"), limit.take("a"); first != 1 || again != 0 {
		t.Errorf("the first and the second: %d and %d", first, again)
	}

	written := 1

	for i := range 2 * refusalRecords {
		if limit.take(strconv.Itoa(i)) > 0 {
			written++
		}
	}

	if written != refusalRecords {
		t.Errorf("%d records in one minute", written)
	}

	now = now.Add(refusalWindow)

	if counted := limit.take("a"); counted != 2 {
		t.Errorf("after a minute: %d", counted)
	}

	now = now.Add(2 * refusalWindow)

	if counted := limit.take("b"); counted != 1 || len(limit.seen) != 1 {
		t.Errorf("after three: %d, and %d kinds kept", counted, len(limit.seen))
	}

	// A repeat that no record has yet doesn't keep its kind forever.
	limit.take("b")

	now = now.Add(refusalKept)

	limit.take("c")

	if len(limit.seen) != 1 {
		t.Errorf("after an hour: %d kinds kept", len(limit.seen))
	}
}
