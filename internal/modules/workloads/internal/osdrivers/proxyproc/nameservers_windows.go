// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxyproc

import "net/netip"

// NameServers returns none on Windows, where the proxy has no sandbox and asks the system's resolver.
func NameServers() ([]netip.Addr, error) { return nil, nil }
