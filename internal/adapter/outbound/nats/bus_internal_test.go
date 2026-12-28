// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"testing"
	"time"

	"github.com/nats-io/nats-server/v2/server"
)

// The client's own limit takes two minutes to reach, so this reads the option.
func TestConnectKeepsTrying(t *testing.T) {
	t.Parallel()

	var opts server.Options

	opts.Host, opts.Port, opts.NoSigs = "127.0.0.1", server.RANDOM_PORT, true

	srv, err := server.NewServer(&opts)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(srv.Shutdown)

	go srv.Start()

	if !srv.ReadyForConnections(10 * time.Second) {
		t.Fatal(errNotReady)
	}

	bus, err := Connect(srv.ClientURL(), "")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(bus.Stop)

	if limit := bus.conn.Opts.MaxReconnect; limit >= 0 {
		t.Fatalf("the connection gives up after %d tries", limit)
	}
}
