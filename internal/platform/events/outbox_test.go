// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package events_test

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/events"
)

// rows records count changes, and returns their rows in ID order.
func (m module) rows(t *testing.T, outbox events.Outbox, count int) []events.Message {
	t.Helper()

	must(t, m.handle.InTx(t.Context(), func(ctx context.Context) error {
		for revision := range count {
			change := projectChange()
			// Only the first revision can come from outside.
			change.Revision, change.SourceURL = uint64(revision)+1, ""

			err := m.create(ctx, change)
			if err != nil {
				return err
			}
		}

		return nil
	}))

	return pending(t, outbox, "", count)
}

func pending(t *testing.T, outbox events.Outbox, after string, limit int) []events.Message {
	t.Helper()

	found, err := outbox.Pending(t.Context(), after, limit)
	must(t, err)

	return found
}

func identifiers(messages []events.Message) []string {
	found := make([]string, len(messages))
	for i, message := range messages {
		found[i] = message.ID
	}

	return found
}

func TestPending(t *testing.T) {
	t.Parallel()

	onBoth(t, func(t *testing.T, env module) {
		t.Helper()

		outbox := events.NewOutbox(env.handle)
		if found := pending(t, outbox, "", 10); len(found) != 0 {
			t.Fatalf("an empty outbox has %d rows", len(found))
		}

		all := env.rows(t, outbox, 5)

		ordered := identifiers(all)
		if !slices.IsSorted(ordered) || len(ordered) != 5 {
			t.Fatalf("rows %v, want five in ID order", ordered)
		}

		if got := identifiers(pending(t, outbox, "", 2)); !slices.Equal(got, ordered[:2]) {
			t.Errorf("the first page is %v, want %v", got, ordered[:2])
		}

		if got := identifiers(pending(t, outbox, ordered[1], 10)); !slices.Equal(got, ordered[2:]) {
			t.Errorf("after the second row come %v, want %v", got, ordered[2:])
		}

		first := all[0]
		if want := "afakt.events." + projectID + ".project." + projectID; first.Subject != want {
			t.Errorf("subject %s, want %s", first.Subject, want)
		}

		if !strings.Contains(string(first.Document), first.ID) {
			t.Errorf("document %s doesn't have the row's ID %s", first.Document, first.ID)
		}
	})
}

func TestMarkPublished(t *testing.T) {
	t.Parallel()

	onBoth(t, func(t *testing.T, env module) {
		t.Helper()

		outbox := events.NewOutbox(env.handle)
		ordered := identifiers(env.rows(t, outbox, 3))

		must(t, outbox.MarkPublished(t.Context(), nil))
		must(t, outbox.MarkPublished(t.Context(), []string{ordered[0], ordered[2]}))

		if got := identifiers(pending(t, outbox, "", 10)); !slices.Equal(got, ordered[1:2]) {
			t.Errorf("unpublished rows %v, want %v", got, ordered[1:2])
		}

		// A row keeps the time of its first mark.
		env.publishedAgo(t, ordered[0], time.Hour)

		const published = "SELECT published_at FROM outbox_messages WHERE id=$1"

		before := env.text(t, published, ordered[0])
		must(t, outbox.MarkPublished(t.Context(), ordered[:1]))

		if after := env.text(t, published, ordered[0]); after != before {
			t.Errorf("published at %s, and after a second mark at %s", before, after)
		}
	})
}

// publishedAgo gives a row the time of a mark that was age ago.
func (m module) publishedAgo(t *testing.T, identifier string, age time.Duration) {
	t.Helper()

	then := "strftime('%Y-%m-%dT%H:%M:%f000Z', 'now', '-" + seconds(age) + " seconds')"
	if m.postgres {
		then = "now() - interval '" + seconds(age) + " seconds'"
	}

	must(t, m.pool(t, func(pool database.Querier) error {
		_, err := pool.ExecContext(t.Context(),
			"UPDATE outbox_messages SET published_at="+then+" WHERE id=$1", identifier)

		return err
	}))
}

func seconds(age time.Duration) string { return strconv.Itoa(int(age.Seconds())) }

func TestDeletePublished(t *testing.T) {
	t.Parallel()

	onBoth(t, func(t *testing.T, env module) {
		t.Helper()

		outbox := events.NewOutbox(env.handle)
		ordered := identifiers(env.rows(t, outbox, 4))
		old, young, fresh, unpublished := ordered[0], ordered[1], ordered[2], ordered[3]

		must(t, outbox.MarkPublished(t.Context(), []string{old, young, fresh}))
		env.publishedAgo(t, old, 25*time.Hour)
		env.publishedAgo(t, young, 23*time.Hour)
		// An unpublished row stays however old it is.
		const aged = "UPDATE outbox_messages SET created_at='2000-01-01T00:00:00.000000Z' " +
			"WHERE published_at IS NULL"

		must(t, env.execute(t, aged))

		must(t, outbox.DeletePublished(t.Context(), 24*time.Hour))

		left := env.text(t, "SELECT count(*) FROM outbox_messages WHERE id IN ($1,$2,$3)",
			young, fresh, unpublished)
		all := env.text(t, "SELECT count(*) FROM outbox_messages")

		if left != "3" || all != "3" {
			t.Errorf("%s of the three young or unpublished rows are left, of %s rows", left, all)
		}
	})
}

// Each call reports a database that doesn't answer, and a transaction of
// another module.
func TestOutboxFails(t *testing.T) {
	t.Parallel()

	onBoth(t, func(t *testing.T, env module) {
		t.Helper()

		outbox := events.NewOutbox(env.handle)
		ordered := identifiers(env.rows(t, outbox, 1))

		stopped, stop := context.WithCancel(t.Context())
		stop()

		wantFailures(stopped, t, outbox, ordered)

		err := env.other.InTx(t.Context(), func(ctx context.Context) error {
			wantFailures(ctx, t, outbox, ordered)

			return nil
		})
		if err == nil {
			t.Error("another module's transaction committed")
		}

		env.wantRows(t, "1 1 1")
	})
}

// wantFailures expects an error from each call with ctx.
func wantFailures(ctx context.Context, t *testing.T, outbox events.Outbox, rows []string) {
	t.Helper()

	_, err := outbox.Pending(ctx, "", 1)
	for name, failed := range map[string]error{
		"Pending":         err,
		"MarkPublished":   outbox.MarkPublished(ctx, rows),
		"DeletePublished": outbox.DeletePublished(ctx, time.Hour),
	} {
		if failed == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
