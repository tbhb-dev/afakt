// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
)

// Server uses the service port for API and literal IP:port pairs for optional services.
type Server struct {
	API                  string   `toml:"api_address"`
	Socket               string   `toml:"socket"`
	Gateway              string   `toml:"gateway_address"`
	Preview              string   `toml:"preview_address"`
	UnauthenticatedBinds []string `toml:"unauthenticated_binds"`
}

// ErrBind identifies a listener outside the unauthenticated allowlist.
var ErrBind = errors.New("unauthenticated-bind")

// Validate checks every listener before starting any service.
func (s Server) Validate() error {
	if s.Socket != "" &&
		(!filepath.IsAbs(s.Socket) || !slices.Contains(s.UnauthenticatedBinds, "unix")) {
		return fmt.Errorf("%w: socket %q", ErrBind, s.Socket)
	}

	if err := checkSocket(s.Socket); err != nil {
		return err
	}

	api, err := netip.ParseAddr(s.API)
	if err != nil || !s.allowed(api) {
		return fmt.Errorf("%w: API %q", ErrBind, s.API)
	}

	for name, address := range map[string]string{"gateway": s.Gateway, "preview": s.Preview} {
		if address == "" {
			continue
		}

		endpoint, err := netip.ParseAddrPort(address)
		if err != nil || !s.allowed(endpoint.Addr()) {
			return fmt.Errorf("%w: %s %q", ErrBind, name, address)
		}
	}

	return nil
}

func (s Server) allowed(host netip.Addr) bool {
	host = host.Unmap()

	const tailnet = "100.64.0.0/10"

	tail := netip.MustParsePrefix(tailnet).Contains(host)
	if !host.IsLoopback() && !tail && !host.IsPrivate() {
		return false
	}

	return slices.ContainsFunc(s.UnauthenticatedBinds, func(rule string) bool {
		if rule == "loopback" && host.IsLoopback() || rule == tailnet && tail ||
			rule == host.String() {
			return true
		}

		name, ok := strings.CutPrefix(rule, "interface:")

		return ok && assigned(name, host)
	})
}

func assigned(name string, host netip.Addr) bool {
	iface, err := net.InterfaceByName(name)
	if err != nil {
		return false
	}

	addresses, err := iface.Addrs()
	if err != nil {
		return false
	}

	for _, address := range addresses {
		prefix, err := netip.ParsePrefix(address.String())
		if err == nil && prefix.Addr().Unmap() == host {
			return true
		}
	}

	return false
}
