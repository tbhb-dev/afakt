// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"errors"
	"net"
	"sync"
)

// guestPort is the VM's port as guestconn.Serve gets it. Serve ends its session
// when its listener closes, so this one stays open after the VM's port has
// closed, until Close.
type guestPort struct {
	net.Listener // the VM's port

	shut   func()        // closes the VM's port, once
	closed func()        // hears that the VM's port is closed
	over   chan struct{} // closes when Serve has to end
	finish func()        // closes over, once
}

func newPort(listener net.Listener, closed func()) *guestPort {
	over := make(chan struct{})

	return &guestPort{
		Listener: listener, closed: closed, over: over,
		shut:   sync.OnceFunc(func() { _ = listener.Close() }),
		finish: sync.OnceFunc(func() { close(over) }),
	}
}

// Accept returns the error of a closed port only after Close.
func (p *guestPort) Accept() (net.Conn, error) {
	conn, err := p.Listener.Accept()
	if errors.Is(err, net.ErrClosed) {
		p.closed()
		<-p.over
	}

	return conn, err //nolint:wrapcheck // Serve looks for net.ErrClosed
}

func (p *guestPort) Close() error {
	p.shut()
	p.finish()

	return nil
}
