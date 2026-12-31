// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmlink

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"time"
)

// A network that breaks without a word gets noticed after serverPingAfter without data, when no answer to a ping comes
// in serverPingLimit. The limit is under 5 s, so that both together leave a second of 10 for the next socket.
const (
	serverPingAfter = 5 * time.Second
	serverPingLimit = 4 * time.Second
)

// Connect starts HTTP/2 on conn, whose handshake with the server is done and checked. The connection has a client's
// transport of its own, so it dials nothing, takes no proxy from the environment, and follows no redirect.
func Connect(ctx context.Context, conn *tls.Conn) (*http.ClientConn, error) {
	transport := New(nil, "", "", nil).transport
	transport.Protocols.SetUnencryptedHTTP2(false)
	transport.Protocols.SetHTTP2(true)
	transport.HTTP2.SendPingTimeout, transport.HTTP2.PingTimeout = serverPingAfter, serverPingLimit
	transport.DialContext = nil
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
