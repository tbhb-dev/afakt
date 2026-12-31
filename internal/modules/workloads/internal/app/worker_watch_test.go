// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

var errLook = errors.New("the database is away")

// looks records when the job looked at the reservations.
type looks struct {
	app.Store // Nil.

	at  []time.Time
	err error
}

func (l *looks) ReservedInstances(context.Context) ([]domain.InstanceRecord, error) {
	l.at = append(l.at, time.Now())

	return nil, l.err
}

// The job looks at once and then every five seconds, says a failure once, and
// looks no more after its stop. Without a store, it does nothing.
func TestWatch(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var logged strings.Builder

		seen := &looks{Store: nil, at: nil, err: errLook}
		start := time.Now()
		stop := app.Watch(t.Context(), slog.New(slog.NewTextHandler(&logged, nil)),
			app.Deps{Store: seen})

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

// watched is one reservation that a watcher judges a while after its instance.
type watched struct {
	name string
	// after is when the watcher looks, counted from the reservation.
	after time.Duration
	// change sets up the reservation, at the time of the look.
	change   func(*memory, time.Time)
	state    workloads.InstanceState
	refusals int
}

func listed(store *memory, at time.Time) {
	instance := store.instances["s"]
	instance.ListedReservation, instance.ProgressedAt = 1, at
	store.instances["s"] = instance
}

func watchedReservations() []watched {
	const late = domain.ContentWriteTime // Longer than the limit of a preparation.

	reports := func(store *memory, at time.Time) {
		row := store.rows["w"]
		row.ReportedAt = at
		store.rows["w"] = row
	}

	return []watched{
		{"a worker that reports", time.Second, func(m *memory, now time.Time) {
			reports(m, now)
		}, workloads.InstanceReserved, 0},
		{
			"a silent worker",
			late,
			func(*memory, time.Time) {},
			workloads.InstanceWithdrawn,
			0,
		},
		{"an unlisted instance", late, func(m *memory, now time.Time) {
			reports(m, now)
		}, workloads.InstanceWithdrawn, 1},
		{"a stalled preparation", late, func(m *memory, now time.Time) {
			reports(m, now)
			listed(m, now.Add(-late))
		}, workloads.InstanceWithdrawn, 1},
		{"a preparation that goes on", late, func(m *memory, now time.Time) {
			reports(m, now)
			listed(m, now)
		}, workloads.InstanceReserved, 0},
		{"a removed worker", late, func(m *memory, _ time.Time) {
			row := m.rows["w"]
			row.Removed = true
			m.rows["w"] = row
		}, workloads.InstanceReserved, 0},
	}
}

// Safety and liveness: a reservation that has gone silent or got no further is
// taken back, and no other one.
func TestWatcherWithdraws(t *testing.T) {
	t.Parallel()

	for _, test := range watchedReservations() {
		synctest.Test(t, func(t *testing.T) {
			store, since := oneInstance(), time.Now()
			watcher := app.NewWatcher(app.Deps{Store: store}, since)

			time.Sleep(test.after)
			test.change(store, time.Now())

			err := watcher.Look(t.Context(), time.Now())
			got := store.instance("s")

			if err != nil || got.State != test.state || got.Refusals != test.refusals ||
				len(store.broken) != 0 {
				t.Errorf(
					"%s: %v, %+v, %v",
					test.name,
					err,
					got.Instance,
					store.broken,
				)
			}
		})
	}
}

// A look that the store fails on says so.
func TestWatcherFails(t *testing.T) {
	t.Parallel()

	for _, fails := range []string{"ReservedInstances", callLockWorker, callSaveInstance} {
		synctest.Test(t, func(t *testing.T) {
			store := oneInstance()
			watcher := app.NewWatcher(app.Deps{Store: store}, time.Now())

			time.Sleep(domain.ContentWriteTime)

			row := store.rows["w"]
			row.ReportedAt = time.Now()
			store.rows["w"] = row
			store.fail = fails

			err := watcher.Look(t.Context(), time.Now())
			if !errors.Is(err, errDown) || store.instance("s").State != workloads.InstanceReserved {
				t.Errorf("failing %s: %v", fails, err)
			}
		})
	}
}

// A sweep that saw an older reservation cannot withdraw its replacement.
func TestWatcherLeavesReplacement(t *testing.T) {
	t.Parallel()

	store := oneInstance()
	seen := store.instances["s"]
	replacement := seen
	replacement.Reservation++
	store.instances["s"] = replacement

	watcher := app.NewWatcher(app.Deps{Store: earlierReservation{store, seen}}, time.Time{})
	err := watcher.Look(t.Context(), time.Now().Add(time.Hour))

	got := store.instance("s")
	if err != nil || got.State != workloads.InstanceReserved ||
		got.Reservation != replacement.Reservation {
		t.Errorf("the earlier sweep affected the replacement: %+v, %v", got, err)
	}
}

type earlierReservation struct {
	*memory

	seen domain.InstanceRecord
}

func (s earlierReservation) ReservedInstances(context.Context) ([]domain.InstanceRecord, error) {
	return []domain.InstanceRecord{s.seen}, nil
}
