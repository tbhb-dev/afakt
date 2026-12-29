// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package egress_test

import (
	"errors"
	"net/netip"
	"slices"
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

func TestInvalidAndZoned(t *testing.T) {
	t.Parallel()

	policy := egress.NewPolicy(fixed())

	err := policy.Check(netip.AddrPort{})
	if !errors.Is(err, network.ErrDenied) {
		t.Errorf("Check(invalid) = %v, want ErrDenied", err)
	}

	deny(t, policy, publicV6+"%eth0", "fe80::1%eth0", "::ffff:"+publicV4+"%eth0")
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

func TestZeroPolicy(t *testing.T) {
	t.Parallel()

	for _, policy := range []*egress.Policy{{}, egress.NewPolicy(nil)} {
		deny(t, policy, "127.0.0.1", "::1", "10.0.0.1", "169.254.169.254")
		allow(t, policy, publicV4)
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
