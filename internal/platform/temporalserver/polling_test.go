// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver_test

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"go.tbhb.dev/afakt/internal/platform/temporalserver"
)

// buildName is the version that TestStartNamesBuild expects, because a start of
// Temporal sets the worker name of the whole process.
const buildName = "v1.2.3"

// stopOnce stops run at its first call.
func stopOnce(t *testing.T, run temporalserver.Running) func() {
	t.Helper()

	return sync.OnceFunc(func() {
		err := run.Stop()
		if err != nil {
			t.Error(err)
		}
	})
}

// LastPoll counts only the poller with the identity, keeps its last time after
// it has stopped, and fails while Temporal is away.
func TestLastPoll(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	run, err := temporalserver.Open(ctx, "", "", buildName, "", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}

	stop := stopOnce(t, run)
	defer stop()

	const queue, identity = "workloads/worker_1", "worker_1"

	lastPoll := func(of string) time.Time {
		last, err := run.LastPoll(ctx, queue, of)
		if err != nil {
			t.Fatal(err)
		}

		return last
	}

	if last := lastPoll(identity); !last.IsZero() {
		t.Errorf("without a poller: %s", last)
	}

	began := time.Now()

	pollOnce(ctx, t, run, queue, identity)

	// What the server does with a mark: only a later poll counts.
	mark, old := time.Now(), lastPoll(identity)
	// Temporal can still note the end of the stopped poller's last request.
	for old.After(mark) {
		mark, old = time.Now(), lastPoll(identity)
	}

	if old.Before(began.Add(-time.Second)) {
		t.Errorf("after a poll: %s, began at %s", old, began)
	}

	if last := lastPoll("another"); !last.IsZero() {
		t.Errorf("another identity: %s", last)
	}

	pollOnce(ctx, t, run, queue, identity)

	if later := lastPoll(identity); !later.After(mark) {
		t.Errorf("after another poll: %s, marked at %s", later, mark)
	}

	stop()

	ask, done := context.WithTimeout(ctx, 5*time.Second)
	defer done()

	_, err = run.LastPoll(ask, queue, identity)
	if err == nil {
		t.Error("an answer from a stopped Temporal")
	}
}

// pollOnce runs a poller of its own until Temporal knows of it.
func pollOnce(
	ctx context.Context, t *testing.T, run temporalserver.Running, queue, identity string,
) {
	t.Helper()

	var opts client.Options

	opts.HostPort, opts.Namespace = run.Address(), run.Namespace()

	conn, err := client.DialContext(ctx, opts)
	if err != nil || conn == nil {
		panic(err) // The analyzer needs a terminating path.
	}

	defer conn.Close()

	var options worker.Options

	options.Identity = identity
	poller := worker.New(conn, queue, options)
	poller.RegisterActivity(func(context.Context) error { return nil })

	err = poller.Start()
	if err != nil {
		t.Fatal(err)
	}

	defer poller.Stop()

	began := time.Now()

	for ctx.Err() == nil {
		last, err := run.LastPoll(ctx, queue, identity)
		if err != nil {
			t.Fatal(err)
		}

		// Only a poll of this poller counts, and not an earlier one's.
		if last.After(began) {
			return
		}

		time.Sleep(100 * time.Millisecond)
	}
}
