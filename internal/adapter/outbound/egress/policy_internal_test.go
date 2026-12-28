// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package egress

import (
	"errors"
	"net"
	"net/netip"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/network"
)

func TestNilOwnListsInterfaces(t *testing.T) {
	t.Parallel()

	loopback := netip.MustParseAddr("127.0.0.1")

	for name, policy := range map[string]*Policy{"zero value": new(Policy), "NewPolicy(nil)": NewPolicy(nil)} {
		own, err := policy.networks()
		if err != nil || !slices.ContainsFunc(own, func(subnet netip.Prefix) bool {
			return subnet.Addr() == loopback
		}) {
			t.Errorf("%s: networks = %v, %v, want one with %s", name, own, err, loopback)
		}
	}
}

// The built-in list refuses most of the host's addresses by itself. Only an exception for
// a private one shows that Check compares with the interfaces.
func TestNilOwnRefusesHost(t *testing.T) {
	t.Parallel()

	own, err := interfaceNetworks()
	if err != nil {
		t.Fatal(err)
	}

	for _, subnet := range own {
		target := netip.AddrPortFrom(subnet.Addr(), 443)
		private := target.Addr().Is4() && target.Addr().IsPrivate()
		err := NewPolicy(nil, target).Check(target)

		denied, ok := errors.AsType[*network.DeniedError](err)
		if !ok || (private && denied.Kind != "the host's own address") {
			t.Errorf("Check(%s) = %v, want it denied as the host's own address", target, err)
		}
	}
}

func TestParseNetworks(t *testing.T) {
	t.Parallel()

	got, err := parseNetworks([]net.Addr{
		&net.IPNet{IP: net.ParseIP("192.0.2.1"), Mask: net.CIDRMask(24, 32)},
		&net.IPNet{IP: net.ParseIP("2001:db8::1"), Mask: net.CIDRMask(64, 128)},
		&net.IPAddr{IP: net.ParseIP("2001:db8::1"), Zone: ""},
	})
	want := []netip.Prefix{
		netip.MustParsePrefix("192.0.2.1/24"),
		netip.MustParsePrefix("2001:db8::1/64"),
		netip.MustParsePrefix("2001:db8::1/128"),
	}

	if err != nil || !slices.Equal(got, want) {
		t.Errorf("parseNetworks = %v, %v, want %v", got, err, want)
	}
}

func TestParseNetworksUnclear(t *testing.T) {
	t.Parallel()

	for _, entry := range []net.Addr{
		&net.UnixAddr{Name: "socket", Net: "unix"},
		&net.IPAddr{IP: nil, Zone: ""},
		&net.IPNet{IP: net.ParseIP("192.0.2.1"), Mask: net.CIDRMask(64, 128)},
		&net.IPNet{IP: net.ParseIP("192.0.2.1"), Mask: net.IPv4Mask(255, 0, 255, 0)},
	} {
		got, err := parseNetworks([]net.Addr{entry})
		if !errors.Is(err, errNetwork) {
			t.Errorf("parseNetworks(%v) = %v, %v, want errNetwork", entry, got, err)
		}
	}
}
