// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Server holds the listeners. The API uses the service port.
type Server struct {
	API                  string   `toml:"api_address"`
	Socket               string   `toml:"socket"`
	UnauthenticatedBinds []string `toml:"unauthenticated_binds"`
	WebOrigin            string   `toml:"web_origin"` // Without it, there's no web UI.
	WebAddresses         []string `toml:"web_addresses"`
	WebPort              uint16   `toml:"web_port"`
}

// ErrBind identifies a listener outside the unauthenticated allowlist.
var ErrBind = errors.New("unauthenticated-bind")

var errWebOrigin = errors.New("must be http or https, a host, and an optional port that " +
	"isn't the default one, in lowercase and nothing else")

// Validate checks every listener before starting any service.
func (s Server) Validate() error {
	if s.Socket != "" &&
		(!filepath.IsAbs(s.Socket) || !slices.Contains(s.UnauthenticatedBinds, "unix")) {
		return fmt.Errorf("%w: socket %q", ErrBind, s.Socket)
	}

	api, err := netip.ParseAddr(s.API)
	if err != nil || !s.allowed(api) {
		return fmt.Errorf("%w: API %q", ErrBind, s.API)
	}

	err = s.validateWeb()
	if err != nil {
		return err
	}

	err = CheckSocket(s.Socket)
	if err != nil {
		return fmt.Errorf("%w: set server.socket to a shorter path", err)
	}

	return nil
}

// An origin as a browser writes it in Origin, apart from what validateWeb checks.
var webOrigin = regexp.MustCompile(`^(http|https)://([a-z0-9._-]+|\[[0-9a-f:.]+\])(:[1-9][0-9]*)?$`)

// canonicalHost says whether a browser leaves an IPv6 address as it is.
func canonicalHost(host string) bool {
	inner, bracketed := strings.CutPrefix(host, "[")
	address, err := netip.ParseAddr(strings.TrimSuffix(inner, "]"))

	return !bracketed || err == nil && address.Is6() && "["+address.String()+"]" == host
}

// canonicalPort says whether a browser keeps the port, which is empty or starts with a colon.
func canonicalPort(scheme, port string) bool {
	if port == "" {
		return true
	}

	_, err := strconv.ParseUint(port[1:], 10, 16)

	defaulted := scheme == "http" && port == ":80" || scheme == "https" && port == ":443"

	return err == nil && !defaulted
}

// WebListen returns where the web UI listens: nowhere without web_origin.
func (s Server) WebListen() []string {
	if s.WebOrigin == "" {
		return nil
	}

	listen := make([]string, 0, len(s.WebAddresses))
	for _, address := range s.WebAddresses {
		listen = append(listen, net.JoinHostPort(address, strconv.Itoa(int(s.WebPort))))
	}

	return listen
}

// validateWeb checks the web UI's settings. Its listener compares Host and Origin with
// web_origin byte for byte, so only the form that browsers send can work.
func (s Server) validateWeb() error {
	if s.WebOrigin == "" {
		return nil
	}

	parts := webOrigin.FindStringSubmatch(s.WebOrigin)
	if parts == nil || !canonicalHost(parts[2]) || !canonicalPort(parts[1], parts[3]) {
		return fmt.Errorf("server.web_origin %q: %w", s.WebOrigin, errWebOrigin)
	}

	if len(s.WebAddresses) == 0 {
		return fmt.Errorf("%w: server.web_addresses is empty", ErrBind)
	}

	for _, address := range s.WebAddresses {
		host, err := netip.ParseAddr(address)
		if err != nil || !s.allowed(host) {
			return fmt.Errorf("%w: server.web_addresses %q", ErrBind, address)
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
