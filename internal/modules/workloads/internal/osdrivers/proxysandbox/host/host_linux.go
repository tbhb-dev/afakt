// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks the workload proxy's sandbox of the system that the program is built for.
package host

import (
	"net/netip"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/linux/proxysandbox"
)

// Apply shuts the process in. A link that isn't empty is the server's socket, which it may still connect to. The
// sandbox of Linux sorts no addresses, so the name servers and the host's addresses need no rule.
func Apply(link string, _ []netip.AddrPort, _ []netip.Prefix) error {
	err := loadRoots()
	if err != nil {
		return err
	}

	return proxysandbox.Apply(link != "")
}

// LinkPath returns the path that the process dials for the server's socket.
func LinkPath(link string) string { return link }
