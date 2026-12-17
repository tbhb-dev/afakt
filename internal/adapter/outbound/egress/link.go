// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package egress

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"time"

	"go.tbhb.dev/afakt/internal/support/muxconn"
)

// Start serves the worker link exclusively on loopback.
func Start(ctx context.Context, log *slog.Logger, stub string) (string, func(), error) {
	cfg, err := muxconn.Credentials()
	if err != nil {
		return "", nil, fmt.Errorf("link credentials: %w", err)
	}

	var lc net.ListenConfig

	raw, err := lc.Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		return "", nil, fmt.Errorf("listen for worker: %w", err)
	}

	ctx, cancel := context.WithCancel(ctx)

	listener := tls.NewListener(raw, cfg)
	go func() {
		err := muxconn.Serve(
			ctx,
			listener,
			func(ctx context.Context, stream net.Conn) { pass(ctx, stream, stub) },
		)
		if !errors.Is(err, net.ErrClosed) {
			log.ErrorContext(ctx, "worker link stopped", "error", err)
		}
	}()

	return listener.Addr().String(), func() { cancel(); _ = listener.Close() }, nil
}

// Suppress TLS alerts so the stub alone speaks TLS to the client.
type peek struct {
	net.Conn

	reader io.Reader
}

func (p peek) Read(b []byte) (int, error) {
	return p.reader.Read(b) //nolint:wrapcheck // Preserve reader EOF.
}

func (p peek) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func pass(ctx context.Context, stream net.Conn, stub string) {
	const maxHello = 65536

	var (
		prefix bytes.Buffer
		name   string
		cfg    tls.Config
	)

	cfg.MinVersion = tls.VersionTLS12
	cfg.GetCertificate = func(info *tls.ClientHelloInfo) (*tls.Certificate, error) {
		name = info.ServerName

		return nil, io.EOF
	}
	probe := peek{Conn: stream, reader: io.TeeReader(io.LimitReader(stream, maxHello), &prefix)}
	// The callback deliberately aborts the handshake after reading the SNI.
	_ = tls.Server(probe, &cfg).HandshakeContext(ctx)

	if name != "pass.test" {
		return
	}

	const timeout = 5 * time.Second

	var dialer net.Dialer

	dialer.Timeout = timeout

	upstream, err := dialer.DialContext(ctx, "tcp", stub)
	if err != nil {
		return
	}
	defer func() { _ = upstream.Close() }()

	const lifetime = 45 * time.Second

	if upstream.SetDeadline(time.Now().Add(lifetime)) != nil {
		return
	}
	go func() {
		_, _ = io.Copy(upstream, io.MultiReader(&prefix, stream))
		if tcp, ok := upstream.(*net.TCPConn); ok {
			_ = tcp.CloseWrite()
		}
	}()

	_, _ = io.Copy(stream, upstream)
}
