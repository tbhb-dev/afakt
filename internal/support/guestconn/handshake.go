// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

const (
	// timeout bounds the TLS handshake, on both ends.
	timeout  = 4 * time.Second
	protocol = "h2"
)

var (
	// ErrNegotiation reports a connection without HTTP/2 or hybrid key exchange.
	ErrNegotiation = errors.New("guest connection needs ALPN h2 and X25519MLKEM768")
	// ErrRefused reports a handshake that failed because one end didn't take the
	// other, and not only because the connection was lost or late.
	ErrRefused = errors.New("sign-in refused")
)

// Accept authenticates a guest on a connection that the caller accepted: the
// guest has to show the workload's client certificate. It blocks for up to 4 s,
// so run it in a goroutine of its own for each connection. On failure it closes
// conn.
func (h *Host) Accept(ctx context.Context, conn net.Conn) (*tls.Conn, error) {
	config := settings(h.certificate)
	config.ClientAuth = tls.RequireAndVerifyClientCert
	config.ClientCAs = h.clients

	return run(ctx, tls.Server(conn, config))
}

// Connect authenticates the host on a connection that the caller dialed, and
// shows the guest's client certificate. It blocks for up to 4 s. On failure it
// closes conn.
//
// TLS 1.3 lets a client finish before the server has verified it, so success
// here doesn't mean that the host took the guest. A refusal fails the reads and
// writes that follow.
func (g Guest) Connect(ctx context.Context, conn net.Conn) (*tls.Conn, error) {
	host, err := x509.ParseCertificate(g.HostCertificate) // exactly one
	if err != nil {
		_ = conn.Close()

		return nil, fmt.Errorf("guest connection host certificate: %w", err)
	}

	client, err := tls.X509KeyPair(g.ClientCertificate, g.ClientKey)
	if err != nil {
		_ = conn.Close()

		return nil, fmt.Errorf("guest connection client certificate: %w", err)
	}

	config := settings(client)
	config.RootCAs = x509.NewCertPool()
	config.RootCAs.AddCert(host)
	config.ServerName = serverName

	return run(ctx, tls.Client(conn, config))
}

// settings is the TLS configuration that both ends share.
func settings(certificate tls.Certificate) *tls.Config {
	var config tls.Config

	config.MinVersion = tls.VersionTLS13
	config.Certificates = []tls.Certificate{certificate}
	config.NextProtos = []string{protocol}
	config.SessionTicketsDisabled = true

	return &config
}

// run does the TLS handshake. No byte of the caller's protocol moves until it
// succeeds.
func run(ctx context.Context, secured *tls.Conn) (*tls.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	err := handshake(ctx, secured)
	if err != nil {
		_ = secured.NetConn().Close()

		if !lost(err) {
			err = fmt.Errorf("%w: %w", ErrRefused, err)
		}

		return nil, fmt.Errorf("guest connection handshake: %w", err)
	}

	return secured, nil
}

// errortype has to know how the type is used.
var _ error = (*net.OpError)(nil)

// lost reports whether a handshake failed because the connection was lost or
// late.
func lost(err error) bool {
	for _, target := range []error{
		io.EOF, io.ErrUnexpectedEOF, net.ErrClosed, context.Canceled, context.DeadlineExceeded,
	} {
		if errors.Is(err, target) {
			return true
		}
	}

	// TLS reports the other end's alert as a "remote error".
	if operation, found := errors.AsType[*net.OpError](err); found {
		return operation.Op != "remote error"
	}

	late, ok := errors.AsType[net.Error](err)

	return ok && late.Timeout()
}

func handshake(ctx context.Context, conn *tls.Conn) error {
	// The end of ctx closes the connection, which ends a blocked handshake.
	err := conn.HandshakeContext(ctx)
	if err != nil {
		return fmt.Errorf("TLS: %w", err)
	}

	state := conn.ConnectionState()
	// Go's defaults offer the hybrid exchange but also accept classical ones.
	if state.NegotiatedProtocol != protocol || state.CurveID != tls.X25519MLKEM768 {
		return ErrNegotiation
	}

	return nil
}
