// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks the workload proxy's sandbox of the system that the program is built for.
package host

import "net/netip"

// Sandboxed is false: Windows has no sandbox for the proxy yet, and its resolver asks the system.
const Sandboxed = false

// Apply does nothing on Windows.
func Apply(_ string) error { return nil }

// NameServers returns the listed name servers as they are.
func NameServers(listed []netip.Addr, _ []netip.Prefix) ([]netip.Addr, error) { return listed, nil }
