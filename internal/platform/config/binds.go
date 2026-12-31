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

// WithoutServerVariables returns lookup without the variables that only the server
// reads. With one of them in its shell, a client would look for another socket.
func WithoutServerVariables(lookup func(string) (string, bool)) func(string) (string, bool) {
	return func(name string) (string, bool) {
		if name == apiEnv || name == bindsEnv {
			return "", false
		}

		return lookup(name)
	}
}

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

// Validate checks every listener before starting any service.
func (s Server) Validate() error {
	if s.Socket != "" &&
		(!filepath.IsAbs(s.Socket) || !slices.Contains(s.UnauthenticatedBinds, "unix")) {
		return fmt.Errorf("%w: socket %q", ErrBind, s.Socket)
	}

	if !s.permits(s.API) {
		return fmt.Errorf("%w: API %q", ErrBind, s.API)
	}

	err := CheckSocket(s.Socket)
	if err != nil {
		return fmt.Errorf("%w: set server.socket to a shorter path", err)
	}

	return nil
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

// permits says whether address is an IP address that the server may listen on.
func (s Server) permits(address string) bool {
	host, err := netip.ParseAddr(address)

	return err == nil && s.Permits(host)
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
