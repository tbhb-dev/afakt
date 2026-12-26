// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package egress

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
)

// ErrDenied reports that a workload may not connect to an address.
var ErrDenied = errors.New("egress destination denied")

var errNetwork = errors.New("no valid IP network")

// DeniedError is the ErrDenied for an address.
type DeniedError struct {
	// Kind says in a fixed text what the address is, such as "private address".
	Kind string

	err error // Has the address and the rule.
}

func (e *DeniedError) Error() string { return e.err.Error() }

// Unwrap returns an error that wraps ErrDenied.
func (e *DeniedError) Unwrap() error { return e.err }

//nolint:gochecknoglobals // netip has no constants
var (
	// An address in nat64 stands for the IPv4 address in its last 32 bits (RFC 6052).
	nat64 = netip.MustParsePrefix("64:ff9b::/96")
	// IPv6 has public addresses in globalUnicast only.
	globalUnicast = netip.MustParsePrefix("2000::/3")
	// Providers with one address for many customers use shared, and so do some VPNs (RFC 6598).
	shared = netip.MustParsePrefix("100.64.0.0/10")
	// denied holds multicast, a metadata service, and the ranges of the IANA special-purpose
	// address registries. Their IPv6 ranges outside globalUnicast need no line here.
	denied = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),
		netip.MustParsePrefix("10.0.0.0/8"),
		shared,
		netip.MustParsePrefix("127.0.0.0/8"),
		netip.MustParsePrefix("169.254.0.0/16"),
		netip.MustParsePrefix("172.16.0.0/12"),
		netip.MustParsePrefix("192.0.0.0/24"),
		netip.MustParsePrefix("192.0.2.0/24"),
		netip.MustParsePrefix("192.31.196.0/24"),
		netip.MustParsePrefix("192.52.193.0/24"),
		netip.MustParsePrefix("192.88.99.0/24"),
		netip.MustParsePrefix("192.168.0.0/16"),
		netip.MustParsePrefix("192.175.48.0/24"),
		netip.MustParsePrefix("198.18.0.0/15"),
		netip.MustParsePrefix("198.51.100.0/24"),
		netip.MustParsePrefix("203.0.113.0/24"),
		netip.MustParsePrefix("224.0.0.0/4"),
		netip.MustParsePrefix("240.0.0.0/4"),
		netip.MustParsePrefix("168.63.129.16/32"), // Azure's metadata service
		netip.MustParsePrefix("2001::/23"),
		netip.MustParsePrefix("2001:db8::/32"),
		netip.MustParsePrefix("2002::/16"),
		netip.MustParsePrefix("2620:4f:8000::/48"),
		netip.MustParsePrefix("3fff::/20"),
	}
)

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

// Check returns nil if a workload may connect to destination, and otherwise an
// error that wraps ErrDenied, as a [*DeniedError].
func (p *Policy) Check(destination netip.AddrPort) error {
	addr := destination.Addr()
	if !addr.IsValid() || addr.Zone() != "" {
		return &DeniedError{
			"invalid address", fmt.Errorf("%w: %s is invalid or has a zone", ErrDenied, addr),
		}
	}

	target := normalize(addr)
	if target.Is6() && !globalUnicast.Contains(target) {
		return &DeniedError{
			kindOf(target), fmt.Errorf("%w: %s is outside %s", ErrDenied, addr, globalUnicast),
		}
	}

	except := p.isAllowed(target, destination.Port())
	if !except {
		for _, prefix := range denied {
			if prefix.Contains(target) {
				return &DeniedError{
					kindOf(target), fmt.Errorf("%w: %s is in %s", ErrDenied, addr, prefix),
				}
			}
		}
	}

	return p.checkOwn(addr, target, except)
}

func (p *Policy) isAllowed(target netip.Addr, port uint16) bool {
	if !target.Is4() || !target.IsPrivate() || port == 0 {
		return false
	}

	return slices.Contains(p.allowed, netip.AddrPortFrom(target, port))
}

// kindOf names what a denied address is for.
func kindOf(addr netip.Addr) string {
	switch {
	case addr.IsUnspecified():
		return "unspecified address"
	case addr.IsLoopback():
		return "loopback address"
	case addr.IsPrivate():
		return "private address"
	case addr.IsLinkLocalUnicast():
		return "link-local address"
	case addr.IsMulticast():
		return "multicast address"
	case shared.Contains(addr):
		return "shared address"
	default:
		return "special-purpose address"
	}
}

func (p *Policy) checkOwn(addr, target netip.Addr, except bool) error {
	const unknown = "address that can't be compared with the host's networks"

	own := p.own
	if own == nil {
		own = interfaceNetworks
	}

	networks, err := own()
	if err != nil {
		return &DeniedError{
			unknown, fmt.Errorf("%w: %s: list the host's networks: %w", ErrDenied, addr, err),
		}
	}

	for _, network := range networks {
		bits := network.Bits()
		inner := normalize(network.Addr())

		if inner.Is4() && network.Addr().Is6() {
			bits -= nat64.Bits() // a mapped address has its IPv4 address there too
		}

		prefix := netip.PrefixFrom(inner, bits)
		if !prefix.IsValid() {
			return &DeniedError{
				unknown, fmt.Errorf("%w: %s: %w: %s", ErrDenied, addr, errNetwork, network),
			}
		}

		if inner == target {
			return &DeniedError{
				"the host's own address",
				fmt.Errorf("%w: %s is the host's own address", ErrDenied, addr),
			}
		}

		if !except && prefix.Contains(target) {
			return &DeniedError{
				"address in the host's own network",
				fmt.Errorf("%w: %s is in the host's or the server's %s", ErrDenied, addr, prefix),
			}
		}
	}

	return nil
}

// normalize returns the address that the rules compare: the IPv4 address inside
// a mapped or a NAT64 address, and addr without its zone otherwise.
func normalize(addr netip.Addr) netip.Addr {
	addr = addr.Unmap().WithZone("")
	if nat64.Contains(addr) {
		bytes := addr.As16()

		return netip.AddrFrom4([4]byte(bytes[12:]))
	}

	return addr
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
		var network netip.Prefix

		switch typed := entry.(type) {
		case *net.IPNet:
			addr, _ := netip.AddrFromSlice(typed.IP)
			addr = addr.Unmap()

			ones, size := typed.Mask.Size()
			if size == addr.BitLen() {
				network = netip.PrefixFrom(addr, ones)
			}
		case *net.IPAddr: // Windows lists anycast addresses this way.
			addr, _ := netip.AddrFromSlice(typed.IP)
			addr = addr.Unmap()
			network = netip.PrefixFrom(addr, addr.BitLen())
		}

		if !network.IsValid() {
			return nil, fmt.Errorf("%w: %v", errNetwork, entry)
		}

		parsed = append(parsed, network)
	}

	return parsed, nil
}
