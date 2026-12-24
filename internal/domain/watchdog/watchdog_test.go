// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package watchdog_test

import (
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/watchdog"
)

func TestNext(t *testing.T) {
	t.Parallel()

	states := map[rune]watchdog.State{
		'A': watchdog.Answers, 's': watchdog.Silent, 'H': watchdog.Hangs,
		'P': watchdog.Paused, 'D': watchdog.Down,
	}

	for name, test := range map[string]struct {
		seen, want string
		jump       time.Duration // Moves the clock before the third check.
	}{
		"a hang":                      {"AssssAs", "AssHHAs", 0},
		"an answer after two misses":  {"ssAsss", "ssAssH", 0},
		"the longest gap":             {"sss", "ssH", 25 * time.Second},
		"sleep":                       {"sssss", "ssssH", 26 * time.Second},
		"a clock that was set back":   {"sssss", "ssssH", -time.Hour},
		"a debugger":                  {"ssPss", "ssPss", 0},
		"a crash":                     {"AssDDA", "AssDDA", 0},
		"a server that never answers": {"DDDD", "DDDD", 0},
	} {
		var record watchdog.Record

		now, answered := time.Date(2026, 12, 24, 5, 0, 0, 0, time.UTC), time.Time{}

		for check, seen := range test.seen {
			now = now.Add(20 * time.Second)
			if check == 2 {
				now = now.Add(test.jump)
			}

			if seen == 'A' {
				answered = now
			}

			record = record.Next(states[seen], now)

			if record.State != states[rune(test.want[check])] ||
				record.CheckedAt != now || record.AnsweredAt != answered {
				t.Errorf("%s: check %d of %s at %v left %+v", name, check, test.seen, now, record)
			}
		}
	}
}
