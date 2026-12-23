// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmproxy

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"

	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	// maxConnections is the most connections of one workload at a time. Each has
	// one request at a time, so it's also the most requests.
	maxConnections = 16
	httpsPort      = 443
)

// The reasons why [Proxy.Connect] refuses a tunnel.
var (
	ErrTarget = errors.New("the model proxy answers for " + Name + ":443 only")
	ErrBusy   = errors.New("the workload has too many connections to the model proxy")
	ErrEnded  = errors.New("the model proxy has ended")
)

var errServerName = errors.New("the handshake doesn't ask for " + Name)

// Proxy is the model proxy of one workload.
type Proxy struct {
	link port.ModelLink
	tls  *tls.Config
	// A connection takes a slot while it's served.
	slots    chan struct{}
	accepted chan *Tunnel
	ended    chan struct{}
}

// New returns a proxy that answers with a certificate from ca and sends each
// request over link. It takes connections while [Proxy.Run] runs.
func New(ca *CA, link port.ModelLink) (*Proxy, error) {
	certificate, err := ca.ServerCertificate()
	if err != nil {
		return nil, fmt.Errorf("make the model proxy's certificate: %w", err)
	}

	config := &tls.Config{ //nolint:exhaustruct_v5 // Go's defaults for the rest
		MinVersion: tls.VersionTLS13,
		NextProtos: []string{"http/1.1"},
		// A ticket is written before the client reads, and a tunnel holds nothing.
		SessionTicketsDisabled: true,
		GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			if !strings.EqualFold(hello.ServerName, Name) {
				return nil, errServerName
			}

			return &certificate, nil
		},
	}

	return &Proxy{
		link: link, tls: config, slots: make(chan struct{}, maxConnections),
		accepted: make(chan *Tunnel), ended: make(chan struct{}),
	}, nil
}

// Run serves the connections of the workload until ctx ends. It then ends every
// connection and request, and returns once all of them are done. Call it once.
func (p *Proxy) Run(ctx context.Context) {
	var connections sync.WaitGroup

	defer connections.Wait()
	defer close(p.ended)

	for {
		select {
		case conn := <-p.accepted:
			connections.Go(func() {
				defer func() { <-p.slots }()

				p.serve(ctx, conn)
			})
		case <-ctx.Done():
			return
		}
	}
}

// Connect opens a connection to the proxy and returns the guest's end, for a
// tunnel to name and number, which have to be [Name] and 443. It waits for Run,
// or until ctx, the tunnel's, ends.
func (p *Proxy) Connect(ctx context.Context, name string, number uint16) (*Tunnel, error) {
	if name != Name || number != httpsPort {
		return nil, ErrTarget
	}

	select {
	case p.slots <- struct{}{}:
	default:
		return nil, ErrBusy
	}

	guest, own := tunnel()

	var err error

	select {
	case p.accepted <- own:
		return guest, nil
	case <-p.ended:
		err = ErrEnded
	case <-ctx.Done():
		err = fmt.Errorf("connect to the model proxy: %w", ctx.Err())
	}

	<-p.slots

	return nil, err
}

// serve ends the TLS of one connection and answers its requests.
func (p *Proxy) serve(ctx context.Context, conn net.Conn) {
	defer func() { _ = conn.Close() }()
	// Closing under TLS never waits for a harness that stopped reading.
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()

	secured := tls.Server(conn, p.tls)

	handshake, cancel := context.WithTimeout(ctx, headTimeout)
	defer cancel()

	if secured.HandshakeContext(handshake) == nil {
		Serve(ctx, secured, p.link)
	}
}
