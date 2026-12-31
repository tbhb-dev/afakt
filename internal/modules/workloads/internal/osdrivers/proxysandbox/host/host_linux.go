// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks the workload proxy's sandbox of the system that the program is built for.
package host

import (
	"net/netip"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/linux/proxysandbox"
)

// Sandboxed says that the proxy of this system is shut in, and so resolves names with the host's name servers itself.
const Sandboxed = true

// Apply shuts the process in. A link that isn't empty is the server's socket, which it may still connect to. The
// sandbox of Linux sorts no addresses, so the name servers and the host's addresses need no rule.
//
//coverage:ignore Only the built proxy, which tests start as a process of its own, runs it.
func Apply(link string, _ []netip.AddrPort, _ []netip.Prefix) error {
	err := loadRoots()
	if err != nil {
		return err
	}

	return proxysandbox.Apply(link != "")
}

// LinkPath returns the path that the process dials for the server's socket.
func LinkPath(link string) string { return link }

// NameServers returns the name servers that the proxy asks, of those that the host lists. A host that lists none
// means the one on the host itself, as the C library takes it.
func NameServers(listed []netip.Addr) []netip.Addr {
	if len(listed) == 0 {
		return []netip.Addr{netip.AddrFrom4([4]byte{127, 0, 0, 1})}
	}

	return listed
}
