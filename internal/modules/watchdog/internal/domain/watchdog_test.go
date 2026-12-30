// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"slices"
	"testing"
	"time"

	watchdog "go.tbhb.dev/afakt/internal/modules/watchdog/internal/domain"
)

func TestNext(t *testing.T) {
	t.Parallel()

	states := map[rune]watchdog.State{
		'A': watchdog.Answers, 's': watchdog.Silent, 'H': watchdog.Hangs,
		'R': watchdog.Restarted,
		'P': watchdog.Paused, 'D': watchdog.Down,
	}

	for name, test := range map[string]struct {
		seen, want string
		jump       time.Duration // Moves the clock before the third check.
	}{
		"a hang":                      {"AssssAs", "AssRsAs", 0},
		"an answer after two misses":  {"ssAsss", "ssAssR", 0},
		"the longest gap":             {"sss", "ssR", 25 * time.Second},
		"sleep":                       {"sssss", "ssssR", 26 * time.Second},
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

// A server that never answers again gets a restart after each full hour. When somebody
// sets the clock back by a day, that hour starts again.
func TestHourly(t *testing.T) {
	t.Parallel()

	const every, setBack = 15 * time.Second, 90 * time.Minute

	var record watchdog.Record

	got := make([]time.Duration, 0)

	for passed := time.Duration(0); passed < 3*time.Hour; passed += every {
		now := time.Date(2026, 12, 24, 5, 0, 0, 0, time.UTC).Add(passed)
		if passed >= setBack {
			now = now.AddDate(0, 0, -1)
		}

		record = record.Next(watchdog.Silent, now)
		if record.State == watchdog.Restarted {
			got = append(got, passed)
		}
	}

	want := []time.Duration{2 * every, time.Hour + 2*every, setBack + time.Hour}
	if !slices.Equal(got, want) {
		t.Errorf("restarts after %v, want %v", got, want)
	}
}
