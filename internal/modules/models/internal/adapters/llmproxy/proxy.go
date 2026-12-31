// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmproxy

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"

	"go.tbhb.dev/afakt/internal/platform/egress"
)

const (
	// maxConnections limits each host in one workload. Each connection serves
	// one request at a time.
	maxConnections = 16
	httpsPort      = 443
)

// The reasons why [Proxy.Dial] refuses a tunnel.
var (
	ErrTarget = errors.New("the model proxy answers for configured names on port 443 only")
	ErrBusy   = errors.New("the workload has too many connections to the model proxy")
	ErrEnded  = errors.New("the model proxy has ended")
)

var (
	errServerName = errors.New("the handshake doesn't ask for the tunnel's name")
	errModelName  = errors.New("the model host cannot serve local token requests")
	errExtraName  = errors.New("an extra host needs a handler and a name of its own")
)

type proxyHost struct {
	name  string
	tls   *tls.Config
	slots chan struct{}
	// handler answers an extra host's requests. It's nil for the other hosts.
	handler http.Handler
}

type accepted struct {
	conn *Tunnel
	host proxyHost
}

// Proxy is the model proxy of one workload.
type Proxy struct {
	link     Link
	hosts    map[string]proxyHost
	accepted chan accepted
	ended    chan struct{}
}

// Open returns a proxy as [New] does, with a CA of its own, and the CA's certificate
// that the guest has to trust, as PEM.
func Open(
	link Link, extra map[string]http.Handler, localTokenHosts ...string,
) (*Proxy, []byte, error) {
	names := append(slices.Sorted(maps.Keys(extra)), localTokenHosts...)

	authority, err := NewCA(names...)
	if err != nil {
		return nil, nil, fmt.Errorf("make the workload's CA: %w", err)
	}

	proxy, err := New(authority, link, extra, localTokenHosts...)
	if err != nil {
		return nil, nil, fmt.Errorf("make the model proxy: %w", err)
	}

	return proxy, authority.CertificatePEM(), nil
}

// New returns a proxy that sends requests for [egress.ModelName] over link when
// link is set, and answers requests for localTokenHosts itself. The requests for
// each name of extra go to its handler. It takes connections while [Proxy.Run] runs.
func New(
	authority *CA, link Link, extra map[string]http.Handler, localTokenHosts ...string,
) (*Proxy, error) {
	if slices.Contains(localTokenHosts, egress.ModelName) {
		return nil, errModelName
	}

	for name, handler := range extra {
		if handler == nil || name == egress.ModelName || slices.Contains(localTokenHosts, name) {
			return nil, fmt.Errorf("%w: %q", errExtraName, name)
		}
	}

	names := slices.Clone(localTokenHosts)
	if link != nil {
		names = append(names, egress.ModelName)
	}

	names = append(names, slices.Sorted(maps.Keys(extra))...)
	hosts := make(map[string]proxyHost, len(names))

	for _, name := range names {
		if _, configured := hosts[name]; configured {
			continue
		}

		certificate, err := authority.ServerCertificateFor(name)
		if err != nil {
			return nil, fmt.Errorf("make the proxy certificate for %s: %w", name, err)
		}

		hosts[name] = proxyHost{
			name:    name,
			tls:     serverTLS(name, certificate),
			slots:   make(chan struct{}, maxConnections),
			handler: extra[name],
		}
	}

	return &Proxy{
		link:     link,
		hosts:    hosts,
		accepted: make(chan accepted),
		ended:    make(chan struct{}),
	}, nil
}

func serverTLS(name string, certificate tls.Certificate) *tls.Config {
	return &tls.Config{ //nolint:exhaustruct_v5 // Go's defaults for the rest
		MinVersion: tls.VersionTLS13,
		NextProtos: []string{"http/1.1"},
		// A ticket is written before the client reads, and a tunnel holds nothing.
		SessionTicketsDisabled: true,
		GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			if !strings.EqualFold(hello.ServerName, name) {
				return nil, errServerName
			}

			return &certificate, nil
		},
	}
}

// Run serves the connections of the workload until ctx ends. It then ends every
// connection and request, and returns once all of them are done. Call it once.
func (p *Proxy) Run(ctx context.Context) {
	var connections sync.WaitGroup

	defer connections.Wait()
	defer close(p.ended)

	for {
		select {
		case item := <-p.accepted:
			connections.Go(func() {
				defer func() { <-item.host.slots }()

				p.serve(ctx, item)
			})
		case <-ctx.Done():
			return
		}
	}
}

// Dial opens a connection to the proxy and returns the guest's end, a [Tunnel] to
// a configured name on port 443. It waits for Run or until ctx ends.
func (p *Proxy) Dial(ctx context.Context, name string, number uint16) (interface {
	net.Conn
	CloseWrite() error
}, error,
) {
	host, ok := p.hosts[name]
	if !ok || number != httpsPort {
		return nil, ErrTarget
	}

	select {
	case host.slots <- struct{}{}:
	default:
		return nil, ErrBusy
	}

	guest, own := tunnel()

	var err error

	select {
	case p.accepted <- accepted{conn: own, host: host}:
		return guest, nil
	case <-p.ended:
		err = ErrEnded
	case <-ctx.Done():
		err = fmt.Errorf("connect to the model proxy: %w", ctx.Err())
	}

	<-host.slots

	return nil, err
}

// serve ends the TLS of one connection and answers its requests.
func (p *Proxy) serve(ctx context.Context, item accepted) {
	conn := item.conn

	defer func() { _ = conn.Close() }()
	// Closing under TLS never waits for a harness that stopped reading.
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()

	secured := tls.Server(conn, item.host.tls)

	handshake, cancel := context.WithTimeout(ctx, headTimeout)
	defer cancel()

	if secured.HandshakeContext(handshake) != nil {
		return
	}

	switch {
	case item.host.name == egress.ModelName:
		Serve(ctx, secured, p.link)
	case item.host.handler != nil:
		serveHandler(ctx, secured, item.host.name, item.host.handler)
	default:
		ServeToken(ctx, secured, item.host.name)
	}
}
