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
	"os"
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
