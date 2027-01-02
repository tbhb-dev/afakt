// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverlink

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

const (
	// wait is how long a request waits at most for a connection and a usable token.
	wait = 5 * time.Second
	// handshakeLimit is how long the server may take to prove who it is, as long as the server itself allows.
	handshakeLimit = 5 * time.Second
)

// Config is what a [Link] needs.
type Config struct {
	Clock Clock
	Log   *slog.Logger
}

// Link is a proxy's one way to the server. [Link.Replace] gives it what the supervisor sends, [Link.Serve] the sockets
// that the supervisor connected, and [Link.Client] makes requests. Only a waiting request has it ask for a socket.
type Link struct {
	config Config
	// wanted and refused each hold at most one signal that nobody has taken.
	wanted, refused chan struct{}

	mutex sync.Mutex
	// access is the newest set, and nil before the first one.
	access *held
	// server is the connection, and nil without one. Its authority and address are those of access.
	server *server
	// asked says that a socket is on its way, so no one asks for another.
	asked, closed bool
	// changed closes, and gives way to a new one, whenever a waiting request has to look again.
	changed chan struct{}
}

// held is one set as the link keeps it. Only refused changes, under the mutex.
type held struct {
	// authority and host say which connections a set can use.
	authority []byte
	host      string
	name      string
	bundle    spiffe.Bundle
	tokens    map[spiffe.Service]*heldToken
}

type heldToken struct {
	value   spiffe.Secret
	until   time.Duration
	refused bool
}

type server struct {
	raw    net.Conn
	client *http.ClientConn
	held   *held
	// silent is set once the connection ends because the server didn't answer a ping.
	silent *atomic.Bool
}

// close closes the socket first, so that a network that's gone doesn't hold the goodbye back.
func (s *server) close() {
	if s == nil {
		return
	}

	_ = s.raw.Close()
	_ = s.client.Close()
}

// serves says whether the connection's checked server is the one of the set.
func (s *server) serves(set *held) bool {
	return s.held.host == set.host && slices.Equal(s.held.authority, set.authority)
}

// New returns a link without a set or a connection.
func New(config Config) *Link {
	return &Link{
		config: config, wanted: make(chan struct{}, 1), refused: make(chan struct{}, 1),
		mutex: sync.Mutex{}, access: nil, server: nil, asked: false, closed: false,
		changed: make(chan struct{}),
	}
}

// Wanted receives when a request needs the supervisor to connect a socket.
func (l *Link) Wanted() <-chan struct{} { return l.wanted }

// Refused receives when the server has refused a token of the newest set.
func (l *Link) Refused() <-chan struct{} { return l.refused }

// Replace takes a new set in one step: each request after this uses all of it, and nothing of an older one. A new
// authority or address also ends the connection, which was checked against the old one.
func (l *Link) Replace(access Access) error {
	err := access.Check()
	if err != nil {
		return err
	}

	next, err := hold(access, l.config.Clock.Now())
	if err != nil {
		return err
	}

	var old *server

	l.mutex.Lock()

	l.access = next

	if l.server != nil && !l.server.serves(next) {
		old, l.server = l.server, nil
	}

	l.change()
	l.mutex.Unlock()

	old.close()

	return nil
}

func hold(access Access, now time.Duration) (*held, error) {
	origin, err := access.origin()
	if err != nil {
		return nil, err
	}

	next := &held{
		authority: nil, host: origin.Host, name: origin.Hostname(), bundle: access.Bundle,
		tokens: make(map[spiffe.Service]*heldToken),
	}

	for _, authority := range access.Bundle.Authorities() {
		next.authority = append(next.authority, authority.Raw...)
	}

	for service, token := range access.tokens() {
		next.tokens[service] = &heldToken{
			value:   token.Value,
			until:   now + token.Left,
			refused: false,
		}
	}

	return next, nil
}

// Serve takes each socket that sockets accepts, which the supervisor has connected to the server, until ctx ends. Then
// it closes the connection and sockets, and every request fails.
func (l *Link) Serve(ctx context.Context, sockets net.Listener) {
	stop := context.AfterFunc(ctx, func() {
		_ = sockets.Close()

		l.close()
	})
	defer stop()

	for {
		conn, err := sockets.Accept()
		if err != nil {
			break
		}

		l.report(ctx, l.adopt(ctx, conn))
	}

	<-ctx.Done()

	_ = sockets.Close()

	l.close()
}

// ask asks for a socket, if the link has a set and neither a connection nor a socket on its way. Only a request does,
// through [Link.look]. The caller holds the mutex.
func (l *Link) ask() {
	if l.access == nil || l.server != nil || l.asked || l.closed {
		return
	}

	l.asked = true

	signal(l.wanted)
}

// signal leaves a signal, unless one is still there.
func signal(to chan struct{}) {
	select {
	case to <- struct{}{}:
	default:
	}
}

// change wakes each waiting request. The caller holds the mutex.
func (l *Link) change() {
	close(l.changed)
	l.changed = make(chan struct{})
}

func (l *Link) close() {
	l.mutex.Lock()

	old := l.server
	l.server, l.closed = nil, true
	l.change()
	l.mutex.Unlock()

	old.close()
}

// adopt checks who's at the other end of conn, and makes it the link's connection. It sends nothing to a server that
// fails the check, and returns why.
func (l *Link) adopt(ctx context.Context, conn net.Conn) error {
	set := l.awaited()
	if set == nil {
		_ = conn.Close()

		return nil
	}

	silent := new(atomic.Bool)

	client, err := l.connect(ctx, conn, set, silent)
	if err != nil {
		_ = conn.Close()

		l.arrived(nil)

		return err
	}

	made := &server{raw: conn, client: client, held: set, silent: silent}
	if !l.arrived(made) {
		made.close() // The authority or the address changed during the handshake.

		return nil
	}

	client.SetStateHook(l.lose)
	l.lose(client) // It may have broken before the hook was there.

	return nil
}

// report logs why a socket didn't become the connection.
func (l *Link) report(ctx context.Context, failed error) {
	if failed == nil || ctx.Err() != nil {
		return
	}

	l.config.Log.LogAttrs(
		ctx, slog.LevelWarn, "the connection to the server failed", slog.Any("reason", failed),
	)
}

// awaited returns the set to connect with, if the link waits for a connection. Until [Link.arrived], nobody asks for
// another socket.
func (l *Link) awaited() *held {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	l.asked = l.access != nil && l.server == nil && !l.closed
	if !l.asked {
		return nil
	}

	return l.access
}

// arrived ends the wait for a socket. It takes made as the connection if that still serves the newest set. made is nil
// for a socket that failed. A request that still waits then asks for the next one.
func (l *Link) arrived(made *server) bool {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	l.asked = false

	taken := made != nil && !l.closed && made.serves(l.access)
	if taken {
		l.server = made
	}

	l.change()

	return taken
}

func (l *Link) connect(
	ctx context.Context, conn net.Conn, set *held, silent *atomic.Bool,
) (*http.ClientConn, error) {
	ctx, cancel := context.WithTimeout(ctx, handshakeLimit)
	defer cancel()

	// The check of the server's ID takes the place of Go's check of the name, and knows no authority of the system.
	config := spiffe.ClientConfig(func() spiffe.Bundle { return set.bundle }, nil)
	config.ServerName = set.name

	secured := tls.Client(conn, config)

	err := secured.HandshakeContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("check the server: %w", err)
	}

	return startHTTP2(ctx, secured, silent)
}

// lose drops the connection once it can't be used anymore, and has each waiting request look again.
func (l *Link) lose(client *http.ClientConn) {
	if client.Err() == nil {
		return
	}

	l.mutex.Lock()

	old := l.server
	if old == nil || old.client != client {
		l.mutex.Unlock()

		return
	}

	l.server = nil
	l.change()
	l.mutex.Unlock()

	old.close()
}

// refuse marks a service's token of the set as refused, and says so once.
func (l *Link) refuse(set *held, service spiffe.Service) {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	token := set.tokens[service]
	if l.access != set || token == nil || token.refused {
		return // An older set, or another request already said it.
	}

	token.refused = true

	signal(l.refused)
}

// use is what one request goes out with.
type use struct {
	client *http.ClientConn
	silent *atomic.Bool
	set    *held
	token  spiffe.Secret
}

var errWait = errors.New("no connection or no usable token within 5 seconds")

// acquire waits for a connection and a usable token of the service, both of the newest set.
func (l *Link) acquire(ctx context.Context, service spiffe.Service) (use, error) {
	var (
		none     use
		deadline <-chan time.Time
	)

	for {
		now := l.look(service)

		switch {
		case now.closed:
			return none, fmt.Errorf("%w: the proxy is ending", ErrUnavailable)
		case now.ready:
			return now.use, nil
		}

		if deadline == nil {
			deadline = l.config.Clock.After(wait)
		}

		select {
		case <-now.changed:
		case <-deadline:
			return none, fmt.Errorf("%w: %w", ErrUnavailable, errWait)
		case <-ctx.Done():
			return none, fmt.Errorf("wait for the server: %w", context.Cause(ctx))
		}
	}
}

// sight is what a waiting request sees of the link.
type sight struct {
	use     use
	ready   bool
	closed  bool
	changed <-chan struct{}
}

// look drops a connection that has broken, asks for a socket if one is missing, and says what a request of the service
// can go out with now.
func (l *Link) look(service spiffe.Service) sight {
	var broken *server

	l.mutex.Lock()

	if l.server != nil && l.server.client.Err() != nil {
		broken, l.server = l.server, nil
	}

	l.ask()

	made, ready := l.usable(service)
	seen := sight{use: made, ready: ready, closed: l.closed, changed: l.changed}
	l.mutex.Unlock()

	broken.close()

	return seen
}

// usable returns what a request of the service can go out with now. The caller holds the mutex.
func (l *Link) usable(service spiffe.Service) (use, bool) {
	var none use

	if l.server == nil {
		return none, false
	}

	token := l.access.tokens[service]
	if token == nil || token.refused || l.config.Clock.Now() >= token.until {
		return none, false
	}

	return use{
		client: l.server.client, silent: l.server.silent, set: l.access, token: token.value,
	}, true
}
