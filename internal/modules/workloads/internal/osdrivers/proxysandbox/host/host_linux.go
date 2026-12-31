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

// Apply shuts the process in. A link that isn't empty is the server's socket, which it may still connect to.
func Apply(link string) error {
	err := loadRoots()
	if err != nil {
		return err
	}

	return proxysandbox.Apply(link != "")
}

// NameServers returns the name servers that the proxy can ask, of those that the host lists. A host that lists none
// means the one on the host itself, as the C library takes it.
func NameServers(listed []netip.Addr, _ []netip.Prefix) ([]netip.Addr, error) {
	if len(listed) == 0 {
		return []netip.Addr{netip.AddrFrom4([4]byte{127, 0, 0, 1})}, nil
	}

	return listed, nil
}
