// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package muxconn

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/hashicorp/yamux"
)

var errInvalidCA = errors.New("invalid link CA")

// Credentials loads the local identity and dedicated link trust roots.
func Credentials() (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(os.Getenv("AFAKT_LINK_CERT"), os.Getenv("AFAKT_LINK_KEY"))
	if err != nil {
		return nil, fmt.Errorf("link identity: %w", err)
	}

	//nolint:gosec // Operator-selected trust file.
	pem, err := os.ReadFile(os.Getenv("AFAKT_LINK_CA"))
	if err != nil {
		return nil, fmt.Errorf("link CA: %w", err)
	}

	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, errInvalidCA
	}

	var cfg tls.Config

	cfg.MinVersion = tls.VersionTLS13
	cfg.Certificates = []tls.Certificate{cert}
	cfg.RootCAs = roots
	cfg.ClientCAs = roots
	cfg.ClientAuth = tls.RequireAndVerifyClientCert

	return &cfg, nil
}

// Dial authenticates the server before opening the worker session.
func Dial(ctx context.Context, address string) (*yamux.Session, error) {
	cfg, err := Credentials()
	if err != nil {
		return nil, err
	}

	var dialer tls.Dialer

	dialer.Config = cfg

	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("dial link: %w", err)
	}

	session, err := yamux.Client(conn, nil)
	if err != nil {
		_ = conn.Close()

		return nil, fmt.Errorf("worker session: %w", err)
	}

	return session, nil
}

// Serve accepts authenticated workers until the listener closes.
func Serve(
	ctx context.Context,
	listener net.Listener,
	handle func(context.Context, net.Conn),
) error {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return fmt.Errorf("accept worker: %w", err)
		}

		go serveWorker(ctx, conn, handle)
	}
}

func serveWorker(ctx context.Context, conn net.Conn, handle func(context.Context, net.Conn)) {
	defer func() { _ = conn.Close() }()

	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	session, err := yamux.Server(conn, nil)
	if err != nil {
		return
	}
	defer func() { _ = session.Close() }()

	for {
		stream, err := session.Accept()
		if err != nil {
			return
		}

		go func() {
			defer func() { _ = stream.Close() }()

			const timeout = 45 * time.Second
			if stream.SetDeadline(time.Now().Add(timeout)) == nil {
				handle(ctx, stream)
			}
		}()
	}
}
