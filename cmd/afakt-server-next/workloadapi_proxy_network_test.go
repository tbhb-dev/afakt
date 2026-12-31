// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/shortfolder/shortfoldertest"
	"go.tbhb.dev/afakt/internal/platform/temporalserver"
)

// outsideTemporal starts a Temporal that outlives each restart, and returns the flags of a server that uses it. The
// built-in one takes a second to stop.
func outsideTemporal(t *testing.T) []string {
	t.Helper()

	outside, err := temporalserver.Start(
		context.Background(), "test", shortfoldertest.Data(t), slog.New(slog.DiscardHandler),
	)
	if err != nil || outside == nil {
		t.Fatal(err)

		return nil // For the nil analyzer.
	}

	t.Cleanup(func() {
		err := outside.Stop()
		if err != nil {
			t.Error(err)
		}
	})

	return []string{
		"--temporal-address=" + outside.GetFrontendHostPort(),
		"--temporal-namespace=" + outside.GetDefaultNamespace(),
	}
}

// testNetwork is what lies between a proxy and the server. The proxy's side keeps one address while the server starts
// again at another, and a cut ends each connection, as a server that dies does.
type testNetwork struct {
	listener net.Listener

	mutex  sync.Mutex
	server string
	open   []net.Conn
}

func newTestNetwork(t *testing.T, server string) *testNetwork {
	t.Helper()

	made := &testNetwork{listener: nil, mutex: sync.Mutex{}, server: server, open: nil}

	listener, err := new(net.ListenConfig).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil || listener == nil {
		t.Fatal(err)

		return made // For the nil analyzer.
	}

	made.listener = listener

	go made.serve()

	t.Cleanup(func() {
		_ = listener.Close()

		made.cut("")
	})

	return made
}

func (n *testNetwork) address() string { return n.listener.Addr().String() }

func (n *testNetwork) serve() {
	for {
		from, err := n.listener.Accept()
		if err != nil {
			return
		}

		n.pass(from)
	}
}

// pass joins one connection to the server, or closes it if there's none.
func (n *testNetwork) pass(from net.Conn) {
	n.mutex.Lock()
	defer n.mutex.Unlock()

	onward, err := new(net.Dialer).DialContext(context.Background(), "tcp", n.server)
	if err != nil {
		_ = from.Close()

		return
	}

	n.open = append(n.open, from, onward)

	copyAll := func(to, source net.Conn) {
		_, _ = io.Copy(to, source)
		_ = to.Close()
	}
	go copyAll(onward, from)
	go copyAll(from, onward)
}

// cut ends each connection, and leads each new one to the server at this address. Empty is no server.
func (n *testNetwork) cut(server string) {
	n.mutex.Lock()
	defer n.mutex.Unlock()

	for _, conn := range n.open {
		_ = conn.Close()
	}

	n.open, n.server = nil, strings.TrimPrefix(server, "https://")
}
