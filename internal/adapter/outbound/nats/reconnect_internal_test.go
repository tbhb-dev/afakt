// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"net"
	"sync"
	"testing"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
)

const loopback = "127.0.0.1"

// listenAt starts a server on loopback, on the port or on a free one for -1, that
// asks for token unless token is empty.
func listenAt(t *testing.T, port int, token string) *server.Server {
	t.Helper()

	var options server.Options

	options.Host, options.Port, options.NoSigs = loopback, port, true
	options.Authorization = token

	srv, err := server.NewServer(&options)
	requireOK(t, err)

	go srv.Start()

	t.Cleanup(srv.Shutdown)

	if !srv.ReadyForConnections(10 * time.Second) {
		t.Fatal("NATS didn't start")
	}

	return srv
}

func stop(srv *server.Server) {
	srv.Shutdown()
	srv.WaitForShutdown()
}

// watched is a bus connected to an outside server, with what its client says.
type watched struct {
	bus  Bus
	port int
	// tried closes after more attempts than the client makes by default, back
	// once it's connected again, and closed when it gives up.
	tried, back, closed <-chan struct{}
}

// watch connects to srv. Its client waits a millisecond between attempts to
// reconnect, not two seconds.
func watch(t *testing.T, srv *server.Server) watched {
	t.Helper()

	address, ok := srv.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatal("no address")
	}

	tried, back, closed := make(chan struct{}), make(chan struct{}), make(chan struct{})
	enough := sync.OnceFunc(func() { close(tried) })
	returned := sync.OnceFunc(func() { close(back) })

	bus, err := Connect(
		srv.ClientURL(), "", "",
		nats.CustomReconnectDelay(func(attempts int) time.Duration {
			if attempts > nats.DefaultMaxReconnect {
				enough()
			}

			return time.Millisecond
		}),
		nats.ReconnectHandler(func(*nats.Conn) { returned() }),
		nats.ClosedHandler(func(*nats.Conn) { close(closed) }),
	)
	requireOK(t, err)
	t.Cleanup(bus.Stop)

	return watched{bus: bus, port: address.Port, tried: tried, back: back, closed: closed}
}

// await waits for done, and fails the test if the client gives up first.
func (w watched) await(t *testing.T, what string, done <-chan struct{}) {
	t.Helper()

	select {
	case <-done:
	case <-w.closed:
		t.Fatal("the bus gave up before " + what)
	case <-limit(t).Done():
		t.Fatal("no " + what)
	}
}

// returns starts the server again and waits for the bus to be connected to it.
func (w watched) returns(t *testing.T) {
	t.Helper()

	listenAt(t, w.port, "")
	w.await(t, "a connection to the server that's back", w.back)

	if !w.bus.Connected(limit(t)) {
		t.Fatal("not connected")
	}
}

// By itself, the client of NATS closes for good after 60 attempts, about two
// minutes. The bus never does.
func TestReconnectsAfterOutage(t *testing.T) {
	t.Parallel()

	first := listenAt(t, -1, "")
	client := watch(t, first)

	stop(first)
	client.await(t, "more attempts than the client's default", client.tried)
	client.returns(t)
}

// By itself, the client also closes for good once a server has refused its
// credentials twice in the same way.
func TestReconnectsAfterRefusals(t *testing.T) {
	t.Parallel()

	first := listenAt(t, -1, "")
	client := watch(t, first)

	stop(first)

	refusing := listenAt(t, client.port, "changed")
	client.await(t, "more refusals than the client's default", client.tried)
	stop(refusing)
	client.returns(t)
}
