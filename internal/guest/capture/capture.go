// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package capture

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"
)

// Port is where the guest listens for the connections that it captures.
const Port = 15001

const (
	acceptDelay = 100 * time.Millisecond
	dialTimeout = 30 * time.Second
	// halfCloseTimeout is how long a connection waits with no bytes from the
	// server once the program has closed its sending side.
	halfCloseTimeout = 30 * time.Second
	// maxCaptured limits what guest programs can make one listener hold. A
	// connection over it gets a reset.
	maxCaptured = 1024
)

// Names gives the name behind an address that the guest's DNS made up.
type Names interface {
	Name(address netip.Addr) (string, bool)
}

// Conn is a connection to a name. CloseWrite ends what the guest sends and
// leaves the answer open.
type Conn interface {
	io.ReadWriteCloser
	CloseWrite() error
}

// DialFunc opens a connection to a name or IP address outside the guest. The end
// of ctx ends the attempt, not a connection that it has returned.
type DialFunc func(ctx context.Context, name string, port uint16) (Conn, error)

// Serve takes each connection of listener and joins it to what dial returns for
// its destination. It uses the name when known, or the local IP address. It
// resets connections when the dial fails or the connection limit is reached.
// It ends when the listener closes, which the end of ctx does.
func Serve(ctx context.Context, listener net.Listener, names Names, dial DialFunc) {
	stop := context.AfterFunc(ctx, func() { _ = listener.Close() })
	defer stop()

	slots := make(chan struct{}, maxCaptured)

	for {
		conn, err := listener.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}

		if err != nil {
			// A guest program can use up the file descriptors for a while.
			time.Sleep(acceptDelay)

			continue
		}

		select {
		case slots <- struct{}{}:
			go func() {
				forward(ctx, conn, names, dial)
				<-slots
			}()
		default:
			refuse(conn)
		}
	}
}

// refuse resets a connection that forward doesn't get.
func refuse(conn net.Conn) {
	if client, ok := conn.(*net.TCPConn); ok {
		reset(client)
	}
}

func forward(ctx context.Context, conn net.Conn, names Names, dial DialFunc) {
	local, isTCP := conn.LocalAddr().(*net.TCPAddr)
	client, halfCloses := conn.(*net.TCPConn)

	if !isTCP || !halfCloses {
		_ = conn.Close()

		return
	}

	destination := local.AddrPort()

	address := destination.Addr().Unmap()

	name, ok := names.Name(address)
	if !ok {
		name = address.String()
	}

	dialCtx, cancel := context.WithTimeout(ctx, dialTimeout)
	upstream, err := dial(dialCtx, name, destination.Port())

	cancel()

	if err != nil {
		reset(client)

		return
	}

	relay(ctx, client, upstream)
}

// relay copies both ways until each side has ended. A failure in either
// direction resets the client, so a cut answer doesn't look like a whole one.
// Once the program has closed its sending side, the server has halfCloseTimeout
// between writes before the connection is aborted, so a program that gave up on
// a silent server frees its slot.
func relay(ctx context.Context, client *net.TCPConn, upstream Conn) {
	relayWith(ctx, client, upstream, func() { reset(client) })
}

func relayWith(ctx context.Context, client, upstream Conn, resetClient func()) {
	abort := sync.OnceFunc(func() {
		resetClient()

		_ = upstream.Close()
	})

	stop := context.AfterFunc(ctx, abort)
	defer stop()

	idle := time.AfterFunc(halfCloseTimeout, abort)
	idle.Stop()

	defer idle.Stop()

	var halfClosed atomic.Bool

	arm := func() {
		halfClosed.Store(true)
		idle.Reset(halfCloseTimeout)
	}
	touch := func() {
		if halfClosed.Load() {
			idle.Reset(halfCloseTimeout)
		}
	}

	sent := make(chan struct{})

	go func() {
		defer close(sent)

		pipe(upstream, client, arm, touch, abort)
	}()

	pipe(client, upstream, func() {}, touch, abort)
	<-sent

	_ = client.Close()
	_ = upstream.Close()
}

func pipe(to Conn, from io.Reader, arm, touch, abort func()) {
	_, err := io.Copy(touching{to, touch}, from)
	if err == nil {
		err = to.CloseWrite()
	}

	if err != nil {
		abort()

		return
	}

	arm()
}

type touching struct {
	io.Writer

	touch func()
}

func (t touching) Write(data []byte) (int, error) {
	t.touch()

	return t.Writer.Write(data) //nolint:wrapcheck // a Conn passes its errors through unchanged
}

// reset closes a connection with a TCP reset.
func reset(conn *net.TCPConn) {
	_ = conn.SetLinger(0)
	_ = conn.Close()
}
