// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"testing"
	"testing/synctest"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

// committedEnd is an instance's end as a database with READ COMMITTED shows it: a
// reader doesn't wait for the writer, and sees the end only after the commit.
type committedEnd struct {
	mu    sync.Mutex
	ended bool
}

// run is a transaction that stores the end at its commit.
func (c *committedEnd) run(ctx context.Context, work func(context.Context) error) error {
	err := work(ctx)
	if err != nil {
		return err
	}

	runtime.Gosched() // Lets a request in before the commit.

	c.mu.Lock()
	defer c.mu.Unlock()

	c.ended = true

	return nil
}

func (c *committedEnd) read() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.ended
}

func endInstance(
	t *testing.T, requests *app.InstanceRequests, instanceID string,
	run func(context.Context, func(context.Context) error) error,
) {
	t.Helper()

	err := requests.InTx(t.Context(), run, func(ctx context.Context) error {
		return app.NoteEnd(ctx, instanceID)
	})
	if err != nil {
		t.Error(err)
	}
}

// runsOnly is a transaction that only runs its work.
func runsOnly(ctx context.Context, work func(context.Context) error) error { return work(ctx) }

// A request that enters while its instance ends finds the end in its check, or
// gets cut.
func TestInstanceRequestBesideEnd(t *testing.T) {
	t.Parallel()

	requests := app.NewInstanceRequests()

	for range 5000 {
		var (
			record  committedEnd
			both    sync.WaitGroup
			slipped bool
		)

		start, ended := make(chan struct{}), make(chan struct{})

		both.Go(func() {
			<-start

			ctx, done := requests.Enter(t.Context(), "s")
			defer done()

			refused := record.read()

			<-ended

			slipped = !refused && !errors.Is(context.Cause(ctx), workloads.ErrInstanceEnded)
		})
		both.Go(func() {
			defer close(ended)

			<-start

			endInstance(t, requests, "s", record.run)
		})

		close(start)
		both.Wait()

		if slipped {
			t.Fatal("a request passed its check and stays open after the end")
		}
	}
}

// An end that a transaction only notes cuts nothing until the outermost one has
// committed, and only the requests of that instance.
func TestInstanceRequestsCutAfterCommit(t *testing.T) {
	t.Parallel()

	requests := app.NewInstanceRequests()
	ended, done := requests.Enter(t.Context(), "s")
	other, otherDone := requests.Enter(t.Context(), "t")

	defer done()
	defer otherDone()

	uncut := func() {
		t.Helper()

		if ended.Err() != nil || other.Err() != nil {
			t.Fatal("cut without a committed end")
		}
	}
	note := func(ctx context.Context) error { return app.NoteEnd(ctx, "s") }

	err := requests.InTx(t.Context(), runsOnly, func(ctx context.Context) error {
		return errors.Join(note(ctx), errDown)
	})
	if !errors.Is(err, errDown) {
		t.Fatal(err)
	}

	uncut()

	commitFails := func(ctx context.Context, work func(context.Context) error) error {
		return errors.Join(work(ctx), errDown)
	}

	err = requests.InTx(t.Context(), commitFails, note)
	if !errors.Is(err, errDown) {
		t.Fatal(err)
	}

	uncut()

	if app.NoteEnd(t.Context(), "s") == nil {
		t.Error("noted an end that nothing cuts for")
	}

	err = requests.InTx(t.Context(), runsOnly, func(ctx context.Context) error {
		err := requests.InTx(ctx, runsOnly, note)

		uncut()

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	if !errors.Is(context.Cause(ended), workloads.ErrInstanceEnded) || other.Err() != nil {
		t.Errorf("got %v and %v", context.Cause(ended), context.Cause(other))
	}
}

// A client that went away is told apart from an instance that ended.
func TestInstanceRequestWhoseClientLeft(t *testing.T) {
	t.Parallel()

	requests := app.NewInstanceRequests()
	client, leave := context.WithCancel(t.Context())
	ctx, done := requests.Enter(client, "s")

	defer done()

	leave()
	endInstance(t, requests, "s", runsOnly)

	cause := context.Cause(ctx)
	if !errors.Is(cause, context.Canceled) {
		t.Errorf("got the cause %v", cause)
	}
}

// A request that ignores its context, with a hook that doesn't return, holds up
// neither the end nor the next one. Each hook runs at once.
func TestInstanceRequestsCutDoesNotWait(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		requests := app.NewInstanceRequests()
		release := make(chan struct{})

		var hooks sync.WaitGroup

		hooked := map[string]bool{}

		var lock sync.Mutex

		for _, instance := range []string{"s", "t"} {
			ctx, _ := requests.Enter(t.Context(), instance) // It never calls done.

			hooks.Add(1)
			context.AfterFunc(ctx, func() {
				defer hooks.Done()

				lock.Lock()
				hooked[instance] = true
				lock.Unlock()

				<-release
			})
		}

		for _, instance := range []string{"s", "t"} {
			endInstance(t, requests, instance, runsOnly)
			synctest.Wait()

			lock.Lock()
			if !hooked[instance] {
				t.Errorf("the hook of %s hasn't run", instance)
			}
			lock.Unlock()
		}

		close(release)
		hooks.Wait()
	})
}
