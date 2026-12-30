// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config_test

import (
	"errors"
	"net"
	"net/netip"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/config"
)

func TestServerPermits(t *testing.T) {
	t.Parallel()

	var server config.Server

	const public = "8.8.8.8"

	server.UnauthenticatedBinds = []string{loopbackIP, public}

	for address, want := range map[string]bool{
		loopbackIP:             true,
		public:                 false,
		"::ffff:" + loopbackIP: true,
	} {
		if got := server.Permits(netip.MustParseAddr(address)); got != want {
			t.Errorf("Permits(%s) = %t, want %t", address, got, want)
		}
	}
}

// A rule for an interface allows only the addresses that the interface has.
func TestInterfaceBind(t *testing.T) {
	t.Parallel()

	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}

	var loopback string

	for _, iface := range interfaces {
		if iface.Flags&net.FlagLoopback != 0 {
			loopback = iface.Name
		}
	}

	if loopback == "" {
		t.Skip("this system has no loopback interface")
	}

	var server config.Server

	server.API = loopbackIP
	server.UnauthenticatedBinds = []string{"interface:" + loopback}

	err = server.Validate()
	if err != nil {
		t.Errorf("an address of the interface: %v", err)
	}

	for _, refused := range []struct{ rule, address string }{
		{server.UnauthenticatedBinds[0], "10.255.255.254"},
		{"interface:no-such-if0", loopbackIP},
	} {
		server.API, server.UnauthenticatedBinds = refused.address, []string{refused.rule}

		err = server.Validate()
		if !errors.Is(err, config.ErrBind) {
			t.Errorf("%+v: got %v", refused, err)
		}
	}
}

func TestWithoutServerVariables(t *testing.T) {
	t.Parallel()

	lookup := config.WithoutServerVariables(func(string) (string, bool) { return "set", true })

	for name, want := range map[string]bool{
		"AFAKT_SERVER_API_ADDRESS":           false,
		"AFAKT_SERVER_UNAUTHENTICATED_BINDS": false,
		"HOME":                               true,
	} {
		value, ok := lookup(name)
		if ok != want || (value != "") != want {
			t.Errorf("%s: %q, %t", name, value, ok)
		}
	}
}
