// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// The supervisor gives its proxy the server (RFC 0019 and RFC 0023): the address, the trust bundle, and the proxy's
// tokens as one set, and a connected socket each time that the proxy asks for one. It writes nothing on such a socket
// and reads nothing from it.

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	"go.tbhb.dev/afakt/internal/platform/serverlink"
	api "go.tbhb.dev/afakt/sdk/go/workloadproxy"
)

// Renewal is what the proxy's link needs from whatever renews the supervisor's tokens.
type Renewal interface {
	// Access gets a set with new tokens for the proxy.
	Access(ctx context.Context) (serverlink.Access, error)
	// Newer receives each set that the renewal gets by itself, such as one with a new trust bundle.
	Newer() <-chan serverlink.Access
}

// Server is how a supervisor gives its proxy the server.
type Server struct {
	Renewal Renewal
	// Dial connects to the server.
	Dial func(ctx context.Context, network, address string) (net.Conn, error)
	// Clock is the computer's, unless a test sets its own.
	//exhaustruct:optional
	Clock serverlink.Clock
}

const (
	// renewBefore is how long a token may have left when the supervisor asks for new ones.
	renewBefore = 90 * time.Second
	// askEvery is the least time between two requests for tokens, and how often the supervisor looks at what they have
	// left. A look at the clock after each such wait also sees the time that the computer slept.
	askEvery = time.Second
	// The first try to connect waits for firstDial, and each further one dialGrowth times as long, up to maxDial.
	firstDial  = 100 * time.Millisecond
	dialGrowth = 2
	maxDial    = 2 * time.Second
	// steady is how long a connection has to last for the next one to start with the first wait again. A server that
	// fails the proxy's check doesn't get that far.
	steady = 10 * time.Second
	// dialLimit and orderLimit end a try to connect, and an order that the proxy doesn't answer. With the wait before
	// it, a try to connect ends within 4 s of a network that's back.
	dialLimit  = 2 * time.Second
	orderLimit = 5 * time.Second
	noSet      = "no tokens for the workload proxy:"
)

// serving is one proxy's link, from the supervisor's side.
type serving struct {
	Server

	orders *orders
	log    io.Writer

	mu      sync.Mutex
	address string // Of the newest set.
}

// serve gives the proxy the server until ctx ends. It returns at once, and nothing waits for what it starts, so a
// dial or a renewal that hangs holds nothing back.
func (s Server) serve(
	ctx context.Context, proxy *orders, said *inbox, connected net.Conn, log io.Writer,
) {
	s.Clock = cmp.Or[serverlink.Clock](s.Clock, serverlink.SystemClock{})
	link := &serving{Server: s, orders: proxy, log: log, mu: sync.Mutex{}, address: ""}

	// It ends a wait for the proxy's receipt of a socket.
	context.AfterFunc(ctx, func() { _ = connected.Close() })

	go link.renew(ctx, said.refused)
	go link.connect(ctx, said.connect, connected)
}

// renew asks for a set at the start, when a token is about to run out, and when the proxy says that the server refused
// one, and sends the proxy each set.
func (s *serving) renew(ctx context.Context, refused <-chan struct{}) {
	var (
		expires time.Duration = math.MaxInt64 // Of the proxy's token with the least time left.
		next    time.Duration                 // The earliest time of the next request for tokens.
	)

	due, tick := true, s.Clock.After(askEvery)

	for {
		if due && s.Clock.Now() >= next {
			next = s.Clock.Now() + askEvery

			var err error

			expires, err = s.ask(ctx, refused, expires)
			due = err != nil
		}

		select {
		case <-ctx.Done():
			return
		case <-refused:
			due = true
		case access := <-s.Renewal.Newer():
			var err error

			expires, err = s.give(ctx, access, expires)
			s.report(ctx, noSet, err)
		case <-tick:
			tick = s.Clock.After(askEvery)
			due = due || expires-s.Clock.Now() < renewBefore
		}
	}
}

// ask gets a set from the renewal and gives it to the proxy. It returns as [serving.give] does.
func (s *serving) ask(
	ctx context.Context, refused <-chan struct{}, before time.Duration,
) (time.Duration, error) {
	access, err := s.Renewal.Access(ctx)
	if err == nil {
		// What the proxy refused until now was older than this set.
		select {
		case <-refused:
		default:
		}

		before, err = s.give(ctx, access, before)
	}

	s.report(ctx, noSet, err)

	return before, err
}

// report logs a failure, unless it's only the end of ctx.
func (s *serving) report(ctx context.Context, what string, err error) {
	if err != nil && ctx.Err() == nil {
		logLine(s.log, what, err)
	}
}

// give sends the proxy a set, and returns when its first token runs out. It returns before unchanged if the set doesn't
// get there.
func (s *serving) give(
	ctx context.Context, access serverlink.Access, before time.Duration,
) (time.Duration, error) {
	err := access.Check()
	if err != nil {
		return before, err
	}

	address, err := access.Address()
	if err != nil {
		return before, err
	}

	bundle, err := access.Bundle.Marshal()
	if err != nil {
		return before, fmt.Errorf("write the trust bundle: %w", err)
	}

	var expires time.Duration = math.MaxInt64

	now := s.Clock.Now()
	token := func(given *serverlink.Token) *api.AccessToken {
		if given == nil {
			return nil
		}

		left := max(given.Left, 0)
		expires = min(expires, now+left)

		return &api.AccessToken{Token: given.Value.Reveal(), ExpiresInMs: int(left.Milliseconds())}
	}

	order := api.Access{
		Origin: access.Origin, TrustDomain: access.Bundle.TrustDomain().String(),
		TrustBundle: string(bundle), Llm: token(access.LLM), Api: token(access.API),
	}

	s.mu.Lock()
	s.address = address
	s.mu.Unlock()

	err = s.orders.access(ctx, order)
	if err != nil {
		return before, fmt.Errorf("give the workload proxy its tokens: %w", err)
	}

	return expires, nil
}

// connect passes the proxy one connected socket each time that it asks, and has one dial and one waiting socket at
// most, however often it asks.
func (s *serving) connect(ctx context.Context, wanted <-chan struct{}, proxy net.Conn) {
	var (
		wait   time.Duration
		passed time.Duration
		first  = true
	)

	for {
		select {
		case <-ctx.Done():
			return
		case <-wanted:
		}

		if first || s.Clock.Now()-passed >= steady {
			first, wait = false, firstDial
		}

		var socket *os.File

		socket, wait = s.dialUntil(ctx, wait)
		if socket == nil {
			return
		}

		// What the proxy asked for until now is this socket.
		select {
		case <-wanted:
		default:
		}

		err := sockets.Pass(proxy, socket)
		_ = socket.Close()

		if err != nil {
			return // The proxy has ended, or takes no more.
		}

		passed = s.Clock.Now()
	}
}

// dialUntil tries to connect until it has a socket, with a wait before each try, and returns the wait before the next
// one. It logs the first try that fails, and no further one, so an outage is one line. It returns no socket once ctx
// has ended.
func (s *serving) dialUntil(ctx context.Context, wait time.Duration) (*os.File, time.Duration) {
	for first := true; ; first = false {
		select {
		case <-ctx.Done():
			return nil, wait
		case <-s.Clock.After(wait):
		}

		wait = min(dialGrowth*wait, maxDial)

		socket, err := s.dial(ctx)
		if err == nil {
			return socket, wait
		}

		if first {
			s.report(ctx, "connect to the server:", err)
		}
	}
}

// dial connects to the server, and returns a descriptor of the socket.
func (s *serving) dial(ctx context.Context) (*os.File, error) {
	s.mu.Lock()
	address := s.address
	s.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, dialLimit)
	defer cancel()

	conn, err := s.Dial(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("dial: %w", err)
	}

	defer func() { _ = conn.Close() }() // The descriptor is a copy.

	socket, err := proxyproc.SocketFile(conn)
	if err != nil {
		return nil, fmt.Errorf("pass the server's socket to the workload proxy: %w", err)
	}

	return socket, nil
}
