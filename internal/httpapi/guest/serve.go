// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guest

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	// handshakeLimit bounds the TLS handshake.
	handshakeLimit = 4 * time.Second
	// ShutdownLinger is how long the connection stays after the answer to shutdown, so that the answer leaves
	// before the guest powers off. The host waits clearly longer than this before it forces the VM to stop.
	ShutdownLinger = time.Second
	// What the host can have open at once: its calls and streams of tasks, and both streams of each of the 64
	// connections that it opens at once, and the one stream of the name lookups. And what it can send ahead on one
	// stream.
	maxStreams     = 144 + 2*64 + 1
	streamWindow   = 64 << 10
	maxHeaderBytes = 32 << 10
)

var errPeer = errors.New("not the host of this boot")

// Identity is what one boot's files give the guest.
type Identity struct {
	Certificate tls.Certificate // The guest's certificate and key, which stay in memory.
	Host        []byte          // DER. The one certificate that the guest accepts.
}

// Serve is the guest's end of the link, on a connection that the caller has dialed to the host. The guest is the TLS
// client, and then the HTTP/2 server of mux on that one connection. It returns nil only if a shutdown worked and its
// answer was sent, so that the caller can power off. It returns an error when the shutdown failed, or when the
// connection is lost before one. It closes conn, and also ends the connection when ctx ends. Nothing connects again.
func (h *Handler) Serve(
	ctx context.Context, conn net.Conn, identity Identity, mux http.Handler,
) error {
	secured, err := identity.connect(ctx, conn)
	if err != nil {
		return fmt.Errorf("sign in to the host: %w", err)
	}

	var protocols http.Protocols

	protocols.SetUnencryptedHTTP2(true) // inside the TLS that's already there

	only := new(oneConn)
	only.conn, only.closed = make(chan net.Conn, 1), make(chan struct{})
	// The type hides the TLS from the server, which would look for a handshake to do.
	only.conn <- struct{ net.Conn }{secured}

	server := newServer(mux, &protocols, only)
	over := make(chan struct{})
	failed := make(chan error, 1)

	go func() {
		defer close(over)

		var sent error

		select {
		case sent = <-h.off:
			time.Sleep(ShutdownLinger)
		case <-ctx.Done():
			sent = context.Cause(ctx)
		case <-only.closed:
			sent = net.ErrClosed
		}

		failed <- sent

		// The connection under TLS first: a close of TLS would wait for a host that doesn't read.
		_ = secured.NetConn().Close()
		_ = server.Close()
	}()

	err = server.Serve(only)

	<-over
	h.stopping.Wait() // A shutdown goes on to its end.

	return h.ended(<-failed, err)
}

// newServer serves mux on the connection of only, and closes only once that connection has ended.
func newServer(mux http.Handler, protocols *http.Protocols, only *oneConn) *http.Server {
	// Silence doesn't end a connection, so there's no ping: the host is on the same computer, which can be busy or
	// asleep, and a lost session is lost work.
	limits := new(http.HTTP2Config)
	limits.MaxConcurrentStreams = maxStreams
	limits.MaxReceiveBufferPerStream = streamWindow
	limits.MaxReceiveBufferPerConnection = maxStreams * streamWindow

	server := new(http.Server)
	server.Handler, server.Protocols, server.HTTP2 = mux, protocols, limits
	server.MaxHeaderBytes, server.ReadHeaderTimeout = maxHeaderBytes, handshakeLimit
	server.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)
	server.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			_ = only.Close()
		}
	}

	return server
}

// ended is the result of Serve, whose connection ended with why.
func (h *Handler) ended(why, served error) error {
	h.mu.Lock()
	closing := h.closing
	h.mu.Unlock()

	// A shutdown that the loss of the connection overtook has reported by now.
	select {
	case why = <-h.off:
	default:
	}

	switch {
	case closing && why == nil:
		return nil
	case closing:
		return fmt.Errorf("shutdown: %w", why)
	case why == nil:
		why = served
	}

	return fmt.Errorf("guest connection lost: %w", why)
}

// connect does the TLS handshake as the client. No byte of HTTP moves until each end has the other's certificate.
func (i Identity) connect(ctx context.Context, conn net.Conn) (*tls.Conn, error) {
	host, err := x509.ParseCertificate(i.Host)
	if err == nil && len(host.DNSNames) == 0 {
		err = errPeer
	}

	if err != nil {
		_ = conn.Close()

		return nil, fmt.Errorf("the host's certificate: %w", err)
	}

	roots := x509.NewCertPool()
	roots.AddCert(host)

	var config tls.Config

	config.MinVersion, config.SessionTicketsDisabled = tls.VersionTLS13, true
	config.Certificates, config.NextProtos = []tls.Certificate{i.Certificate}, []string{"h2"}
	config.RootCAs, config.ServerName = roots, host.DNSNames[0]
	config.VerifyConnection = func(state tls.ConnectionState) error {
		if len(state.PeerCertificates) == 0 || !bytes.Equal(state.PeerCertificates[0].Raw, i.Host) {
			return errPeer
		}

		return nil
	}

	secured := tls.Client(conn, &config)

	ctx, cancel := context.WithTimeout(ctx, handshakeLimit)
	defer cancel()

	err = secured.HandshakeContext(ctx)

	// Go's defaults offer the hybrid key exchange but also accept classical ones.
	if state := secured.ConnectionState(); err == nil &&
		(state.NegotiatedProtocol != "h2" || state.CurveID != tls.X25519MLKEM768) {
		err = errPeer
	}

	if err != nil {
		_ = conn.Close()

		return nil, fmt.Errorf("TLS: %w", err)
	}

	return secured, nil
}

// oneConn is a listener with the one connection that the guest dialed.
type oneConn struct {
	conn   chan net.Conn
	closed chan struct{}
	once   sync.Once
}

// Accept returns the connection once, and then waits for Close.
func (l *oneConn) Accept() (net.Conn, error) {
	select {
	case conn := <-l.conn:
		return conn, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

// Close ends the listener.
func (l *oneConn) Close() error {
	l.once.Do(func() { close(l.closed) })

	return nil
}

// Addr returns an address of no use.
func (*oneConn) Addr() net.Addr { return &net.UnixAddr{Name: "host", Net: "unix"} }
