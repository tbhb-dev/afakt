// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package network

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
)

var errNetwork = errors.New("no valid IP network")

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

// CheckAddress returns nil if a workload may connect to destination, and otherwise
// an error that wraps [ErrDenied], as a [*DeniedError].
//
// It also refuses the networks that own returns: those that the host is in, so that
// its neighbors are out of reach even with public addresses. It calls own each time
// that no other rule refuses the address, and refuses the address if own fails.
//
// Targets in allowed take effect only for private IPv4 addresses (RFC 1918)
// with a nonzero port, and never for the host's own addresses.
func CheckAddress(
	destination netip.AddrPort,
	own func() ([]netip.Prefix, error),
	allowed []netip.AddrPort,
) error {
	addr := destination.Addr()
	if !addr.IsValid() || addr.Zone() != "" {
		return &DeniedError{
			Kind:   "invalid address",
			Reason: fmt.Errorf("%w: %s is invalid or has a zone", ErrDenied, addr),
		}
	}

	target := normalize(addr)
	if target.Is6() && !globalUnicast.Contains(target) {
		return &DeniedError{
			Kind:   kindOf(target),
			Reason: fmt.Errorf("%w: %s is outside %s", ErrDenied, addr, globalUnicast),
		}
	}

	except := isAllowed(target, destination.Port(), allowed)
	if !except {
		for _, prefix := range denied {
			if prefix.Contains(target) {
				return &DeniedError{
					Kind:   kindOf(target),
					Reason: fmt.Errorf("%w: %s is in %s", ErrDenied, addr, prefix),
				}
			}
		}
	}

	return checkOwn(addr, target, own, except)
}

func isAllowed(target netip.Addr, port uint16, allowed []netip.AddrPort) bool {
	if !target.Is4() || !target.IsPrivate() || port == 0 {
		return false
	}

	return slices.Contains(allowed, netip.AddrPortFrom(target, port))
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

func checkOwn(
	addr, target netip.Addr,
	own func() ([]netip.Prefix, error),
	except bool,
) error {
	const unknown = "address that can't be compared with the host's networks"

	networks, err := own()
	if err != nil {
		return &DeniedError{
			Kind: unknown,
			Reason: fmt.Errorf(
				"%w: %s: list the host's networks: %w",
				ErrDenied,
				addr,
				err,
			),
		}
	}

	for _, subnet := range networks {
		bits := subnet.Bits()
		inner := normalize(subnet.Addr())

		if inner.Is4() && subnet.Addr().Is6() {
			bits -= nat64.Bits() // a mapped address has its IPv4 address there too
		}

		prefix := netip.PrefixFrom(inner, bits)
		if !prefix.IsValid() {
			return &DeniedError{
				Kind:   unknown,
				Reason: fmt.Errorf("%w: %s: %w: %s", ErrDenied, addr, errNetwork, subnet),
			}
		}

		if inner == target {
			return &DeniedError{
				Kind:   "the host's own address",
				Reason: fmt.Errorf("%w: %s is the host's own address", ErrDenied, addr),
			}
		}

		if !except && prefix.Contains(target) {
			return &DeniedError{
				Kind: "address in the host's own network",
				Reason: fmt.Errorf(
					"%w: %s is in the host's or the server's %s",
					ErrDenied,
					addr,
					prefix,
				),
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
