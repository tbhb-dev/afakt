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
	// The first try to connect waits for firstDial, and each further one twice as long, up to maxDial.
	firstDial = 100 * time.Millisecond
	maxDial   = 5 * time.Second
	// steady is how long a connection has to last for the next one to start with the first wait again. A server that
	// fails the proxy's check doesn't get that far.
	steady = 10 * time.Second
	// dialLimit and orderLimit end a try to connect, and an order that the proxy doesn't answer.
	dialLimit  = 5 * time.Second
	orderLimit = 5 * time.Second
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
		asked   time.Duration
		due     = true
		first   = true
	)

	tick := s.Clock.After(askEvery)

	for {
		if due && (first || s.Clock.Now()-asked >= askEvery) {
			first, asked = false, s.Clock.Now()

			access, err := s.Renewal.Access(ctx)
			if err == nil {
				// What the proxy refused until now was older than this set.
				select {
				case <-refused:
				default:
				}

				expires, err = s.give(ctx, access, expires)
			}

			due = err != nil
			if err != nil && ctx.Err() == nil {
				logLine(s.log, "no tokens for the workload proxy:", err)
			}
		}

		select {
		case <-ctx.Done():
			return
		case <-refused:
			due = true
		case access := <-s.Renewal.Newer():
			var err error

			expires, err = s.give(ctx, access, expires)
			if err != nil && ctx.Err() == nil {
				logLine(s.log, "no tokens for the workload proxy:", err)
			}
		case <-tick:
			tick = s.Clock.After(askEvery)
			due = due || expires-s.Clock.Now() < renewBefore
		}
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

		for socket == nil {
			select {
			case <-ctx.Done():
				return
			case <-s.Clock.After(wait):
			}

			wait = min(2*wait, maxDial)

			var err error

			socket, err = s.dial(ctx)
			if err != nil && ctx.Err() == nil {
				logLine(s.log, "connect to the server:", err)
			}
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
