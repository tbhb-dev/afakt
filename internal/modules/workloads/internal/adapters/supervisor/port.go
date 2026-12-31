// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

const (
	// signInLimit is how long the port of the virtual machine is open at most. A guest that hasn't signed in by then
	// can't anymore.
	signInLimit = time.Minute
	// guestEvery is the least time between two connections of the guest that go to the workload proxy.
	guestEvery = 100 * time.Millisecond
	// lastTry is how long the workload proxy may take to say why no guest signed in, once the port has closed.
	lastTry = 10 * time.Second
)

var errNoSignIn = errors.New(
	"no guest signed in within a minute: the VM image may not belong to this afakt, the computer may be busy, " +
		"or the guest's kernel may have crashed",
)

// guestPort is the port of the virtual machine, where the guest connects. It stays open until the guest has signed in,
// and each connection goes to the workload proxy. The guest dials again after one that failed, so a stray connection
// doesn't cost the boot. The supervisor reads none of them.
type guestPort struct {
	listener net.Listener
	over     <-chan struct{} // closes when the port has to close
	why      func() error    // why it had to
	shut     context.CancelFunc
	passing  sync.WaitGroup
}

// openPort keeps listener open until close, ctx's end, or limit.
func openPort(ctx context.Context, listener net.Listener, limit time.Duration) *guestPort {
	open, shut := context.WithTimeoutCause(ctx, limit, errNoSignIn)
	context.AfterFunc(open, func() { _ = listener.Close() })

	return &guestPort{
		listener: listener, over: open.Done(), why: func() error { return context.Cause(open) },
		shut: shut, passing: sync.WaitGroup{},
	}
}

// accept takes one connection of the guest, and returns a descriptor of it.
func (p *guestPort) accept() (*os.File, error) {
	guest, err := p.listener.Accept()
	if err != nil {
		return nil, fmt.Errorf("accept the boot's guest: %w", errors.Join(p.why(), err))
	}

	defer func() { _ = guest.Close() }()

	descriptor, err := proxyproc.SocketFile(guest)
	if err != nil {
		return nil, fmt.Errorf("pass the guest's socket to the workload proxy: %w", err)
	}

	return descriptor, nil
}

// pass sends first to the workload proxy over its socket, and then each further connection until the port closes. It
// closes that socket, which tells the proxy that no more come.
func (p *guestPort) pass(first *os.File, proxy net.Conn) {
	// A wait for the workload proxy's receipt ends with the port. The proxy has what it signed the guest in on.
	p.passing.Go(func() {
		<-p.over

		_ = proxy.SetDeadline(time.Unix(1, 0))
	})

	p.passing.Go(func() {
		defer func() { _ = proxy.Close() }()

		for guest := first; guest != nil; {
			err := sockets.Pass(proxy, guest)
			_ = guest.Close()

			if err != nil {
				return // The proxy has ended, or takes no more.
			}

			select {
			case <-p.over:
				return
			case <-time.After(guestEvery):
			}

			guest, err = p.accept()
			if err != nil {
				return
			}
		}
	})
}

// close closes the port.
func (p *guestPort) close() {
	p.shut()
	_ = p.listener.Close()
	p.passing.Wait()
}
