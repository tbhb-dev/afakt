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

const publicV4 = "93.184.216.34"

func fixed(networks ...string) func() ([]netip.Prefix, error) {
	return func() ([]netip.Prefix, error) {
		own := make([]netip.Prefix, 0, len(networks))
		for _, subnet := range networks {
			own = append(own, netip.MustParsePrefix(subnet))
		}

		return own, nil
	}
}

func TestZeroPolicy(t *testing.T) {
	t.Parallel()

	for _, policy := range []*egress.Policy{{}, egress.NewPolicy(nil)} {
		for addr, denied := range map[string]bool{
			"127.0.0.1": true, "::1": true, "10.0.0.1": true, "169.254.169.254": true,
			publicV4: false,
		} {
			err := policy.Check(netip.AddrPortFrom(netip.MustParseAddr(addr), 443))
			if errors.Is(err, network.ErrDenied) != denied || (err != nil) != denied {
				t.Errorf("Check(%s) = %v, want it denied: %t", addr, err, denied)
			}
		}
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
