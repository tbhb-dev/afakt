// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"errors"
	"net/netip"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

func TestParsePrivateTargetAcceptsPrivateIPv4(t *testing.T) {
	t.Parallel()

	const private = "10.0.0.5:5432"

	got, err := domain.ParsePrivateTarget(private)
	if err != nil || got.String() != private {
		t.Errorf("ParsePrivateTarget(%q) = %v, %v", private, got, err)
	}
}

func TestParsePrivateTarget(t *testing.T) {
	t.Parallel()

	edges := []string{
		"10.0.0.0", "10.255.255.255", "172.16.0.0", "172.31.255.255",
		"192.168.0.0", "192.168.255.255",
	}
	outside := []string{
		"9.255.255.255", "11.0.0.0", "172.15.255.255", "172.32.0.0", "192.167.255.255",
		"192.169.0.0", "100.64.0.1", "127.0.0.1", "169.254.169.254", "93.184.216.34",
	}

	rapid.Check(t, func(run *rapid.T) {
		valid := rapid.Bool().Draw(run, "valid")
		pool := outside

		if valid {
			pool = edges
		}

		ip := rapid.SampledFrom(pool).Draw(run, "ip")
		port := rapid.Uint16Range(1, 65535).Draw(run, "port")
		text := netip.AddrPortFrom(netip.MustParseAddr(ip), port).String()
		got, err := domain.ParsePrivateTarget(text)

		if valid && (err != nil || got.String() != text) {
			run.Fatalf("ParsePrivateTarget(%q) = %v, %v", text, got, err)
		}

		if !valid && !errors.Is(err, workloads.ErrPrivateTarget) {
			run.Fatalf("ParsePrivateTarget(%q) = %v, %v, want ErrPrivateTarget", text, got, err)
		}
	})

	for _, bad := range []string{
		"", "10.0.0.5", "10.0.0.5:0", "10.0.0.5:65536", "10.0.0.5:-1", "93.184.216.34:5432",
		"010.0.0.5:5432", "[10.0.0.5]:5432", "[::ffff:10.0.0.5]:5432",
		"[fd00::1]:5432", "10.0.0.5%eth0:5432", "db.example:5432",
	} {
		_, err := domain.ParsePrivateTarget(bad)
		if !errors.Is(err, workloads.ErrPrivateTarget) {
			t.Errorf("ParsePrivateTarget(%q) = %v, want ErrPrivateTarget", bad, err)
		}
	}
}
