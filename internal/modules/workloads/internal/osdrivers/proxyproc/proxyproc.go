// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package proxyproc starts the workload proxy, with its private connections and its process limits.
//
// The supervisor makes [Links], starts the proxy with [Start], and puts what [Links.Describe] returns into the
// handover. The proxy gets its two connections back from package proxyinherit. Over the first, sockets.Pass then
// sends each connection of the guest, which [GuestFile] takes from the listener.
package proxyproc

import (
	"io"
	"os"
)

// MemoryLimit is the most memory that the proxy may take where [LimitMemory] can limit it, which is Windows.
const MemoryLimit = 256 << 20

// Command is one start of the proxy. The proxy gets an empty environment, or one with only what its system needs,
// so it inherits no credential of the server or of a harness.
type Command struct {
	// Path is the proxy's program.
	Path string
	// Instance names the boot that the proxy is for. Its sandbox on Windows is named after it.
	Instance string
	// Links are the proxy's two connections.
	Links *Links
	// Input is the proxy's standard input.
	Input *os.File
	// Log gets what the proxy writes to standard error. Nil drops it.
	Log io.Writer
}

// Proxy is a started proxy.
type Proxy struct {
	Process *os.Process
	wait    func()
}

// Wait waits for the proxy's end, and gives back what its start took. Call it once.
func (p *Proxy) Wait() { p.wait() }
