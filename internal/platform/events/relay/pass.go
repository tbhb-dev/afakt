// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package relay

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nats-io/nats.go/jetstream"
	"go.temporal.io/sdk/activity"

	"go.tbhb.dev/afakt/internal/platform/events"
	"go.tbhb.dev/afakt/internal/platform/events/nats"
)

const (
	// A change's event is in the stream about this long after the change, at most.
	passPause     = time.Second
	publishLimit  = 5 * time.Second
	databaseLimit = 10 * time.Second
	setUpLimit    = 5 * time.Second
	// How long the outbox keeps a published row.
	keepPublished = 24 * time.Hour
)

var errRows = errors.New("rows weren't published")

// relayOutbox is the relay's activity. It makes one pass after another until ctx
// ends. A failure ends nothing: the rows wait for a later pass.
func (r Relay) relayOutbox(ctx context.Context) error {
	beat := func() { activity.RecordHeartbeat(ctx) }
	failing := false

	for {
		err := r.turn(ctx, failing, beat)

		if ctx.Err() != nil {
			return fmt.Errorf("the outbox relay stopped: %w", context.Cause(ctx))
		}

		r.report(ctx, failing, err)
		failing = err != nil

		beat()

		select {
		case <-ctx.Done():
		case <-time.After(passPause):
		}
	}
}

// report says when the relay starts to fail, and when it works again. It doesn't
// repeat itself every second while NATS or the database is away.
func (r Relay) report(ctx context.Context, failed bool, err error) {
	switch {
	case err != nil && !failed:
		r.log.ErrorContext(ctx, r.failure(), "error", err)
	case err == nil && failed:
		r.log.InfoContext(ctx, "the outbox relay works again")
	}
}

// failure is what report says about a relay that starts to fail. The embedded
// NATS keeps the first error of turning on JetStream, so no later try helps
// after one.
func (r Relay) failure() string {
	if r.bus.EnableStreams() != nil {
		return "the outbox relay failed, and its events wait until you repair the cause " +
			"and restart the server"
	}

	return "the outbox relay failed, and tries again"
}

// turn makes one pass. After a failure it first sets up the stream if NATS
// doesn't have it, as a new or emptied NATS doesn't.
func (r Relay) turn(ctx context.Context, failed bool, beat func()) error {
	var setUp error

	if failed && !r.hasStream(ctx) {
		beat()

		limited, cancel := context.WithTimeout(ctx, setUpLimit)
		defer cancel()

		setUp = r.SetUpStream(limited)

		beat()
	}

	return errors.Join(setUp, r.pass(ctx, beat))
}

// hasStream says whether NATS answers that it has the stream.
func (r Relay) hasStream(ctx context.Context) bool {
	limited, cancel := context.WithTimeout(ctx, setUpLimit)
	defer cancel()

	streams, err := r.bus.JetStream()
	if err == nil {
		_, err = streams.Stream(limited, streamName)
	}

	return err == nil
}

// outcome is what a pass couldn't do.
type outcome struct {
	rows int
	// first is why the first of these rows wasn't published.
	first error
	// database are the failures to mark and to delete rows, and to read them.
	database error
}

func (o outcome) err() error {
	var rows error

	if o.rows > 0 {
		rows = fmt.Errorf("%d %w, the first one: %w", o.rows, errRows, o.first)
	}

	return errors.Join(rows, o.database)
}

// pass publishes the unpublished rows, page by page, and then deletes old
// published ones. A row that fails stays for the next pass, and the pass goes on
// after it. Each pass starts from the first row, because a transaction can
// commit a row with an earlier ID than rows that are published already.
func (r Relay) pass(ctx context.Context, beat func()) error {
	var failed outcome

	streams, err := r.bus.JetStream()
	if err != nil {
		return fmt.Errorf("publish the outbox: %w", err)
	}

	after := ""

	for ctx.Err() == nil {
		page, err := r.read(ctx, after)
		if err != nil {
			failed.database = errors.Join(failed.database, err)

			break
		}

		beat()

		published := publishPage(ctx, streams, page, &failed, beat)
		failed.database = errors.Join(failed.database, r.mark(ctx, published))

		beat()

		if len(page) < r.page {
			break
		}

		after = page[len(page)-1].ID
	}

	limited, cancel := context.WithTimeout(ctx, databaseLimit)
	defer cancel()

	failed.database = errors.Join(failed.database, r.outbox.DeletePublished(limited, keepPublished))

	return failed.err()
}

func (r Relay) read(ctx context.Context, after string) ([]events.Message, error) {
	limited, cancel := context.WithTimeout(ctx, databaseLimit)
	defer cancel()

	page, err := r.outbox.Pending(limited, after, r.page)
	if err != nil {
		return nil, fmt.Errorf("read a page: %w", err)
	}

	return page, nil
}

// mark also runs when ctx has ended, so that a stop doesn't publish the rows
// again that NATS has confirmed.
func (r Relay) mark(ctx context.Context, published []string) error {
	limited, cancel := context.WithTimeout(context.WithoutCancel(ctx), databaseLimit)
	defer cancel()

	err := r.outbox.MarkPublished(limited, published)
	if err != nil {
		return fmt.Errorf("mark a page: %w", err)
	}

	return nil
}

// publishPage publishes each row of a page, and returns the IDs of those that
// NATS confirmed. It counts the others in failed.
func publishPage(
	ctx context.Context, streams nats.Client, page []events.Message, failed *outcome, beat func(),
) []string {
	published := make([]string, 0, len(page))

	for _, message := range page {
		if ctx.Err() != nil {
			break
		}

		err := publish(ctx, streams, message)
		if err == nil {
			published = append(published, message.ID)
		} else {
			failed.rows++
			failed.first = cmp.Or(failed.first, err)
		}

		beat()
	}

	return published
}

// publish sends a row under its ID, so that NATS drops a repeat, and waits until
// NATS has confirmed it.
func publish(ctx context.Context, streams nats.Client, message events.Message) error {
	limited, cancel := context.WithTimeout(ctx, publishLimit)
	defer cancel()

	_, err := streams.Publish(limited, message.Subject, message.Document,
		jetstream.WithMsgID(message.ID), jetstream.WithExpectStream(streamName))
	if err != nil {
		return nats.StreamError("publish row "+message.ID, err)
	}

	return nil
}
