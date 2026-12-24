// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

const signInLimit = time.Minute

// guestPort is the VM's port. guestconn.Serve ends its session when its listener
// closes, so this one hides that the VM's port has closed until Close.
type guestPort struct {
	net.Listener

	closed func() // the VM's port has closed
	close  sync.Once
	over   chan struct{}
}

func (p *guestPort) Accept() (net.Conn, error) {
	conn, err := p.Listener.Accept()
	if errors.Is(err, net.ErrClosed) {
		p.closed()
		<-p.over
	}

	return conn, err //nolint:wrapcheck // Serve looks for net.ErrClosed
}

func (p *guestPort) Close() error {
	p.close.Do(func() { close(p.over) })

	return p.Listener.Close() //nolint:wrapcheck // as it is
}

// outcome is a session's control stream, or why there's none.
type outcome struct {
	control *guestconn.Control
	err     error
}

// signIn is the wait for the guest. The guest, the end of its VM, and a Start
// that gives up can all settle it at the same time, and only the first one does.
type signIn struct {
	settling sync.Once
	outcome  chan outcome // has room for the one

	mu   sync.Mutex
	last error // why the newest attempt failed
}

func (s *signIn) settle(control *guestconn.Control, err error) {
	s.settling.Do(func() { s.outcome <- outcome{control, err} })
}

// failed takes the reason why a connection ended. The guest tries again, unless
// that can't help.
func (s *signIn) failed(reason error) {
	switch {
	case errors.Is(reason, shared.ErrRefused):
		s.settle(nil, errRefused)
	case guestconn.IsViolation(reason):
		s.settle(nil, fmt.Errorf("the guest didn't sign in: %w", reason))
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.last = reason
}

// wait returns the session's control stream. It waits up to signInLimit.
func (s *signIn) wait(ctx context.Context) (*guestconn.Control, error) {
	limit := time.NewTimer(signInLimit)
	defer limit.Stop()

	select {
	case first := <-s.outcome:
		return first.control, first.err
	case <-ctx.Done():
		s.settle(nil, fmt.Errorf("stopped waiting for the guest to sign in: %w", ctx.Err()))
	case <-limit.C:
		s.mu.Lock()
		last := s.last
		s.mu.Unlock()

		s.settle(nil, fmt.Errorf("no sign-in from the guest within a minute: the VM image may not "+
			"belong to this afakt, or the computer is busy (last attempt: %w)", last))
	}

	first := <-s.outcome // the guest may have signed in just before

	return first.control, first.err
}
