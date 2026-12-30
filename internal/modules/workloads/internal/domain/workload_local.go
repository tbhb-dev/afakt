// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"net/netip"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// MinFreeSpace is how many bytes the disk for workloads needs before one starts.
// A worker will use the same limit: docs/src/requirements/space-for-the-computer.yaml.
const MinFreeSpace = 10 << 30

// ParsePrivateTarget parses a plain private IPv4 address (RFC 1918) and a
// nonzero port.
func ParsePrivateTarget(text string) (netip.AddrPort, error) {
	target, err := netip.ParseAddrPort(text)
	if err != nil || !target.Addr().Is4() || !target.Addr().IsPrivate() || target.Port() == 0 {
		return netip.AddrPort{}, workloads.ErrPrivateTarget
	}

	return target, nil
}
