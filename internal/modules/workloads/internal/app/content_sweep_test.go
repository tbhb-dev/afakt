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

var errFull = errors.New("full")

// expiring is a database whose look for expired content fails as a test says.
type expiring struct {
	app.Store

	answers []error
	looks   int
}

func (r *expiring) ExpiredContent(context.Context, time.Time, time.Time, string) ([]string, error) {
	answer := r.answers[min(r.looks, len(r.answers)-1)]
	r.looks++

	return nil, answer
}

func (r *expiring) DeletingContent(context.Context, string) ([]workloads.Content, error) {
	return nil, nil
}

func (r *expiring) DeploymentID(context.Context) (string, error) { return deployment, nil }

// nothing is an object store without any leftover.
type nothing struct{ app.ContentStore }

func (nothing) RemoveLeftovers(
	context.Context,
	string,
	time.Time,
	app.Recorded,
) error {
	return nil
}

func sweeper(records app.Store, objects app.ContentStore) *app.ContentService {
	return app.NewContentService(app.Deps{Store: records, Content: objects}, "project", time.Now)
}

// A failed sweep gets logged once for each change, and the next one tries again
// after the interval.
func TestRunLogsEachChangeOnce(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		records := &expiring{nil, []error{errDown, errDown, errFull, nil, nil, errDown}, 0}

		var logged strings.Builder

		service := sweeper(records, nothing{nil})

		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})

		go func() {
			defer close(done)

			service.Run(ctx, slog.New(slog.NewTextHandler(&logged, nil)), time.Minute)
		}()

		time.Sleep(5*time.Minute + time.Second)
		cancel()
		<-done

		if records.looks != 6 {
			t.Errorf("got %d sweeps, want 6", records.looks)
		}

		for message, want := range map[string]int{
			"error=down": 2, "error=full": 1, "cleaned up workload content again": 1,
		} {
			if got := strings.Count(logged.String(), message); got != want {
				t.Errorf("%q logged %d times, want %d:\n%s", message, got, want, logged.String())
			}
		}
	})
}

// Only a server that alone holds its database sweeps, and the sweeps end with the
// context of the lock.
func TestStartSweepsWithTheLock(t *testing.T) {
	t.Parallel()

	for _, sole := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			records := &expiring{nil, []error{nil}, 0}
			ctx, lose := context.WithCancel(t.Context())
			service := sweeper(records, nothing{nil})
			stop := service.Start(ctx, slog.New(slog.DiscardHandler), sole)

			time.Sleep(domain.ContentSweepInterval + time.Second)
			lose()
			synctest.Wait()

			atLoss := records.looks

			time.Sleep(2 * domain.ContentSweepInterval)
			stop()

			want := map[bool]int{false: 0, true: 2}[sole]
			if atLoss != want || records.looks != want {
				t.Errorf("sole %t: %d sweeps before the loss and %d after, want %d",
					sole, atLoss, records.looks-atLoss, want)
			}
		})
	}

	var none *app.ContentService

	none.Start(t.Context(), slog.Default(), true)()
}

// stuck is a database with content to delete from a store that's down.
type stuck struct {
	app.Store

	rows []workloads.Content
}

func (*stuck) DeploymentID(context.Context) (string, error) { return deployment, nil }

func (*stuck) ExpiredContent(context.Context, time.Time, time.Time, string) ([]string, error) {
	return nil, nil
}

func (s *stuck) DeletingContent(_ context.Context, after string) ([]workloads.Content, error) {
	if after != "" {
		return nil, nil
	}

	return s.rows, nil
}

type down struct{ nothing }

func (down) Remove(context.Context, string, string) error { return errDown }

// A sweep's error says each cause once, so that more expired content doesn't
// make it another error.
func TestSweepSaysEachCauseOnce(t *testing.T) {
	t.Parallel()

	var first, second workloads.Content

	first.ID, second.ID = "first", "second"
	records := &stuck{nil, []workloads.Content{first}}
	service := sweeper(records, down{nothing{nil}})

	one := service.Sweep(t.Context())

	records.rows = append(records.rows, second)
	two := service.Sweep(t.Context())

	if !errors.Is(one, errDown) || two == nil || one.Error() != two.Error() ||
		!strings.Contains(one.Error(), "delete first") {
		t.Errorf("got %v, then %v", one, two)
	}
}

// leftovers is an object store that notes how it was asked for leftovers.
type leftovers struct {
	app.ContentStore

	prefix string
	before time.Time
	found  bool
	err    error
}

func (l *leftovers) RemoveLeftovers(
	ctx context.Context, prefix string, before time.Time, recorded app.Recorded,
) error {
	l.prefix, l.before = prefix, before
	l.found, _ = recorded(ctx, "name", fakeNUID)

	return l.err
}

// known is a database with nothing to delete and one recorded object.
type known struct{ stuck }

func (*known) HasContent(_ context.Context, name, nuid string) (bool, error) {
	return name == "name" && nuid == fakeNUID, nil
}

// Safety: a sweep asks for leftovers only of its own database's objects, only for
// those that are an hour old, and the object store asks the records about each.
func TestSweepLeftovers(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		store := &leftovers{nil, "", time.Time{}, false, nil}
		service := sweeper(&known{stuck{nil, nil}}, store)

		err := service.Sweep(t.Context())
		if err != nil || store.prefix != deployment+"/" || !store.found ||
			!store.before.Equal(time.Now().Add(-domain.LeftoverAge)) {
			t.Errorf("asked for %q before %s: %v", store.prefix, store.before, err)
		}

		store.err = errDown

		err = service.Sweep(t.Context())
		if !errors.Is(err, errDown) || err.Error() != "look for leftovers: down" {
			t.Errorf("got %v", err)
		}
	})
}
