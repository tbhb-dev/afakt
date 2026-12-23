// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hosttest_test

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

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

// The real host has no control stream yet: it takes each hello, and then ends
// the session.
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

		// No tunnel is opened here, so there's no Dial.
		hostConfig := guestconn.Config{Ended: func(error) {}} //nolint:exhaustruct_v5 // no Dial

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

		// Between two attempts, so that the error is a whole attempt's.
		limited, stop := context.WithTimeout(ctx, 1050*time.Millisecond)
		defer stop()

		_, err = hostconn.Connect(limited, config)
		// The host answered hello, or the error would name it.
		if !errors.Is(err, context.DeadlineExceeded) ||
			!strings.Contains(err.Error(), "control stream") {
			t.Errorf("Connect: %v", err)
		}

		data, err := os.ReadFile(config.SequenceFile)
		if err != nil || string(data) != strconv.Itoa(dials) || dials < 3 {
			t.Errorf("session number %q after %d dials: %v", data, dials, err)
		}

		cancel()

		err = <-served
		if err != nil {
			t.Error(err)
		}
	})
}
