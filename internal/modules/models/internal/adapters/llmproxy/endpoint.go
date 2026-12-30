// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmproxy

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"slices"
	"sync"

	"go.tbhb.dev/afakt/internal/platform/egress"
)

// Endpoint serves the connections that need the workload's authority.
type Endpoint struct {
	authority *CA
	configs   map[string]*tls.Config
	hosts     []string
	link      Link
	brokered  map[string]http.Handler
}

// NewEndpoint makes one authority for the model and the hosts with credentials.
func NewEndpoint(
	link Link,
	modelHosts []string,
	brokered map[string]http.Handler,
) (*Endpoint, error) {
	names := append(slices.Clone(modelHosts), slices.Collect(maps.Keys(brokered))...)

	authority, err := NewCA(names...)
	if err != nil {
		return nil, fmt.Errorf("make the workload's authority: %w", err)
	}

	endpoint := &Endpoint{
		authority: authority, configs: make(map[string]*tls.Config),
		hosts: slices.Clone(modelHosts), link: link, brokered: maps.Clone(brokered),
	}
	for _, name := range names {
		cert, err := authority.ServerCertificateFor(name)
		if err != nil {
			return nil, fmt.Errorf("make the certificate for %s: %w", name, err)
		}

		endpoint.configs[name] = serverTLS(name, cert)
	}

	return endpoint, nil
}

// Certificate gives the guest the PEM certificate of the workload's authority.
func (e *Endpoint) Certificate() []byte { return e.authority.CertificatePEM() }

// Hosts lists the model routes. The workload proxy separately knows the hosts with credentials.
func (e *Endpoint) Hosts() []string { return slices.Clone(e.hosts) }

// Serve ends the encryption of a single authorized connection.
func (e *Endpoint) Serve(ctx context.Context, host string, conn net.Conn) {
	defer func() { _ = conn.Close() }()

	config, ok := e.configs[host]
	if !ok {
		return
	}

	secured := tls.Server(conn, config)

	handshake, cancel := context.WithTimeout(ctx, headTimeout)
	err := secured.HandshakeContext(handshake)

	cancel()

	if err != nil {
		return
	}

	switch {
	case e.brokered[host] != nil:
		serveBrokered(ctx, secured, e.brokered[host])
	case host == egress.ModelName:
		Serve(ctx, secured, e.link)
	default:
		ServeToken(ctx, secured, host)
	}
}

// serveBrokered serves HTTP over the one TLS connection until it closes.
func serveBrokered(ctx context.Context, conn net.Conn, handler http.Handler) {
	listener := &onlyConn{conn: conn, done: make(chan struct{}), once: sync.Once{}}
	server := new(http.Server)
	server.Handler = handler
	server.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)
	server.ReadHeaderTimeout = headTimeout
	server.IdleTimeout = idleTimeout
	server.BaseContext = func(net.Listener) context.Context { return ctx }
	server.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			_ = listener.Close()
		}
	}

	defer context.AfterFunc(ctx, func() { _ = server.Close() })()

	_ = server.Serve(listener)
}

type onlyConn struct {
	conn net.Conn
	done chan struct{}
	once sync.Once
}

func (l *onlyConn) Accept() (net.Conn, error) {
	if l.conn != nil {
		conn := l.conn
		l.conn = nil

		return conn, nil
	}

	<-l.done

	return nil, net.ErrClosed
}

func (l *onlyConn) Close() error {
	l.once.Do(func() { close(l.done) })

	return nil
}

func (*onlyConn) Addr() net.Addr { return &net.UnixAddr{Net: "unix", Name: "brokered"} }
