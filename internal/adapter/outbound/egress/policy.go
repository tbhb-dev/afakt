// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package egress

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"

	"go.tbhb.dev/afakt/internal/domain/network"
)

var errNetwork = errors.New("no valid IP network")

// Policy refuses the addresses that a workload may not connect to, except the
// private IPv4 targets given to NewPolicy. Its zero value has no exceptions.
type Policy struct {
	own     func() ([]netip.Prefix, error)
	allowed []netip.AddrPort
}

// NewPolicy returns a Policy that also refuses the networks that own returns:
// those that the host is in, so that its neighbors are out of reach even with
// public addresses, and the addresses of the afakt server. Each check calls own,
// so a change applies at once. A nil own means the networks of the host's
// interfaces. A caller's own replaces those, so it has to include them.
// Targets in allowed take effect only for private IPv4 addresses (RFC 1918)
// with a nonzero port, and never for the host's own addresses.
func NewPolicy(own func() ([]netip.Prefix, error), allowed ...netip.AddrPort) *Policy {
	return &Policy{own: own, allowed: slices.Clone(allowed)}
}

// Check returns nil if a workload may connect to destination, and otherwise the
// error of [network.CheckAddress].
func (p *Policy) Check(destination netip.AddrPort) error {
	own, err := p.networks()

	return network.CheckAddress(destination, own, err, p.allowed)
}

func (p *Policy) networks() ([]netip.Prefix, error) {
	if p.own == nil {
		return interfaceNetworks()
	}

	return p.own()
}

func interfaceNetworks() ([]netip.Prefix, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, fmt.Errorf("list the network interfaces: %w", err)
	}

	return parseNetworks(addrs)
}

func parseNetworks(addrs []net.Addr) ([]netip.Prefix, error) {
	parsed := make([]netip.Prefix, 0, len(addrs))
	for _, entry := range addrs {
		var subnet netip.Prefix

		switch typed := entry.(type) {
		case *net.IPNet:
			addr, _ := netip.AddrFromSlice(typed.IP)
			addr = addr.Unmap()

			ones, size := typed.Mask.Size()
			if size == addr.BitLen() {
				subnet = netip.PrefixFrom(addr, ones)
			}
		case *net.IPAddr: // Windows lists anycast addresses this way.
			addr, _ := netip.AddrFromSlice(typed.IP)
			addr = addr.Unmap()
			subnet = netip.PrefixFrom(addr, addr.BitLen())
		}

		if !subnet.IsValid() {
			return nil, fmt.Errorf("%w: %v", errNetwork, entry)
		}

		parsed = append(parsed, subnet)
	}

	return parsed, nil
}
