// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The link asks for a socket only for a request. Never: a request that waits with nobody having asked, or a socket
// that nothing waits for.

package serverlink_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/platform/serverlink"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

// asked takes the link's ask for a socket, if there's one. Replace and a request ask before they go on.
func (w *world) asked() bool {
	select {
	case <-w.link.Wanted():
		return true
	default:
		return false
	}
}

// awaitAsk fails the test unless the link asks for a socket. The clock stands, so no request gives up meanwhile.
func (w *world) awaitAsk(why string) {
	w.t.Helper()

	select {
	case <-w.link.Wanted():
	case <-time.After(patience):
		w.t.Fatalf("nobody asked for a socket %s", why)
	}
}

// sendWaiting makes a request, and returns once it waits or has its answer.
func (w *world) sendWaiting() <-chan answer {
	before := len(w.clock.Waits())
	answered := w.send(request(w.t))

	for late := time.Now().Add(patience); len(w.clock.Waits()) == before && len(answered) == 0; runtime.Gosched() {
		if time.Now().After(late) {
			w.t.Fatal("the request neither waits nor ends")
		}
	}

	return answered
}

// watched is a socket that says when the link has closed it.
type watched struct {
	net.Conn

	closed func()
}

func (w watched) Close() error {
	w.closed()

	return w.Conn.Close()
}

// pass connects a socket to the server, gives it to the link as through shapes it, and returns what closes with it.
func (w *world) pass(through func(net.Conn) net.Conn) <-chan struct{} {
	w.t.Helper()

	conn, err := new(net.Dialer).DialContext(w.t.Context(), "tcp", w.server.Address)
	if err != nil {
		w.t.Fatal(err)
	}

	closed := make(chan struct{})
	w.sockets.connected <- watched{Conn: through(conn), closed: sync.OnceFunc(func() { close(closed) })}

	return closed
}

func plain(conn net.Conn) net.Conn { return conn }

// dead is a socket whose other end is gone, so its handshake fails.
func dead() net.Conn {
	near, far := net.Pipe()
	_ = far.Close()

	return near
}

// giveDead gives the link a dead socket. The link takes one socket after the other, so it's done with the one before.
func (w *world) giveDead() { w.sockets.connected <- dead() }

// withoutModelToken is a set that a request of the model service waits with, also over a connection.
func (w *world) withoutModelToken() serverlink.Access {
	access := w.access("for-the-api")
	access.LLM, access.API = nil, access.LLM

	return access
}

// A request that waits never does so with nobody having asked for a socket.
func TestAWaitingRequestAsksForASocket(t *testing.T) {
	t.Parallel()

	for name, run := range map[string]func(*world) <-chan answer{
		"after a new set":               asksAfterANewSet,
		"after a failed handshake":      asksAfterAFailedHandshake,
		"after a connection that broke": asksAfterABreak,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			world := newWorld(t)
			answered := run(world)

			world.pass(plain)
			world.replace(world.access("token"))

			if got := <-answered; got.err != nil || got.got != "Bearer token" {
				t.Errorf("got %+v", got)
			}
		})
	}
}

func asksAfterANewSet(made *world) <-chan answer {
	made.t.Helper()

	answered := made.sendWaiting()
	if made.asked() {
		made.t.Fatal("a socket was asked for without a set")
	}

	made.replace(made.access("token"))
	made.awaitAsk("after the first set")

	return answered
}

func asksAfterAFailedHandshake(made *world) <-chan answer {
	made.t.Helper()
	made.replace(made.access("token"))

	answered := made.sendWaiting()
	made.awaitAsk("for the request")
	made.giveDead()
	made.awaitAsk("after a failed handshake")

	return answered
}

func asksAfterABreak(made *world) <-chan answer {
	made.t.Helper()
	made.replace(made.withoutModelToken())

	answered := made.sendWaiting()
	made.awaitAsk("for the request")
	made.pass(plain)
	made.giveDead() // The link takes it only once it has the connection, and has no use for it.
	made.server.Stop()
	made.awaitAsk("after a connection that broke")
	made.server.Start()

	return answered
}

// A workload without a request doesn't connect: not for a set, and not again after a socket that failed or a
// connection that a new authority ends.
func TestNoSocketWithoutARequest(t *testing.T) {
	t.Parallel()

	world := newWorld(t)
	noAsk := func(after string) {
		t.Helper()

		if world.asked() {
			t.Fatalf("a socket was asked for after %s, without a request", after)
		}
	}

	world.replace(world.access("token"))
	noAsk("the first set")

	answered := world.sendWaiting()
	world.awaitAsk("for the request")

	if got := world.settle(answered); !errors.Is(got.err, serverlink.ErrUnavailable) {
		t.Fatalf("got %+v", got)
	}

	world.giveDead()
	world.giveDead()
	noAsk("a socket that failed")

	answered = world.sendWaiting()
	world.awaitAsk("for the next request")
	world.pass(plain)

	if got := <-answered; got.err != nil {
		t.Fatal(got.err)
	}

	access := world.access("token")
	access.Bundle = spiffetest.NewAuthority(t, domain).Bundle(t)
	world.replace(access)
	noAsk("a new authority")
}

// The server ends an idle connection. The link doesn't connect again by itself, and the next request works.
func TestARequestAfterAnIdleEndWorks(t *testing.T) {
	t.Parallel()

	world := newWorld(t)
	world.server.Stop()
	world.server.IdleAfter(2 * time.Second)
	world.server.Start()
	world.replace(world.access("token"))

	for connections := 1; connections <= 2; connections++ {
		answered := world.sendWaiting()
		world.awaitAsk("for a request")
		closed := world.pass(plain)

		got, made := <-answered, world.server.Connected()
		if got.err != nil || got.status != http.StatusOK || made != connections {
			t.Fatalf("got %+v over connection %d", got, made)
		}

		select {
		case <-closed:
		case <-time.After(patience):
			t.Fatal("the server kept an idle connection")
		}

		// The link learns of the end by itself, so this gives it a moment to ask.
		select {
		case <-world.link.Wanted():
			t.Fatal("a socket was asked for after an idle end, without a request")
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// supervising passes a socket for each ask. While failing is above 0, the socket is a dead one.
func (w *world) supervising(failing *atomic.Int64) {
	for range w.link.Wanted() {
		var conn net.Conn

		if failing.Add(-1) < 0 {
			conn, _ = new(net.Dialer).DialContext(context.Background(), "tcp", w.server.Address)
		}

		if conn == nil {
			conn = dead()
		}

		select {
		case w.sockets.connected <- conn:
		case <-w.sockets.closed:
			_ = conn.Close()

			return
		}
	}
}

// In any order of events, each request that waits ends once the server is there and a good set has come, without the
// clock having moved. So a socket was asked for whenever one of them needed it.
func TestNoOrderOfEventsLeavesARequestWaiting(t *testing.T) {
	t.Parallel()

	elsewhere := spiffetest.NewAuthority(t, domain).Bundle(t)

	rapid.Check(t, func(drawn *rapid.T) {
		made, failing := newWorld(t), new(atomic.Int64)
		defer made.stop()

		go made.supervising(failing)

		var waiting []<-chan answer

		other := made.access("token")
		other.Bundle = elsewhere
		// Only the first set has a model token and the server's authority.
		sets := []serverlink.Access{made.access("token"), made.withoutModelToken(), other}
		good := false // Whether the newest set is that one.

		for _, event := range rapid.SliceOfN(rapid.IntRange(0, 5), 1, 12).Draw(drawn, "events") {
			switch event {
			case 0:
				waiting = append(waiting, made.sendWaiting())
			case 1:
				failing.Store(2)
			case 2:
				made.server.Stop()
				made.server.Start()
			default:
				made.replace(sets[event-3])
				good = event == 3
			}
		}

		failing.Store(0)

		if !good {
			made.replace(made.access("token"))
		}

		for _, answered := range waiting {
			select {
			case <-answered:
			case <-time.After(patience):
				drawn.Fatal("a request waits, and nobody has asked for a socket")
			}
		}
	})
}
