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

	"go.tbhb.dev/afakt/internal/domain/port"
)

var errNotReady = errors.New("embedded NATS server did not become ready")

var _ port.EventBus = (*Bus)(nil)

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

// Publish queues a message for delivery to the subject.
func (b Bus) Publish(subject string, data []byte) error {
	err := b.conn.Publish(subject, data)
	if err != nil {
		return fmt.Errorf("publish to %s: %w", subject, err)
	}

	return nil
}

// Subscribe delivers matching messages to receive until the bus stops.
func (b Bus) Subscribe(subject string, receive func([]byte)) error {
	_, err := b.conn.Subscribe(subject, func(msg *nats.Msg) { receive(msg.Data) })
	if err != nil {
		return fmt.Errorf("subscribe to %s: %w", subject, err)
	}

	return nil
}

// Connect uses the embedded broker when no external URL is supplied.
func Connect(address, credsFile string) (Bus, error) {
	if address == "" {
		return Start()
	}

	var opts []nats.Option
	if credsFile != "" {
		opts = append(opts, nats.UserCredentials(credsFile))
	}

	conn, err := nats.Connect(address, opts...)
	if err != nil {
		return Bus{}, errConnect
	}

	return Bus{srv: nil, conn: conn}, nil
}

var errConnect = errors.New("cannot connect to NATS, check URL and AFAKT_NATS_CREDENTIALS_FILE")

// Connected requires a broker round trip.
func (b Bus) Connected(ctx context.Context) bool { return b.conn.FlushWithContext(ctx) == nil }
