// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverlink

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"sync/atomic"
	"time"
)

// A network that breaks without a word gets noticed after serverPingAfter without data, when no answer to a ping comes
// in serverPingLimit. The limit is under 5 s, so that both together leave a second of 10 for the next socket.
const (
	serverPingAfter = 5 * time.Second
	serverPingLimit = 4 * time.Second
	// serverWriteLimit is how long a write may make no progress before the connection ends.
	serverWriteLimit = 30 * time.Second
	// lostPing is what Go's HTTP/2 counts when it ends a connection whose ping got no answer.
	lostPing = "conn_close_lost_ping"
)

// NewTransport returns the transport of one of afakt's own HTTP/2 connections, such as a proxy's link to the server,
// over which answers stream for a long time. A ping goes out after pingAfter without data and has pingLimit for its
// answer, and a write that makes no progress ends after writeLimit. A zero pingAfter sends no pings, and a zero
// writeLimit sets no limit on a write. It takes no proxy from the environment. Whoever takes it says how it dials.
//
//nolint:forbidigo // Pings check the server connection. The write limit also covers the preface.
func NewTransport(
	protocols *http.Protocols, pingAfter, pingLimit, writeLimit time.Duration,
) *http.Transport {
	//nolint:exhaustruct_v5 // Go's defaults, and no proxy from the environment.
	return &http.Transport{
		Protocols:          protocols,
		DisableCompression: true,
		HTTP2: &http.HTTP2Config{
			SendPingTimeout:  pingAfter,
			PingTimeout:      pingLimit,
			WriteByteTimeout: writeLimit,
		},
	}
}

// startHTTP2 starts HTTP/2 on conn, whose handshake with the server is done and checked. The connection has a
// transport of its own, so it dials nothing, takes no proxy from the environment, and follows no redirect. It sets
// silent once it ends because the server didn't answer a ping.
func startHTTP2(
	ctx context.Context, conn *tls.Conn, silent *atomic.Bool,
) (*http.ClientConn, error) {
	var protocols http.Protocols

	protocols.SetHTTP2(true)

	transport := NewTransport(&protocols, serverPingAfter, serverPingLimit, serverWriteLimit)
	// Go says it before it ends the connection's requests, so each of them sees it.
	transport.HTTP2.CountError = func(kind string) {
		if kind == lostPing {
			silent.Store(true)
		}
	}
	transport.DialTLSContext = func(context.Context, string, string) (net.Conn, error) {
		return conn, nil
	}

	// The address dials nothing, and each request brings its own.
	made, err := transport.NewClientConn(ctx, "https", "server:443")
	if err != nil {
		return nil, fmt.Errorf("start HTTP/2 to the server: %w", err)
	}

	return made, nil
}
