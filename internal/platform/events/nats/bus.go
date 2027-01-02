// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"sync"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
)

var errNotReady = errors.New("embedded NATS server did not become ready")

// Bus owns a connection to NATS, and the embedded server if it started one.
type Bus struct {
	srv  *server.Server
	conn *nats.Conn
	// folder is where the embedded server keeps its streams. Stop removes a temporary one.
	folder    string
	temporary bool
	// streams turns on JetStream of the embedded server, once for all copies of the Bus.
	streams func() error
}

// Start runs an embedded broker without opening a TCP listener. It keeps its streams in
// folder, or in a temporary folder of its own if folder is empty. EnableStreams turns
// them on.
func Start(folder string) (Bus, error) {
	return StartWithLogsTotal(folder, DefaultLogsTotal)
}

// StartWithLogsTotal starts the embedded broker with a logs_total reservation in bytes.
// The log bucket uses the same limit when it is opened.
func StartWithLogsTotal(folder string, logsTotal int64) (Bus, error) {
	if logsTotal <= 0 || logsTotal > math.MaxInt64-nonLogStoreBytes {
		return Bus{}, errLogsTotal
	}

	bus := Bus{srv: nil, conn: nil, folder: folder, temporary: folder == "", streams: nil}

	if bus.temporary {
		var err error

		bus.folder, err = os.MkdirTemp("", "afakt-nats-*")
		if err != nil {
			return Bus{}, fmt.Errorf("create a folder for NATS: %w", err)
		}
	}

	var opts server.Options

	opts.DontListen = true
	opts.NoSigs = true
	opts.SyncAlways = true

	srv, err := server.NewServer(&opts)
	if err != nil {
		bus.shutdown()

		return Bus{}, fmt.Errorf("create NATS server: %w", err)
	}

	kept := bus.folder
	bus.srv = srv
	bus.streams = sync.OnceValue(func() error { return enableJetStream(srv, kept, logsTotal) })

	go srv.Start()

	return bus.connect()
}

var errLogsTotal = errors.New("logs_total is outside the embedded JetStream disk budget range")

// Stop closes the connection and shuts down the broker.
func (b Bus) Stop() {
	b.conn.Close()
	b.shutdown()
}

// Connect uses the embedded broker when no external URL is supplied. Only that broker
// uses folder, as Start does. Only the connection to an external one takes options.
//
// Once connected to an external broker, the client never gives up on it. By itself it
// closes for good after 60 attempts to reconnect, or once the broker has refused its
// credentials twice in the same way.
func Connect(address, credsFile, folder string, options ...nats.Option) (Bus, error) {
	if address == "" {
		return Start(folder)
	}

	if credsFile != "" {
		options = append(options, nats.UserCredentials(credsFile))
	}

	options = append(options, nats.MaxReconnects(-1), nats.IgnoreAuthErrorAbort())

	conn, err := nats.Connect(address, options...)
	if err != nil {
		return Bus{}, errConnect
	}

	return Bus{srv: nil, conn: conn, folder: "", temporary: false, streams: nil}, nil
}

var errConnect = errors.New("cannot connect to NATS, check URL and AFAKT_NATS_CREDENTIALS_FILE")

// Connected requires a broker round trip.
func (b Bus) Connected(ctx context.Context) bool { return b.conn.FlushWithContext(ctx) == nil }

// connect waits for the embedded server and shuts it down if startup fails.
func (b Bus) connect() (Bus, error) {
	const timeout = 10 * time.Second

	if !b.srv.ReadyForConnections(timeout) {
		b.shutdown()

		return Bus{}, errNotReady
	}

	conn, err := nats.Connect(nats.DefaultURL, nats.InProcessServer(b.srv))
	if err != nil {
		b.shutdown()

		return Bus{}, fmt.Errorf("connect to embedded NATS: %w", err)
	}

	b.conn = conn

	return b, nil
}

// shutdown ends the embedded broker, if there's one, and then removes its temporary folder.
func (b Bus) shutdown() {
	if b.srv != nil {
		b.srv.Shutdown()
		// Shutdown returns early if another caller has already started it.
		b.srv.WaitForShutdown()
	}

	if b.temporary {
		_ = os.RemoveAll(b.folder) // What stays is in the system's folder for temporary files.
	}
}
