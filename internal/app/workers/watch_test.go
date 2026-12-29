// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workers_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/domain/worker"
)

var errLook = errors.New("the database is away")

// looks records each look of the job, and has the marked workers.
type looks struct {
	now, watching, answering []time.Time
	marked                   []worker.Unpolled
	cleared                  []string
	err                      error
}

func (l *looks) WithdrawStale(_ context.Context, now, watching, answering time.Time) error {
	l.now, l.watching = append(l.now, now), append(l.watching, watching)
	l.answering = append(l.answering, answering)

	return l.err
}

func (l *looks) NotPolling(context.Context) ([]worker.Unpolled, error) { return l.marked, nil }

func (l *looks) ClearNotPolling(_ context.Context, id string, _ time.Time) error {
	l.cleared = append(l.cleared, id)

	return nil
}

// temporal answers as a test sets it, and keeps what it was asked.
type temporal struct {
	away  bool
	last  map[string]time.Time
	asked []string
}

func (s *temporal) Healthy(context.Context) bool { return !s.away }

func (s *temporal) LastPoll(_ context.Context, queue, identity string) (time.Time, error) {
	s.asked = append(s.asked, queue+" "+identity)

	if s.away {
		return time.Time{}, errLook
	}

	return s.last[identity], nil
}

// The job looks at once and then every five seconds, counts from its own start,
// says a failure once, and looks no more after its stop.
func TestWatch(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var logged strings.Builder

		seen := new(looks)
		seen.err = errLook

		start := time.Now()
		stop := workers.Watch(t.Context(), slog.New(slog.NewTextHandler(&logged, nil)), seen,
			new(temporal))

		time.Sleep(16 * time.Second)
		synctest.Wait()
		stop()
		time.Sleep(time.Minute)

		if len(seen.now) != 4 || !seen.now[0].Equal(start) ||
			!seen.now[3].Equal(start.Add(15*time.Second)) || !seen.watching[3].Equal(start) ||
			!seen.answering[3].Equal(start) {
			t.Errorf("got the looks %v since %v", seen.now, seen.watching)
		}

		if lines := strings.Count(logged.String(), "\n"); lines != 1 {
			t.Errorf("got %d lines: %s", lines, logged.String())
		}
	})
}

// Only a poll later than the mark clears it: not no poller, an older poll, or
// one at the same time. While Temporal is away, nothing gets cleared, and the
// time without it doesn't count for a new mark.
func TestWatcherClears(t *testing.T) {
	t.Parallel()

	const later = "later"

	since := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	seen := new(looks)
	seen.marked = []worker.Unpolled{
		{ID: "none", Since: since},
		{ID: "old", Since: since},
		{ID: "same", Since: since},
		{ID: later, Since: since},
	}
	server := new(temporal)
	server.last = map[string]time.Time{
		"old": since.Add(-time.Second), "same": since, later: since.Add(time.Second),
	}
	watcher := workers.NewWatcher(seen, server, since)

	look := func(minute int) {
		err := watcher.Look(t.Context(), since.Add(time.Duration(minute)*time.Minute))
		if err != nil {
			t.Error(err)
		}
	}

	server.away = true

	look(1)

	if len(seen.cleared) != 0 || len(server.asked) != 0 || !seen.answering[0].IsZero() {
		t.Errorf("without Temporal: cleared %v, answering %s", seen.cleared, seen.answering[0])
	}

	server.away = false

	look(2)
	look(3)

	back := since.Add(2 * time.Minute)
	if !seen.answering[1].Equal(back) || !seen.answering[2].Equal(back) {
		t.Errorf("Temporal answers since %v, want %s", seen.answering[1:], back)
	}

	if !slices.Equal(seen.cleared, []string{later, later}) ||
		server.asked[0] != "workloads/none none" {
		t.Errorf("cleared %v after %v", seen.cleared, server.asked)
	}
}
