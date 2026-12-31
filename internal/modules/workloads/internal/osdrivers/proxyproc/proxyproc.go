// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package proxyproc starts the workload proxy, with its private connections and its process limits.
//
// The supervisor makes [Links], starts the proxy with [Start], and puts what [Links.Describe] returns into the
// handover. It then passes each connection of the guest to the proxy: [Export] takes it unread, and [Guests.Pass]
// sends it. The proxy gets its side of both from package proxyinherit.
package proxyproc

import (
	"errors"
	"fmt"
	"net"
	"os"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

var errLinksUsed = errors.New("the links were handed over or closed")

// MemoryLimit is the most memory that the proxy may take where [LimitMemory] can limit it, which is Windows.
const MemoryLimit = 256 << 20

// Proxy is a started proxy.
type Proxy struct {
	Process *os.Process
	wait    func()
}

// Wait waits for the proxy's end, and gives back what its start took. Call it once.
func (p *Proxy) Wait() { p.wait() }

// Socket is a guest's accepted connection on its way to the proxy. The caller closes it.
type Socket struct{ *os.File }

// Export takes over conn, the guest's connection, without reading it. It closes conn, also when it fails.
func Export(conn net.Conn) (*Socket, error) {
	defer func() { _ = conn.Close() }() // The file is a copy.

	file, err := SocketFile(conn)
	if err != nil {
		return nil, fmt.Errorf("export the guest's socket: %w", err)
	}

	return &Socket{File: file}, nil
}

// Guests is the supervisor's end of what the guest's connections go to the proxy over.
type Guests struct{ net.Conn }

// Pass sends socket to the proxy, and returns once the proxy has it. Only then may the caller close its own.
func (g *Guests) Pass(socket *Socket) error { return sockets.Pass(g.Conn, socket.File) }
