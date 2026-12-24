// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package egress

import (
	"errors"
	"net"
	"net/netip"
	"slices"
	"testing"
)

func TestParseAddrs(t *testing.T) {
	t.Parallel()

	got, err := parseAddrs([]net.Addr{
		&net.IPNet{IP: net.ParseIP("192.0.2.1"), Mask: net.CIDRMask(24, 32)},
		&net.IPAddr{IP: net.ParseIP("2001:db8::1"), Zone: ""},
	})
	// net.ParseIP writes an IPv4 address in the mapped form.
	want := []netip.Addr{
		netip.MustParseAddr("::ffff:192.0.2.1"),
		netip.MustParseAddr("2001:db8::1"),
	}

	if err != nil || !slices.Equal(got, want) {
		t.Errorf("parseAddrs = %v, %v, want %v", got, err, want)
	}
}

func TestParseAddrsUnknown(t *testing.T) {
	t.Parallel()

	got, err := parseAddrs([]net.Addr{&net.UnixAddr{Name: "socket", Net: "unix"}})
	if !errors.Is(err, errNoIP) {
		t.Errorf("parseAddrs = %v, %v, want errNoIP", got, err)
	}
}
