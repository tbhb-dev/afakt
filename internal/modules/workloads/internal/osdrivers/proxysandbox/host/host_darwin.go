// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks the workload proxy's sandbox of the system that the program is built for.
package host

import (
	"net/netip"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/macos/proxysandbox"
)

// Apply shuts the process in. A link that isn't empty is the server's socket, which it may still connect to, at the
// path that [LinkPath] returns. It may also still ask the name servers. own holds the host's addresses, each with its
// network.
func Apply(link string, nameServers []netip.AddrPort, own []netip.Prefix) error {
	err := loadRoots()
	if err != nil {
		return err
	}

	return proxysandbox.Apply(link, nameServers, own)
}

// LinkPath returns the path that the process dials for the server's socket.
func LinkPath(link string) string { return proxysandbox.Resolve(link) }
