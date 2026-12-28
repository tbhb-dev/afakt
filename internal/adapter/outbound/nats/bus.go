// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
)

var errNotReady = errors.New("embedded NATS server did not become ready")

// Bus owns an embedded NATS server and its in-process connection.
type Bus struct {
	srv  *server.Server
	conn *nats.Conn
	// folder is where the embedded server keeps its streams. Stop removes a temporary one.
	folder    string
	temporary bool
}

// Start runs an embedded broker without opening a TCP listener. It keeps its streams in
// folder, or in a temporary folder of its own if folder is empty.
func Start(folder string) (Bus, error) {
	bus := Bus{srv: nil, conn: nil, folder: folder, temporary: folder == ""}

	if bus.temporary {
		var err error

		bus.folder, err = os.MkdirTemp("", "afakt-nats-*")
		if err != nil {
			return Bus{}, fmt.Errorf("create a folder for NATS: %w", err)
		}
	}

	const timeout = 10 * time.Second

	var opts server.Options

	opts.DontListen = true
	opts.NoSigs = true

	srv, err := server.NewServer(&opts)
	if err != nil {
		bus.shutdown()

		return Bus{}, fmt.Errorf("create NATS server: %w", err)
	}

	bus.srv = srv

	go srv.Start()

	if !srv.ReadyForConnections(timeout) {
		bus.shutdown()

		return Bus{}, errNotReady
	}

	bus.conn, err = nats.Connect(nats.DefaultURL, nats.InProcessServer(srv))
	if err != nil {
		bus.shutdown()

		return Bus{}, fmt.Errorf("connect to embedded NATS: %w", err)
	}

	return bus, nil
}

// Stop closes the connection and shuts down the broker.
func (b Bus) Stop() {
	b.conn.Close()
	b.shutdown()
}

// Connect uses the embedded broker when no external URL is supplied. Only that broker
// uses folder, as Start does.
func Connect(address, credsFile, folder string) (Bus, error) {
	if address == "" {
		return Start(folder)
	}

	var opts []nats.Option
	if credsFile != "" {
		opts = append(opts, nats.UserCredentials(credsFile))
	}

	conn, err := nats.Connect(address, opts...)
	if err != nil {
		return Bus{}, errConnect
	}

	return Bus{srv: nil, conn: conn, folder: "", temporary: false}, nil
}

var errConnect = errors.New("cannot connect to NATS, check URL and AFAKT_NATS_CREDENTIALS_FILE")

// Connected requires a broker round trip.
func (b Bus) Connected(ctx context.Context) bool { return b.conn.FlushWithContext(ctx) == nil }

// shutdown ends the embedded broker, if there's one, and then removes its temporary folder.
func (b Bus) shutdown() {
	if b.srv != nil {
		b.srv.Shutdown()
	}

	if b.temporary {
		_ = os.RemoveAll(b.folder) // What stays is in the system's folder for temporary files.
	}
}
