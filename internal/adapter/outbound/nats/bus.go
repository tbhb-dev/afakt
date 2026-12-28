// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
)

var errNotReady = errors.New("embedded NATS server did not become ready")

// Bus owns an embedded NATS server and its in-process connection.
type Bus struct {
	srv  *server.Server
	conn *nats.Conn
}

// Start runs an embedded broker without opening a TCP listener.
func Start() (Bus, error) {
	const timeout = 10 * time.Second

	var opts server.Options

	opts.DontListen = true
	opts.NoSigs = true

	srv, err := server.NewServer(&opts)
	if err != nil {
		return Bus{}, fmt.Errorf("create NATS server: %w", err)
	}

	go srv.Start()

	if !srv.ReadyForConnections(timeout) {
		srv.Shutdown()

		return Bus{}, errNotReady
	}

	conn, err := nats.Connect(nats.DefaultURL, nats.InProcessServer(srv))
	if err != nil {
		srv.Shutdown()

		return Bus{}, fmt.Errorf("connect to embedded NATS: %w", err)
	}

	return Bus{srv: srv, conn: conn}, nil
}

// Stop closes the connection and shuts down the broker.
func (b Bus) Stop() {
	b.conn.Close()

	if b.srv != nil {
		b.srv.Shutdown()
	}
}

// Connect uses the embedded broker when no external URL is supplied.
func Connect(address, credsFile string) (Bus, error) {
	return connect(address, credsFile)
}

// connect is Connect with more options, which a test uses to shorten the waits.
func connect(address, credsFile string, more ...nats.Option) (Bus, error) {
	if address == "" {
		return Start()
	}

	// By default, the client gives up for good after about two minutes, or when NATS
	// refuses the credentials twice. The server has to use NATS again once it can.
	opts := []nats.Option{nats.MaxReconnects(-1), nats.IgnoreAuthErrorAbort()}
	if credsFile != "" {
		opts = append(opts, nats.UserCredentials(credsFile))
	}

	conn, err := nats.Connect(address, append(opts, more...)...)
	if err != nil {
		return Bus{}, errConnect
	}

	return Bus{srv: nil, conn: conn}, nil
}

var errConnect = errors.New("cannot connect to NATS, check URL and AFAKT_NATS_CREDENTIALS_FILE")

// Connected requires a broker round trip.
func (b Bus) Connected(ctx context.Context) bool { return b.conn.FlushWithContext(ctx) == nil }
