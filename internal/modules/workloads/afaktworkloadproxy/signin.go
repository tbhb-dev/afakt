// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkloadproxy

import (
	"context"
	"errors"
	"net"
	"sync"

	"go.tbhb.dev/afakt/internal/guestclient"
)

// maxSignIns is the most connections of the guest that try to sign in at once.
const maxSignIns = 4

var errNoGuest = errors.New("the guest made no connection")

// signIns are the guest's tries to sign in. The first whose handshake completes is the boot's only one.
type signIns struct {
	guests net.Listener

	mu      sync.Mutex
	pending map[net.Conn]struct{} // The connections of the tries that still run.
	session *guestclient.Session
	failed  error // why the last try failed
	over    bool  // No try counts anymore.
}

// signIn takes the guest's connections until the TLS handshake of one completes, and then closes guests. The guest
// shows no certificate, so this is how the host knows it: that connection is the only one of the boot, also if its
// session then fails. The host answers one handshake at a time, so no other connection gets a byte while one runs. The
// guest dials again after a handshake that failed, and the supervisor passes each connection on until guests ends, so
// that a stray one costs no boot.
func signIn(
	ctx context.Context, guests net.Listener, identity guestclient.Identity,
) (*guestclient.Session, error) {
	tries := &signIns{
		guests: guests, mu: sync.Mutex{}, pending: map[net.Conn]struct{}{}, session: nil,
		failed: errNoGuest, over: false,
	}
	defer context.AfterFunc(ctx, tries.stop)()
	defer tries.stop()

	var running sync.WaitGroup

	slots, turn := make(chan struct{}, maxSignIns), make(chan struct{}, 1)

	for {
		slots <- struct{}{}

		accepted, err := guests.Accept()
		if err != nil {
			break
		}

		conn := &turnConn{
			Conn: accepted, turn: turn, closed: make(chan struct{}), once: sync.Once{}, held: false,
		}
		if !tries.add(conn) {
			break
		}

		running.Go(func() {
			defer func() { <-slots }()

			session, err := guestclient.Connect(ctx, conn, identity)
			if errors.Is(err, guestclient.ErrHandshake) {
				conn.pass()
			}

			tries.took(conn, session, err)
		})
	}

	running.Wait()

	return tries.result()
}

// add counts conn among the tries. It closes one that comes too late.
func (s *signIns) add(conn net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.over {
		_ = conn.Close()

		return false
	}

	s.pending[conn] = struct{}{}

	return true
}

// took is what one try came to.
func (s *signIns) took(conn net.Conn, session *guestclient.Session, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.pending, conn)

	switch {
	case s.over:
		if session != nil {
			_ = session.Close()
		}
	case err == nil:
		s.session = session
		s.end()
	default:
		s.failed = err
		if !errors.Is(err, guestclient.ErrHandshake) {
			s.end()
		}
	}
}

// stop takes no more tries.
func (s *signIns) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.end()
}

// end takes no more tries, and ends those that still run. The caller holds mu.
func (s *signIns) end() {
	s.over = true
	_ = s.guests.Close()

	for conn := range s.pending {
		_ = conn.Close()
	}
}

func (s *signIns) result() (*guestclient.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.session == nil {
		return nil, s.failed
	}

	return s.session, nil
}

// turnConn is the connection of one try. The first write on it, which is the host's answer in the handshake, waits for
// the turn. The try keeps the turn, unless its handshake fails.
type turnConn struct {
	net.Conn

	turn   chan struct{} // has a value while a try has the turn
	closed chan struct{}
	once   sync.Once
	held   bool // Set in the handshake, by the try's own goroutine.
}

// Write sends data, once this try has the turn.
func (c *turnConn) Write(data []byte) (int, error) {
	if !c.held {
		select {
		case c.turn <- struct{}{}:
			c.held = true
		case <-c.closed:
			return 0, net.ErrClosed
		}
	}

	n, err := c.Conn.Write(data)

	return n, errors.Join(err)
}

// Close closes the connection, and ends a wait for the turn.
func (c *turnConn) Close() error {
	c.once.Do(func() { close(c.closed) })

	return errors.Join(c.Conn.Close())
}

// pass gives the turn to the next try.
func (c *turnConn) pass() {
	if c.held {
		<-c.turn
	}
}
