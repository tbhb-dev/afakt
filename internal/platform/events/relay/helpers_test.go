// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package relay_test

import (
	"context"
	"io/fs"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go/jetstream"

	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/events"
	"go.tbhb.dev/afakt/internal/platform/events/nats"
	"go.tbhb.dev/afakt/internal/platform/events/relay"
	"go.tbhb.dev/afakt/internal/platform/history"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/testutil/pgtest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

var _ relay.Outbox = events.Outbox{}

const (
	streamName = "AFAKT_EVENTS"
	// A wait for something that takes a second or two, with room for a busy computer.
	soon = 90 * time.Second
	poll = 50 * time.Millisecond
)

// databases are the two kinds. The helpers that open them add the migrations of
// the outbox.
func databases() map[string]func(testing.TB, ...fs.FS) *database.DB {
	return map[string]func(testing.TB, ...fs.FS) *database.DB{
		"sqlite": sqlitetest.Open, "postgresql": pgtest.Open,
	}
}

// module stands for a module whose records change.
type module struct{ handle *database.Handle }

// record records count changes in one transaction, as a module's store does.
func (m module) record(t *testing.T, count int) {
	t.Helper()

	must(t, m.handle.InTx(t.Context(), func(ctx context.Context) error {
		for range count {
			var change history.Change

			// Each change is the first one of a new project.
			identifier := typeid.New("project", time.Now(), idbytes.New())
			change.Kind, change.RecordID, change.ProjectID = history.Project, identifier, identifier
			change.Revision, change.HappenedAt = 1, time.Now()
			change.Actor = history.Actor{Kind: history.Operator, ID: ""}

			err := events.RecordChange(ctx, m.handle, change)
			if err != nil {
				return err
			}
		}

		return nil
	}))
}

// pending are the unpublished rows.
func pending(t *testing.T, outbox relay.Outbox) []events.Message {
	t.Helper()

	found, err := outbox.Pending(t.Context(), "", 10_000)
	must(t, err)

	return found
}

// oldest is the first unpublished row, of which there has to be one.
func oldest(t *testing.T, outbox relay.Outbox) events.Message {
	t.Helper()

	found := pending(t, outbox)
	if len(found) == 0 {
		panic("no row waits") // The analyzer needs a terminating path.
	}

	return found[0]
}

// setUp returns a relay whose stream is there.
func setUp(t *testing.T, outbox relay.Outbox, bus nats.Bus) relay.Relay {
	t.Helper()

	made := relay.New(outbox, bus, slog.New(slog.DiscardHandler))
	must(t, made.SetUpStream(t.Context()))

	return made
}

// embedded is a bus with NATS inside the test.
func embedded(t *testing.T) nats.Bus {
	t.Helper()

	bus, err := nats.Start(t.TempDir())
	must(t, err)
	t.Cleanup(bus.Stop)

	return bus
}

// broker is a NATS server on loopback that a test can stop and start again.
type broker struct {
	server *server.Server
	port   int
}

// listen starts a server on the port, or on a free one for -1, with its streams
// in folder.
func listen(t *testing.T, port int, folder string) broker {
	t.Helper()

	var options server.Options

	options.Host, options.Port, options.NoSigs = "127.0.0.1", port, true
	options.JetStream, options.StoreDir = true, folder

	started, err := server.NewServer(&options)
	must(t, err)

	go started.Start()

	t.Cleanup(started.Shutdown)

	if !started.ReadyForConnections(soon) {
		t.Fatal("NATS didn't start")
	}

	address, ok := started.Addr().(*net.TCPAddr)
	if !ok {
		panic("no address") // The analyzer needs a terminating path.
	}

	var listening broker

	listening.server, listening.port = started, address.Port

	return listening
}

func (b broker) stop() {
	b.server.Shutdown()
	b.server.WaitForShutdown()
}

// connect is a bus that's connected to the server, as to one outside.
func (b broker) connect(t *testing.T) nats.Bus {
	t.Helper()

	bus, err := nats.Connect(b.server.ClientURL(), "", "")
	must(t, err)
	t.Cleanup(bus.Stop)

	return bus
}

// streamInfo is what NATS says about the stream.
func streamInfo(t *testing.T, bus nats.Bus) *jetstream.StreamInfo {
	t.Helper()

	client, err := bus.JetStream()
	must(t, err)

	found, err := client.Stream(t.Context(), streamName)
	if err != nil || found == nil {
		panic(err) // The analyzer needs a terminating path.
	}

	info, err := found.Info(t.Context())
	if err != nil || info == nil {
		panic(err) // The analyzer needs a terminating path.
	}

	return info
}

// published is each event of the stream, by the ID of its message.
func published(t *testing.T, bus nats.Bus) map[string][]byte {
	t.Helper()

	info := streamInfo(t, bus)

	client, err := bus.JetStream()
	must(t, err)

	found, err := client.Stream(t.Context(), streamName)
	if err != nil || found == nil {
		panic(err) // The analyzer needs a terminating path.
	}

	messages := map[string][]byte{}

	for sequence := info.State.FirstSeq; info.State.Msgs > 0 && sequence <= info.State.LastSeq; sequence++ {
		message, err := found.GetMsg(t.Context(), sequence)
		if err != nil || message == nil {
			panic(err) // The analyzer needs a terminating path.
		}

		identifier := message.Header.Get(jetstream.MsgIDHeader)
		if _, twice := messages[identifier]; twice {
			t.Errorf("the stream has row %s twice", identifier)
		}

		messages[identifier] = message.Data
	}

	return messages
}

// eventually waits until done is true. It looks in real time, because NATS and
// Temporal have sockets and no event to await (go-testing-023).
func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()

	end := time.Now().Add(soon)
	ticks := time.NewTicker(poll)

	defer ticks.Stop()

	for !done() {
		if time.Now().After(end) {
			t.Fatalf("not within %s: %s", soon, what)
		}

		<-ticks.C
	}
}

// lines is a log that goroutines share.
type lines struct {
	mutex sync.Mutex
	text  strings.Builder
}

func (l *lines) Write(data []byte) (int, error) {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	written, _ := l.text.Write(data) // A builder takes everything.

	return written, nil
}

func (l *lines) count(part string) int {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	return strings.Count(l.text.String(), part)
}

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
