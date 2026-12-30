// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"path/filepath"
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
	WebhookAddress       string   `toml:"webhook_address"` // Without it, no webhook arrives.
	WebhookPort          uint16   `toml:"webhook_port"`
}

// ErrBind identifies a listener outside the unauthenticated allowlist.
var ErrBind = errors.New("unauthenticated-bind")

var errWebOrigin = errors.New("must be http or https, a host, and an optional port that " +
	"isn't the default one, in lowercase and nothing else")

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

	if s.WebhookAddress != "" && !s.permits(s.WebhookAddress) {
		return fmt.Errorf("%w: server.webhook_address %q", ErrBind, s.WebhookAddress)
	}

	err := s.validateWeb()
	if err != nil {
		return err
	}

	err = CheckSocket(s.Socket)
	if err != nil {
		return fmt.Errorf("%w: set server.socket to a shorter path", err)
	}

	return nil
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

// WebhookListen returns where the webhook route listens, or "" without webhook_address.
func (s Server) WebhookListen() string {
	if s.WebhookAddress == "" {
		return ""
	}

	return net.JoinHostPort(s.WebhookAddress, strconv.Itoa(int(s.WebhookPort)))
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

// validateWeb checks the web UI's settings. Its listener compares Host and Origin with
// web_origin byte for byte, so only the form that browsers send can work.
func (s Server) validateWeb() error {
	if s.WebOrigin == "" {
		return nil
	}

	origin, err := url.Parse(s.WebOrigin)
	if err != nil || !browserForm(origin, s.WebOrigin) {
		return fmt.Errorf("server.web_origin %q: %w", s.WebOrigin, errWebOrigin)
	}

	if len(s.WebAddresses) == 0 {
		return fmt.Errorf("%w: server.web_addresses is empty", ErrBind)
	}

	for _, address := range s.WebAddresses {
		if !s.permits(address) {
			return fmt.Errorf("%w: server.web_addresses %q", ErrBind, address)
		}
	}

	return nil
}

// browserForm says whether raw is origin and nothing more, as a browser writes it.
func browserForm(origin *url.URL, raw string) bool {
	port, usual := origin.Port(), map[string]string{"http": "80", "https": "443"}[origin.Scheme]
	number, err := strconv.ParseUint(port, 10, 16)
	kept := err == nil && number > 0 && port[0] != '0' && port != usual

	return usual != "" && origin.Hostname() != "" &&
		raw == strings.ToLower(origin.Scheme+"://"+origin.Host) &&
		(kept || port == "" && !strings.HasSuffix(origin.Host, ":"))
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
