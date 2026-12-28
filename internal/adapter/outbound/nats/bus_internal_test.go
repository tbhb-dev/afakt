// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
)

// broker runs a NATS server on port that wants password, if that isn't empty.
func broker(t *testing.T, port int, password string) *server.Server {
	t.Helper()

	var opts server.Options

	opts.Host, opts.Port, opts.NoSigs = "127.0.0.1", port, true

	if password != "" {
		opts.Username, opts.Password = "afakt", password
	}

	srv, err := server.NewServer(&opts)
	if err != nil {
		t.Fatal(err)
	}

	go srv.Start()

	t.Cleanup(srv.Shutdown)

	if !srv.ReadyForConnections(10 * time.Second) {
		t.Fatal("NATS didn't become ready")
	}

	return srv
}

// Neither an outage that outlasts the client's default of 60 attempts, nor a broker that
// refuses the credentials for a while, ends the connection for good. The updater of the
// Docker deployment waits for such a server, so it has to connect again by itself.
func TestConnectsAgain(t *testing.T) {
	t.Parallel()

	for name, meanwhile := range map[string]string{"long outage": "", "refused": "other"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			const wait, password = 5 * time.Millisecond, "secret"

			srv := broker(t, server.RANDOM_PORT, password)
			address, ok := srv.Addr().(*net.TCPAddr)

			if !ok {
				t.Fatal("no TCP address")
			}

			bus, err := connect(srv.ClientURL(), "", nats.UserInfo("afakt", password),
				nats.ReconnectWait(wait), nats.ReconnectJitter(0, 0))
			if err != nil {
				t.Fatal(err)
			}

			t.Cleanup(bus.Stop)
			srv.Shutdown()

			if meanwhile != "" {
				srv = broker(t, address.Port, meanwhile)
			}

			time.Sleep(200 * wait) // Time for far more than 60 attempts.
			srv.Shutdown()
			broker(t, address.Port, password)

			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()

			for !bus.Connected(ctx) {
				if ctx.Err() != nil || bus.conn.IsClosed() {
					t.Fatal("never connected again")
				}

				time.Sleep(wait)
			}
		})
	}
}

// The updater reads this message in the log of a server that gave up at its start.
func TestConnectNamesNATS(t *testing.T) {
	t.Parallel()

	_, err := Connect("nats://127.0.0.1:1", "")
	if err == nil || !strings.Contains(err.Error(), "cannot connect to NATS") {
		t.Fatalf("Connect() = %v", err)
	}
}
