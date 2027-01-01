// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks the workload proxy's sandbox of the system that the program is built for.
package host

import "net/netip"

// Apply does nothing on Windows.
func Apply(_ string, _ []netip.AddrPort, _ []netip.Prefix) error { return nil }

// LinkPath returns the path that the process dials for the server's socket.
func LinkPath(link string) string { return link }
