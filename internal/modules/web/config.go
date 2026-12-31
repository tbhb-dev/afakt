// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package web

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

var (
	errOrigin = errors.New("must be http or https, a host, and an optional port that " +
		"isn't the default one, in lowercase and nothing else")
	errNoAddress = errors.New("web.addresses is empty, so the web UI would listen nowhere")
	errAddress   = errors.New("must be an IP address")
)

const defaultPort = 8093 // The present server has 8082.

// Config is what the web UI's listener reads at start.
type Config struct {
	// Origin is the web UI's address as people open it, such as https://afakt.example.com.
	// Without it, there's no web UI. A browser on another host needs https here. It sends
	// Sec-Fetch-Site only to https or to its own computer, and without that header both
	// routes of the API answer 403. The listener speaks plain HTTP, so something in front
	// of it has to end the TLS.
	Origin    string   `toml:"origin"`
	Addresses []string `toml:"addresses"`
	Port      uint16   `toml:"port"`
}

// DefaultConfig returns a configuration without a web UI. Once it has an origin, the
// listener is on the computer's own addresses, and browsers try both.
func DefaultConfig() Config {
	return Config{Origin: "", Addresses: []string{"127.0.0.1", "::1"}, Port: defaultPort}
}

// Validate checks the values of c. Without an origin, there's no listener, so nothing else
// counts. It doesn't say whether the server can listen on an address without a sign-in.
func (c Config) Validate() error {
	if c.Origin == "" {
		return nil
	}

	// The listener compares Host and Origin with the origin byte for byte, so only the form
	// that browsers send can work.
	origin, err := url.Parse(c.Origin)
	if err != nil || !browserForm(origin, c.Origin) {
		return fmt.Errorf("web.origin %q: %w", c.Origin, errOrigin)
	}

	if len(c.Addresses) == 0 {
		return errNoAddress
	}

	for _, address := range c.Addresses {
		_, err := netip.ParseAddr(address)
		if err != nil {
			return fmt.Errorf("web.addresses %q: %w", address, errAddress)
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
