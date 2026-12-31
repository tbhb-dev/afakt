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

// signIns are the guest's tries to sign in. The first that works is the boot's only session.
type signIns struct {
	guests net.Listener

	mu      sync.Mutex
	pending map[net.Conn]struct{} // The connections of the tries that still run.
	session *guestclient.Session
	failed  error // why the last try failed
	over    bool  // No try counts anymore.
}

// signIn takes the guest's connections until one signs the guest in, and then closes guests. The guest dials again
// after a try that failed, and the supervisor passes each connection on until guests ends, so that a stray one costs
// no boot. A guest that signs in and then breaks the protocol gets no other try.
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

	slots := make(chan struct{}, maxSignIns)

	for {
		slots <- struct{}{}

		conn, err := guests.Accept()
		if err != nil || !tries.add(conn) {
			break
		}

		running.Go(func() {
			defer func() { <-slots }()

			session, err := guestclient.Connect(ctx, conn, identity)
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
		// Only a connection that finished the handshake gets far enough to break the protocol.
		if errors.Is(err, guestclient.ErrViolation) {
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
