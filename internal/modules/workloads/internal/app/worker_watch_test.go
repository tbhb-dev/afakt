// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

var errLook = errors.New("the database is away")

// looks records when the job looked at the reservations, and has the marked workers.
type looks struct {
	app.Store // Nil.

	at      []time.Time
	marked  []workloads.Unpolled
	cleared []string
	err     error
}

func (l *looks) ReservedStarts(context.Context) ([]domain.StartRecord, error) {
	l.at = append(l.at, time.Now())

	return nil, l.err
}

func (l *looks) NotPolling(context.Context) ([]workloads.Unpolled, error) { return l.marked, nil }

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

// The job looks at once and then every five seconds, says a failure once, and
// looks no more after its stop. Without a store, it does nothing.
func TestWatch(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var logged strings.Builder

		seen := &looks{nil, nil, nil, nil, errLook}
		start := time.Now()
		stop := app.Watch(t.Context(), slog.New(slog.NewTextHandler(&logged, nil)),
			app.Deps{Store: seen, Queue: new(temporal)})

		time.Sleep(16 * time.Second)
		synctest.Wait()
		stop()
		time.Sleep(time.Minute)

		if len(seen.at) != 4 || !seen.at[0].Equal(start) ||
			!seen.at[3].Equal(start.Add(15*time.Second)) {
			t.Errorf("got the looks %v", seen.at)
		}

		if lines := strings.Count(logged.String(), "\n"); lines != 1 {
			t.Errorf("got %d lines: %s", lines, logged.String())
		}
	})

	app.Watch(t.Context(), slog.Default(), app.Deps{})()
}

// Only a poll later than the mark clears it: not no poller, an older poll, or
// one at the same time. While Temporal is away, nothing gets cleared.
func TestWatcherClears(t *testing.T) {
	t.Parallel()

	const later = "later"

	since := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	seen := &looks{nil, nil, []workloads.Unpolled{
		{ID: "none", Since: since},
		{ID: oldPoll, Since: since},
		{ID: "same", Since: since},
		{ID: later, Since: since},
	}, nil, nil}
	server := new(temporal)
	server.last = map[string]time.Time{
		oldPoll: since.Add(-time.Second), "same": since, later: since.Add(time.Second),
	}
	watcher := app.NewWatcher(app.Deps{Store: seen, Queue: server}, since)

	look := func() {
		err := watcher.Look(t.Context(), since)
		if err != nil {
			t.Error(err)
		}
	}

	server.away = true

	look()

	if len(seen.cleared) != 0 || len(server.asked) != 0 {
		t.Errorf("without Temporal: cleared %v", seen.cleared)
	}

	server.away = false

	look()

	if !slices.Equal(seen.cleared, []string{later}) || server.asked[0] != "workloads/none none" {
		t.Errorf("cleared %v after %v", seen.cleared, server.asked)
	}
}

// watched is one reservation that a watcher judges a while after its start.
type watched struct {
	name string
	// after is when the watcher looks, counted from the reservation.
	after time.Duration
	// change sets up the reservation, at the time of the look.
	change func(*memory, *temporal, time.Time)
	state  workloads.StartState
	// refusals and marked say whether the next try waits and the worker is marked.
	refusals int
	marked   bool
}

func listed(store *memory, at time.Time) {
	start := store.starts["s"]
	start.ListedReservation, start.ProgressedAt = 1, at
	store.starts["s"] = start
}

func watchedReservations() []watched {
	const late = domain.ContentWriteTime // Longer than the limit of a preparation.

	reports := func(store *memory, at time.Time) {
		row := store.rows["w"]
		row.ReportedAt = at
		store.rows["w"] = row
	}

	return []watched{
		{"a worker that reports", time.Second, func(m *memory, _ *temporal, now time.Time) {
			reports(m, now)
		}, workloads.StartReserved, 0, false},
		{
			"a silent worker",
			late,
			func(*memory, *temporal, time.Time) {},
			workloads.StartWithdrawn,
			0,
			false,
		},
		{"an unlisted start", late, func(m *memory, _ *temporal, now time.Time) {
			reports(m, now)
		}, workloads.StartWithdrawn, 0, true},
		{"a stalled preparation", late, func(m *memory, _ *temporal, now time.Time) {
			reports(m, now)
			listed(m, now.Add(-late))
		}, workloads.StartWithdrawn, 1, false},
		{"a preparation that goes on", late, func(m *memory, _ *temporal, now time.Time) {
			reports(m, now)
			listed(m, now)
		}, workloads.StartReserved, 0, false},
		{"unlisted without Temporal", late, func(m *memory, s *temporal, now time.Time) {
			reports(m, now)

			s.away = true
		}, workloads.StartReserved, 0, false},
		{"a removed worker", late, func(m *memory, _ *temporal, _ time.Time) {
			row := m.rows["w"]
			row.Removed = true
			m.rows["w"] = row
		}, workloads.StartReserved, 0, false},
	}
}

// Safety and liveness: a reservation that has gone silent or got no further is
// taken back, and no other one.
func TestWatcherWithdraws(t *testing.T) {
	t.Parallel()

	for _, test := range watchedReservations() {
		synctest.Test(t, func(t *testing.T) {
			store, server, since := oneStart(), new(temporal), time.Now()
			watcher := app.NewWatcher(app.Deps{Store: store, Queue: server}, since)

			time.Sleep(test.after)
			test.change(store, server, time.Now())

			err := watcher.Look(t.Context(), time.Now())
			got := store.start("s")
			marked := !store.records["w"].NotPollingSince.IsZero()

			if err != nil || got.State != test.state || got.Refusals != test.refusals ||
				marked != test.marked || len(store.broken) != 0 {
				t.Errorf(
					"%s: %v, %+v, marked %t, %v",
					test.name,
					err,
					got.Start,
					marked,
					store.broken,
				)
			}
		})
	}
}

// A look that the store fails on says so.
func TestWatcherFails(t *testing.T) {
	t.Parallel()

	for _, fails := range []string{"ReservedStarts", callLockWorker, callSaveStart, "MarkNotPolling"} {
		synctest.Test(t, func(t *testing.T) {
			store := oneStart()
			watcher := app.NewWatcher(app.Deps{Store: store, Queue: new(temporal)}, time.Now())

			time.Sleep(domain.ContentWriteTime)

			row := store.rows["w"]
			row.ReportedAt = time.Now()
			store.rows["w"] = row
			store.fail = fails

			err := watcher.Look(t.Context(), time.Now())
			if !errors.Is(err, errDown) || store.start("s").State != workloads.StartReserved {
				t.Errorf("failing %s: %v", fails, err)
			}
		})
	}
}
