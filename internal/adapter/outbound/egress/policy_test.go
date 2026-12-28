// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package egress_test

import (
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/egress"
	"go.tbhb.dev/afakt/internal/domain/network"
)

// Safety property: Check never allows an address that a rule refuses, in
// whatever form it's written.

const (
	publicV4 = "93.184.216.34"
	publicV6 = "2606:2800:220:1::1"
)

var errList = errors.New("no interfaces")

func fixed(networks ...string) func() ([]netip.Prefix, error) {
	return func() ([]netip.Prefix, error) {
		own := make([]netip.Prefix, 0, len(networks))
		for _, subnet := range networks {
			own = append(own, netip.MustParsePrefix(subnet))
		}

		return own, nil
	}
}

const testPort = 443

func allow(t *testing.T, policy *egress.Policy, addrs ...string) {
	t.Helper()

	for _, a := range addrs {
		err := policy.Check(netip.AddrPortFrom(netip.MustParseAddr(a), testPort))
		if err != nil {
			t.Errorf("Check(%s:%d) = %v, want nil", a, testPort, err)
		}
	}
}

func deny(t *testing.T, policy *egress.Policy, addrs ...string) {
	t.Helper()

	forms := []string{"", "::ffff:", "64:ff9b::", "64:ff9b:1::", "::", "::ffff:0:"}

	for _, addr := range addrs {
		parsed := netip.MustParseAddr(addr)
		check := []string{addr}

		if parsed.Is4() {
			check = make([]string, len(forms))
			for i, prefix := range forms {
				check[i] = prefix + addr
			}
		}

		for _, form := range check {
			err := policy.Check(netip.AddrPortFrom(netip.MustParseAddr(form), testPort))
			if !errors.Is(err, network.ErrDenied) {
				t.Errorf("Check(%s:%d) = %v, want ErrDenied", form, testPort, err)
			}
		}
	}
}

func TestRanges(t *testing.T) {
	t.Parallel()

	// Each range has its first and last address, and the neighbors outside it
	// that are allowed. A "+" stands for five groups of ones.
	ranges := []struct{ name, edges, neighbors string }{
		{"0.0.0.0/8", "0.0.0.0 0.255.255.255", "1.0.0.0"},
		{"10.0.0.0/8", "10.0.0.0 10.255.255.255", "9.255.255.255 11.0.0.0"},
		{"100.64.0.0/10", "100.64.0.0 100.127.255.255", "100.63.255.255 100.128.0.0"},
		{"127.0.0.0/8", "127.0.0.0 127.255.255.255", "126.255.255.255 128.0.0.0"},
		{"169.254.0.0/16", "169.254.0.0 169.254.255.255", "169.253.255.255 169.255.0.0"},
		{"172.16.0.0/12", "172.16.0.0 172.31.255.255", "172.15.255.255 172.32.0.0"},
		{"192.0.0.0/24", "192.0.0.0 192.0.0.255", "191.255.255.255 192.0.1.0"},
		{"192.0.2.0/24", "192.0.2.0 192.0.2.255", "192.0.1.255 192.0.3.0"},
		{"192.31.196.0/24", "192.31.196.0 192.31.196.255", "192.31.195.255 192.31.197.0"},
		{"192.52.193.0/24", "192.52.193.0 192.52.193.255", "192.52.192.255 192.52.194.0"},
		{"192.88.99.0/24", "192.88.99.0 192.88.99.255", "192.88.98.255 192.88.100.0"},
		{"192.168.0.0/16", "192.168.0.0 192.168.255.255", "192.167.255.255 192.169.0.0"},
		{"192.175.48.0/24", "192.175.48.0 192.175.48.255", "192.175.47.255 192.175.49.0"},
		{"198.18.0.0/15", "198.18.0.0 198.19.255.255", "198.17.255.255 198.20.0.0"},
		{"198.51.100.0/24", "198.51.100.0 198.51.100.255", "198.51.99.255 198.51.101.0"},
		{"203.0.113.0/24", "203.0.113.0 203.0.113.255", "203.0.112.255 203.0.114.0"},
		{"224.0.0.0/4", "224.0.0.0 239.255.255.255", "223.255.255.255"},
		{"240.0.0.0/4", "240.0.0.0 255.255.255.255", ""},
		{"168.63.129.16/32", "168.63.129.16 168.63.129.16", "168.63.129.15 168.63.129.17"},
		{"below 2000::/3", ":: 1fff:ffff:ffff+", "2000::"},
		{"above 2000::/3", "4000:: ffff:ffff:ffff+", ""},
		{"2001::/23", "2001:: 2001:1ff:ffff+", "2000:ffff:ffff+ 2001:200::"},
		{"2001:db8::/32", "2001:db8:: 2001:db8:ffff+", "2001:db7:ffff+ 2001:db9::"},
		{"2002::/16", "2002:: 2002:ffff:ffff+", "2001:ffff:ffff+ 2003::"},
		{"2620:4f:8000::/48", "2620:4f:8000:: 2620:4f:8000+", "2620:4f:7fff+ 2620:4f:8001::"},
		{"3fff::/20", "3fff:: 3fff:fff:ffff+", "3ffe:ffff:ffff+ 3fff:1000::"},
	}
	addrs := func(list string) []string {
		return strings.Fields(strings.ReplaceAll(list, "+", ":ffff:ffff:ffff:ffff:ffff"))
	}
	policy := egress.NewPolicy(fixed())

	for _, r := range ranges {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			deny(t, policy, addrs(r.edges)...)
			allow(t, policy, addrs(r.neighbors)...)
		})
	}
}

// The kind is a fixed text, so it never has the address.
func TestKinds(t *testing.T) {
	t.Parallel()

	const unknown = "address that can't be compared with the host's networks"

	broken := func() ([]netip.Prefix, error) { return nil, errList }

	for _, test := range []struct {
		own         func() ([]netip.Prefix, error)
		addrs, kind string
	}{
		{fixed(), "0.0.0.0 ::", "unspecified address"},
		{fixed(), "127.0.0.1 ::1 ::ffff:127.0.0.1", "loopback address"},
		{fixed(), "10.0.0.1 172.16.0.1 192.168.0.1 fd00::1 64:ff9b::10.0.0.1", "private address"},
		{fixed(), "169.254.169.254 fe80::1", "link-local address"},
		{fixed(), "224.0.0.1 ff02::1", "multicast address"},
		{fixed(), "100.64.0.1", "shared address"},
		{fixed(), "0.0.0.1 198.18.0.1 255.255.255.255 2001:db8::1", "special-purpose address"},
		{fixed(), "fe80::1%eth0", "invalid address"},
		{fixed(publicV4 + "/24"), publicV4, "the host's own address"},
		{fixed(publicV4 + "/24"), "93.184.216.35", "address in the host's own network"},
		{broken, publicV4, unknown},
		{func() ([]netip.Prefix, error) { return make([]netip.Prefix, 1), nil }, publicV4, unknown},
	} {
		for addr := range strings.FieldsSeq(test.addrs) {
			err := egress.NewPolicy(test.own).Check(
				netip.AddrPortFrom(netip.MustParseAddr(addr), testPort),
			)

			denied, ok := errors.AsType[*network.DeniedError](err)
			if !ok || denied.Kind != test.kind {
				t.Errorf("Check(%s) = %v, want the kind %q", addr, err, test.kind)
			}
		}
	}
}

func TestInnerAddresses(t *testing.T) {
	t.Parallel()

	const host = "1.2.3.4"

	policy := egress.NewPolicy(fixed(host + "/32"))

	allow(t, policy, publicV4, "::ffff:"+publicV4, "64:ff9b::"+publicV4)
	deny(t, policy, "10.0.0.1", "::ffff:10.0.0.1", "64:ff9b::10.0.0.1")
	deny(t, policy, host, "::ffff:"+host, "64:ff9b::"+host)
	// The edges of the NAT64 prefix, and the prefixes that never follow the
	// inner address: local NAT64, IPv4-compatible, and IPv4-translated.
	deny(t, policy, "64:ff9b::", "64:ff9b::ffff:ffff", "64:ff9a:ffff:ffff:ffff:ffff:"+publicV4,
		"64:ff9b::1:0:0", "64:ff9b:1::"+publicV4, "::"+publicV4, "::ffff:0:"+publicV4)
}

func TestInvalidAndZoned(t *testing.T) {
	t.Parallel()

	policy := egress.NewPolicy(fixed())

	err := policy.Check(netip.AddrPort{})
	if !errors.Is(err, network.ErrDenied) {
		t.Errorf("Check(invalid) = %v, want ErrDenied", err)
	}

	deny(t, policy, publicV6+"%eth0", "fe80::1%eth0", "::ffff:"+publicV4+"%eth0")
}

func TestOwnNetworks(t *testing.T) {
	t.Parallel()

	// Each form that own may return refuses each form of a neighbor's address.
	for _, own := range []string{publicV4 + "/24", "64:ff9b::" + publicV4 + "/120"} {
		policy := egress.NewPolicy(fixed(own))
		deny(t, policy, publicV4, "93.184.216.0", "::ffff:93.184.216.255", "64:ff9b::93.184.216.1")
		allow(t, policy, "93.184.215.255", "93.184.217.0", publicV6)
	}

	policy := egress.NewPolicy(fixed(publicV6 + "/64"))
	deny(t, policy, publicV6, "2606:2800:220:1::", "2606:2800:220:1:ffff:ffff:ffff:ffff")
	allow(t, policy, "2606:2800:220:0:ffff:ffff:ffff:ffff", "2606:2800:220:2::", publicV4)
}

func TestOwnNetworksInvalid(t *testing.T) {
	t.Parallel()

	mapped := netip.MustParseAddr("::ffff:" + publicV4)
	deny(t, egress.NewPolicy(func() ([]netip.Prefix, error) {
		return []netip.Prefix{netip.PrefixFrom(mapped, 120)}, nil
	}), publicV4)

	// An unclear network refuses everything, and never passes for no network.
	for _, own := range []netip.Prefix{{}, netip.PrefixFrom(mapped, 95)} {
		deny(t, egress.NewPolicy(func() ([]netip.Prefix, error) {
			return []netip.Prefix{own}, nil
		}), publicV4, publicV6)
	}
}

func TestOwnNetworksChange(t *testing.T) {
	t.Parallel()

	var own []netip.Prefix

	policy := egress.NewPolicy(func() ([]netip.Prefix, error) { return own, nil })

	allow(t, policy, publicV4)

	own = []netip.Prefix{netip.MustParsePrefix(publicV4 + "/32")}

	deny(t, policy, publicV4)
}

func TestOwnNetworksFail(t *testing.T) {
	t.Parallel()

	policy := egress.NewPolicy(func() ([]netip.Prefix, error) { return nil, errList })

	err := policy.Check(netip.MustParseAddrPort(publicV4 + ":443"))
	if !errors.Is(err, network.ErrDenied) || !errors.Is(err, errList) {
		t.Errorf("Check = %v, want ErrDenied and the error of own", err)
	}
}

// A refused address keeps its own reason, also when nobody can list the networks.
func TestPrivateReasonWhenInterfacesFail(t *testing.T) {
	t.Parallel()

	policy := egress.NewPolicy(func() ([]netip.Prefix, error) { return nil, errList })

	err := policy.Check(netip.MustParseAddrPort("10.0.0.1:443"))

	denied, ok := errors.AsType[*network.DeniedError](err)
	if !ok || denied.Kind != "private address" || errors.Is(err, errList) {
		t.Errorf("Check = %v, want a refused private address without the error of own", err)
	}
}

func TestZeroPolicy(t *testing.T) {
	t.Parallel()

	for _, policy := range []*egress.Policy{{}, egress.NewPolicy(nil)} {
		deny(t, policy, "127.0.0.1", "::1", "10.0.0.1", "169.254.169.254")
		allow(t, policy, publicV4)
	}
}

func TestAllowedPrivateIPv6HasNoEffect(t *testing.T) {
	t.Parallel()

	target := netip.MustParseAddrPort("[fd00::1]:5432")
	policy := egress.NewPolicy(fixed(), target)

	err := policy.Check(target)
	if !errors.Is(err, network.ErrDenied) {
		t.Errorf("Check(%s) = %v, want ErrDenied", target, err)
	}
}

func TestAllowedOpensNothingElse(t *testing.T) {
	t.Parallel()

	pool := rapid.SampledFrom([]netip.Addr{
		netip.MustParseAddr("10.0.0.5"), netip.MustParseAddr("172.16.0.1"),
		netip.MustParseAddr("192.168.1.1"), netip.MustParseAddr("100.64.0.1"),
		netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("169.254.169.254"),
		netip.MustParseAddr(publicV4), netip.MustParseAddr("fd00::1"),
		netip.MustParseAddr("::ffff:10.0.0.5"),
	})

	rapid.Check(t, func(run *rapid.T) {
		allowed := make([]netip.AddrPort, rapid.IntRange(1, 5).Draw(run, "n"))
		for i := range allowed {
			allowed[i] = drawTarget(run, pool, "allow")
		}

		host := drawHost(run, pool, allowed[0].Addr())
		own := fixed(netip.PrefixFrom(host, host.BitLen()-min(8, host.BitLen())).String())
		policy, base := egress.NewPolicy(own, allowed...), egress.NewPolicy(own)
		saved := slices.Clone(allowed)

		clear(allowed)

		target := drawAllowedOrAny(run, pool, saved)
		got := policy.Check(target)
		inner := unpackIPv4(target.Addr())
		exact := slices.Contains(saved, netip.AddrPortFrom(inner, target.Port()))
		except := inner.Is4() && inner.IsPrivate() && target.Port() != 0 &&
			exact && inner != unpackIPv4(host)

		if (got == nil) != (base.Check(target) == nil || except) {
			run.Fatalf("allowed=%v host=%s target=%s got=%v wantOpen=%t",
				saved, host, target, got, base.Check(target) == nil || except)
		}
	})
}

func drawAllowedOrAny(
	run *rapid.T,
	pool *rapid.Generator[netip.Addr],
	saved []netip.AddrPort,
) netip.AddrPort {
	target := drawTarget(run, pool, "target")
	if rapid.Bool().Draw(run, "fromAllowed") {
		target = saved[rapid.IntRange(0, len(saved)-1).Draw(run, "pick")]
	}

	if target.Addr().Is4() && rapid.Bool().Draw(run, "wrap") {
		wrap := rapid.SampledFrom([]string{"::ffff:", "64:ff9b::"}).Draw(run, "form")
		addr := netip.MustParseAddr(wrap + target.Addr().String())
		target = netip.AddrPortFrom(addr, target.Port())
	}

	return target
}

func drawTarget(run *rapid.T, pool *rapid.Generator[netip.Addr], label string) netip.AddrPort {
	return netip.AddrPortFrom(pool.Draw(run, label+".ip"),
		rapid.SampledFrom([]uint16{0, 80, 5432, 5433}).Draw(run, label+".port"))
}

func drawHost(run *rapid.T, pool *rapid.Generator[netip.Addr], sample netip.Addr) netip.Addr {
	switch rapid.IntRange(0, 2).Draw(run, "hostMode") {
	case 0:
		return sample
	case 1:
		return sample.Next()
	default:
		return pool.Draw(run, "host")
	}
}

func unpackIPv4(addr netip.Addr) netip.Addr {
	if addr.Is4In6() {
		return addr.Unmap()
	}

	b := addr.As16()
	if addr.Is6() && slices.Equal(b[:12], []byte{0, 0x64, 0xff, 0x9b, 0, 0, 0, 0, 0, 0, 0, 0}) {
		return netip.AddrFrom4([4]byte(b[12:]))
	}

	return addr
}
