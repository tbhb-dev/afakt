// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hosttest_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// memory is a listener for connections in memory.
type memory struct {
	conns  chan net.Conn
	closed chan struct{}
	close  func()
}

func (m *memory) Accept() (net.Conn, error) {
	select {
	case conn := <-m.conns:
		return conn, nil
	case <-m.closed:
		return nil, net.ErrClosed
	}
}

func (m *memory) Close() error {
	m.close()

	return nil
}

func (*memory) Addr() net.Addr { return &net.UnixAddr{Name: "memory", Net: "unix"} }

// The guest dials until the host takes it, and then answers a call.
//
//nolint:gocognit // one conversation, from the first dial to the answer
func TestFirstDial(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		host, guest, err := shared.New()
		if err != nil {
			t.Fatal(err)
		}

		closed := make(chan struct{})
		listener := &memory{make(chan net.Conn), closed, sync.OnceFunc(func() { close(closed) })}
		ctx, cancel := context.WithCancel(t.Context())
		served := make(chan error)

		var health guestv1.HealthResult

		answered := make(chan error, 1)
		// No tunnel is opened here, so there's no Dial.
		hostConfig := guestconn.Config{ //nolint:exhaustruct_v5 // no Dial
			Ended: func(error) {},
			Ready: func(control *guestconn.Control) {
				var params guestv1.HealthParams

				answered <- control.Call(ctx, "health", params, &health)
			},
		}

		go func() { served <- guestconn.Serve(ctx, listener, host, hostConfig) }()

		var dials int

		config := hostconn.Config{
			Guest:        guest,
			SequenceFile: filepath.Join(t.TempDir(), "sequence"),
			Dial: func(context.Context) (net.Conn, error) {
				dials++
				if dials == 1 {
					return nil, net.ErrClosed
				}

				near, far := net.Pipe()
				listener.conns <- far

				return near, nil
			},
		}

		session, err := hostconn.Connect(ctx, config)
		if err != nil {
			t.Fatal(err)
		}

		var request guestv1.Request

		message, err := session.Receive()
		if err != nil || json.Unmarshal(message, &request) != nil {
			t.Fatalf("request %s: %v", message, err)
		}

		err = session.Send([]byte(`{"jsonrpc":"2.0","result":{"uptime_ms":2},"id":"` +
			request.Id + `"}`))

		err = errors.Join(err, <-answered, session.Close())
		if err != nil || health.UptimeMs != 2 {
			t.Errorf("health: %d, %v", health.UptimeMs, err)
		}

		data, err := os.ReadFile(config.SequenceFile)
		if err != nil || string(data) != strconv.Itoa(dials) || dials != 2 {
			t.Errorf("session number %q after %d dials: %v", data, dials, err)
		}

		cancel()

		err = <-served
		if err != nil {
			t.Error(err)
		}
	})
}
