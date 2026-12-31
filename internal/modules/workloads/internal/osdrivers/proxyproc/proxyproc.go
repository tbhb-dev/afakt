// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package proxyproc sets up the private connections and process limits of the workload proxy.
//
// The supervisor makes [Links] from the guest's accepted connection, starts the proxy with them, and puts what
// [Links.Describe] returns into the handover. The proxy gets its two connections back from package proxyinherit.
package proxyproc

// MemoryLimit is the most memory that the proxy may take where [LimitMemory] can limit it, which is Windows.
const MemoryLimit = 256 << 20
