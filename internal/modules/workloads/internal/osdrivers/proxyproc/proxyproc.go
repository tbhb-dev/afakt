// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package proxyproc sets up the private connections and process limits of the workload proxy.
//
// The supervisor makes [Links], starts the proxy with them, and puts what [Links.Describe] returns into the handover.
// It then passes each connection of the guest to the proxy: [Export] takes it unread, and [Guests.Pass] sends it.
// The proxy gets its side of both from package proxyinherit.
package proxyproc

import "errors"

var errLinksUsed = errors.New("the links were handed over or closed")

// MemoryLimit is the most memory that the proxy may take where [LimitMemory] can limit it, which is Windows.
const MemoryLimit = 256 << 20
