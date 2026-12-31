// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
)

// Server holds the listeners. The API uses the service port.
type Server struct {
	API                  string   `toml:"api_address"`
	Socket               string   `toml:"socket"`
	UnauthenticatedBinds []string `toml:"unauthenticated_binds"`
}

// ErrBind identifies a listener outside the unauthenticated allowlist.
var ErrBind = errors.New("unauthenticated-bind")

const (
	apiEnv   = "AFAKT_SERVER_API_ADDRESS"
	bindsEnv = "AFAKT_SERVER_UNAUTHENTICATED_BINDS"
)

// overrideServer applies the variables that beat the files, since a pod learns its
// address only when it starts. An empty variable counts as unset.
func overrideServer(server *Server, lookup func(string) (string, bool)) {
	if address, ok := lookup(apiEnv); ok && address != "" {
		server.API = address
	}

	if binds, ok := lookup(bindsEnv); ok && binds != "" {
		server.UnauthenticatedBinds = strings.Split(binds, ",")
	}
}

// Permits says whether the server can listen on addr without a sign-in.
func (s Server) Permits(addr netip.Addr) bool {
	host := addr.Unmap()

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
