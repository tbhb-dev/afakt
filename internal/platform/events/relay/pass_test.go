// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package relay_test

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"
	"pgregory.net/rapid"

	natsclient "github.com/nats-io/nats.go"

	"go.tbhb.dev/afakt/internal/platform/events"
	"go.tbhb.dev/afakt/internal/platform/events/nats"
	"go.tbhb.dev/afakt/internal/platform/events/relay"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

// breakable is the outbox of the module's database, which a test can break.
func breakable(env module) *faulty {
	var outbox faulty

	outbox.Outbox = events.NewOutbox(env.handle)

	return &outbox
}

// tooLarge is a document that NATS refuses, because the stream takes 9 KiB.
const tooLarge = 10 << 10

// faulty is an outbox whose rows or calls a test breaks.
type faulty struct {
	relay.Outbox

	// refused are the rows that NATS doesn't take.
	refused map[string]bool
	// markFails fails each mark, as a killed server leaves a row unmarked.
	markFails, readFails bool
	ages                 []time.Duration
}

var errBroken = errors.New("the database is away")

func (f *faulty) Pending(ctx context.Context, after string, limit int) ([]events.Message, error) {
	if f.readFails {
		return nil, errBroken
	}

	found, err := f.Outbox.Pending(ctx, after, limit)
	for i := range found {
		if f.refused[found[i].ID] {
			found[i].Document = make([]byte, tooLarge)
		}
	}

	return found, err
}

func (f *faulty) MarkPublished(ctx context.Context, identifiers []string) error {
	if f.markFails {
		return errBroken
	}

	return f.Outbox.MarkPublished(ctx, identifiers)
}

func (f *faulty) DeletePublished(ctx context.Context, age time.Duration) error {
	f.ages = append(f.ages, age)

	return f.Outbox.DeletePublished(ctx, age)
}

func ids(messages []events.Message) []string {
	found := make([]string, len(messages))
	for i, message := range messages {
		found[i] = message.ID
	}

	return found
}

func set(identifiers []string) map[string]bool {
	found := map[string]bool{}
	for _, identifier := range identifiers {
		found[identifier] = true
	}

	return found
}

// More than a page of rows keeps failing, and the rows after them are published
// in the same pass.
func TestFailingRows(t *testing.T) {
	t.Parallel()

	for name, open := range databases() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			failingPage(t, module{open(t).For("events")})
		})
	}
}

func failingPage(t *testing.T, env module) {
	t.Helper()

	const failing, fine = 510, 10

	outbox := breakable(env)
	bus := embedded(t)
	publisher := setUp(t, outbox, bus)

	env.record(t, failing+fine)

	all := ids(pending(t, outbox.Outbox))
	outbox.refused = set(all[:failing])

	for range 2 {
		err := publisher.Pass(t.Context())
		if err == nil || !strings.Contains(err.Error(), "510 rows weren't published") {
			t.Fatalf("got %v, want 510 failed rows", err)
		}

		if got := ids(pending(t, outbox.Outbox)); !slices.Equal(got, all[:failing]) {
			t.Fatalf("%d rows wait, want the %d that fail", len(got), failing)
		}

		got := slices.Sorted(maps.Keys(published(t, bus)))
		if !slices.Equal(got, all[failing:]) {
			t.Fatalf("the stream has %v, want the rows after the failing ones", got)
		}
	}

	// Once they can be published, they are.
	outbox.refused = nil

	must(t, publisher.Pass(t.Context()))

	left, got := len(pending(t, outbox.Outbox)), len(published(t, bus))
	if left != 0 || got != len(all) {
		t.Errorf("%d rows wait and the stream has %d, want 0 and %d", left, got, len(all))
	}
}

// count takes each publish on the server, also a repeat that the stream drops.
type count struct {
	mutex sync.Mutex
	seen  map[string]int
}

func subscribe(t *testing.T, at broker) *count {
	t.Helper()

	conn, err := natsclient.Connect(at.server.ClientURL())
	must(t, err)
	t.Cleanup(conn.Close)

	counted := new(count)
	counted.seen = map[string]int{}

	_, err = conn.Subscribe("afakt.events.>", func(message *natsclient.Msg) {
		counted.mutex.Lock()
		defer counted.mutex.Unlock()

		counted.seen[message.Header.Get(jetstream.MsgIDHeader)]++
	})
	must(t, err)
	must(t, conn.Flush())

	return counted
}

func (c *count) of(identifier string) int {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	return c.seen[identifier]
}

// A published row isn't published again. A row whose mark failed is, under the
// same ID, and the stream drops the repeat.
func TestPublishedOnce(t *testing.T) {
	t.Parallel()

	env := module{sqlitetest.Open(t).For("events")}
	outbox := breakable(env)
	at := listen(t, -1, t.TempDir())
	sent := subscribe(t, at)
	bus := at.connect(t)
	publisher := setUp(t, outbox, bus)

	env.record(t, 1)
	first := oldest(t, outbox).ID

	for range 3 {
		must(t, publisher.Pass(t.Context()))
	}

	eventually(t, "the publish arrives", func() bool { return sent.of(first) > 0 })

	env.record(t, 1)
	second := oldest(t, outbox).ID
	outbox.markFails = true

	err := publisher.Pass(t.Context())
	if !errors.Is(err, errBroken) || len(pending(t, outbox)) != 1 {
		t.Fatalf("got %v with %d rows left, want the failed mark", err, len(pending(t, outbox)))
	}

	outbox.markFails = false

	must(t, publisher.Pass(t.Context()))
	eventually(t, "both publishes arrive", func() bool { return sent.of(second) == 2 })

	if got := sent.of(first); got != 1 {
		t.Errorf("the first row was sent %d times, want once", got)
	}

	got, left := len(published(t, bus)), len(pending(t, outbox))
	if got != 2 || left != 0 {
		t.Errorf("the stream has %d events and %d rows wait, want 2 and 0", got, left)
	}
}

// Each pass deletes what was published 24 hours ago, and a failed read doesn't
// stop that. Which rows that takes is the outbox's own test.
func TestOldRows(t *testing.T) {
	t.Parallel()

	env := module{sqlitetest.Open(t).For("events")}
	outbox := breakable(env)
	publisher := setUp(t, outbox, embedded(t))

	env.record(t, 1)
	must(t, publisher.Pass(t.Context()))

	outbox.readFails = true

	err := publisher.Pass(t.Context())
	if !errors.Is(err, errBroken) {
		t.Errorf("got %v, want %v", err, errBroken)
	}

	if want := []time.Duration{24 * time.Hour, 24 * time.Hour}; !slices.Equal(outbox.ages, want) {
		t.Errorf("deleted what's older than %v, want %v", outbox.ages, want)
	}
}

// A stopped pass publishes nothing and says so.
func TestStoppedPass(t *testing.T) {
	t.Parallel()

	env := module{sqlitetest.Open(t).For("events")}
	outbox := events.NewOutbox(env.handle)
	bus := embedded(t)
	publisher := setUp(t, outbox, bus)

	env.record(t, 1)

	stopped, stop := context.WithCancel(t.Context())
	stop()

	err := publisher.Pass(stopped)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want %v", err, context.Canceled)
	}

	if len(pending(t, outbox)) != 1 || len(published(t, bus)) != 0 {
		t.Error("a stopped pass published a row")
	}
}

// The largest event that the outbox takes fits into the stream's messages.
func TestLargestEvent(t *testing.T) {
	t.Parallel()

	const largest = 8 << 10

	bus := embedded(t)
	outbox := new(memory)
	outbox.add("a", make([]byte, largest))

	must(t, setUp(t, outbox, bus).Pass(t.Context()))

	if got := published(t, bus); len(got["a"]) != largest {
		t.Errorf("the stream has %d bytes, want %d", len(got["a"]), largest)
	}
}

// The stream has the settings of the page on event delivery, and a second call
// keeps it.
func TestStreamSettings(t *testing.T) {
	t.Parallel()

	for name, open := range map[string]func(*testing.T) nats.Bus{
		"embedded": embedded,
		"external": func(t *testing.T) nats.Bus {
			t.Helper()

			return listen(t, -1, t.TempDir()).connect(t)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			bus := open(t)
			publisher := relay.New(new(memory), bus, slog.New(slog.DiscardHandler))
			must(t, publisher.SetUpStream(t.Context()))
			must(t, publisher.SetUpStream(t.Context()))

			config := streamInfo(t, bus).Config
			got := []any{
				config.Name, strings.Join(config.Subjects, " "), config.MaxAge, config.MaxBytes,
				config.MaxMsgSize, config.Discard, config.Duplicates, config.Retention,
				config.Storage, config.Replicas,
			}
			want := []any{
				streamName,
				"afakt.events.>",
				24 * time.Hour,
				int64(256 << 20),
				int32(9 << 10),
				jetstream.DiscardOld,
				2 * time.Minute,
				jetstream.LimitsPolicy,
				jetstream.FileStorage,
				1,
			}

			if !slices.Equal(got, want) {
				t.Errorf("the stream has %v, want %v", got, want)
			}
		})
	}
}

// A stream that can't be set up at the start is reported. The report promises
// another try only if one can help.
func TestNoStream(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		open func(*testing.T) nats.Bus
		want string
	}{
		// The embedded NATS keeps its first error, also once the cause is gone.
		"JetStream that can't be turned on": {
			noJetStream,
			"the outbox relay failed, and its events wait until you repair the cause " +
				"and restart the server",
		},
		"an outside NATS that's away": {
			func(t *testing.T) nats.Bus {
				t.Helper()

				bus := listen(t, -1, t.TempDir()).connect(t)
				bus.Stop()

				return bus
			},
			"the outbox relay failed, and tries again",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var log strings.Builder

			bus := test.open(t)
			worker := relay.New(new(memory), bus, slog.New(slog.NewTextHandler(&log, nil)))

			err := worker.SetUpStream(t.Context())
			if err == nil {
				t.Error("set up a stream")
			}

			worker.Prepare(t.Context())

			if !strings.Contains(log.String(), `msg="`+test.want+`"`) {
				t.Errorf("want %q, got: %s", test.want, log.String())
			}
		})
	}
}

// noJetStream is an embedded bus with a file where JetStream wants its folder.
// The file is gone again after the first try.
func noJetStream(t *testing.T) nats.Bus {
	t.Helper()

	folder := filepath.Join(t.TempDir(), "nats")
	must(t, os.WriteFile(folder, nil, 0o600))

	bus, err := nats.Start(folder)
	must(t, err)
	t.Cleanup(bus.Stop)

	if bus.EnableStreams() == nil {
		t.Fatal("turned on JetStream in a file")
	}

	must(t, os.Remove(folder))

	return bus
}

// memory is an outbox in memory, in ID order.
type memory struct {
	rows []events.Message
	done map[string]bool
	// late commits after the next page is read, as a slow transaction does.
	late []events.Message
}

func (m *memory) Pending(_ context.Context, after string, limit int) ([]events.Message, error) {
	var found []events.Message

	for _, row := range m.rows {
		if row.ID > after && !m.done[row.ID] && len(found) < limit {
			found = append(found, row)
		}
	}

	for _, row := range m.late {
		m.add(row.ID, row.Document)
	}

	m.late = nil

	return found, nil
}

func (m *memory) MarkPublished(_ context.Context, identifiers []string) error {
	if m.done == nil {
		m.done = map[string]bool{}
	}

	for _, identifier := range identifiers {
		m.done[identifier] = true
	}

	return nil
}

func (*memory) DeletePublished(context.Context, time.Duration) error { return nil }

func (m *memory) add(identifier string, document []byte) {
	m.rows = append(m.rows, events.Message{
		ID: identifier, Subject: "afakt.events._operator.project." + identifier, Document: document,
	})
	slices.SortFunc(m.rows, func(a, b events.Message) int { return strings.Compare(a.ID, b.ID) })
}

func (m *memory) waiting() []string {
	var found []string

	for _, row := range m.rows {
		if !m.done[row.ID] {
			found = append(found, row.ID)
		}
	}

	return found
}

// Safety and liveness, for any page size, any rows that fail, and a row that
// commits late with an early ID: one pass publishes each row that can be and was
// there when it read, the next one the late row too, and a pass after the
// failures end publishes the rest.
func TestAnyFailures(t *testing.T) {
	t.Parallel()

	bus := embedded(t)
	setUp(t, new(memory), bus)

	trials := 0

	rapid.Check(t, func(trial *rapid.T) {
		trials++

		prefix := strconv.Itoa(trials) + "-"
		outbox, failing := drawRows(trial, prefix)

		page := rapid.IntRange(1, 5).Draw(trial, "page")
		made := relay.New(outbox, bus, slog.New(slog.DiscardHandler)).WithPage(page)

		for range 2 {
			err := made.Pass(t.Context())
			if (err != nil) != (len(failing) > 0) {
				trial.Fatalf("got %v with %d rows that fail", err, len(failing))
			}
		}

		if got := outbox.waiting(); !slices.Equal(got, failing) {
			trial.Fatalf("after two passes %v wait, want %v", got, failing)
		}

		for i := range outbox.rows {
			outbox.rows[i].Document = []byte("{}")
		}

		err := made.Pass(t.Context())
		if err != nil || len(outbox.waiting()) != 0 {
			trial.Fatalf("got %v, and %v wait after the failures ended", err, outbox.waiting())
		}
	})
}

// drawRows draws an outbox whose IDs start with prefix, and returns the rows of
// it that fail.
func drawRows(trial *rapid.T, prefix string) (*memory, []string) {
	outbox := new(memory)

	var failing []string

	for i := range rapid.IntRange(0, 12).Draw(trial, "rows") {
		identifier := prefix + strconv.Itoa(100+i)
		document := []byte("{}")

		if rapid.Bool().Draw(trial, "fails") {
			document = make([]byte, tooLarge)

			failing = append(failing, identifier)
		}

		outbox.add(identifier, document)
	}

	if rapid.Bool().Draw(trial, "late row") {
		var late events.Message

		late.ID, late.Document = prefix+"000", []byte("{}")
		outbox.late = []events.Message{late}
	}

	return outbox, failing
}
