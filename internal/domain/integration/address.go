// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package integration

import (
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const httpsPort, maxPort, maxHost = 443, 65535, 253

// A host's name or IPv4 address. A name of another script has to be in its
// punycode form, so that it has one spelling.
var hostPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+([.][A-Za-z0-9_-]+)*$`)

// ParseAddress returns the one spelling of a forge's address: https, a lowercase host,
// and a port only if it isn't 443. A final slash goes. It refuses a user, a path, a query and a fragment.
func ParseAddress(address string) (string, error) {
	parsed, err := url.Parse(address)
	// The error of url.Parse has the address, so it goes no further.
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Opaque != "" ||
		(parsed.EscapedPath() != "" && parsed.EscapedPath() != "/") ||
		strings.ContainsAny(address, "?#") {
		return "", invalid("forge address")
	}

	host, hostOK := canonicalHost(parsed)
	port, portOK := canonicalPort(parsed.Port())

	if !hostOK || !portOK {
		return "", invalid("forge address")
	}

	return "https://" + host + port, nil
}

func canonicalHost(parsed *url.URL) (string, bool) {
	name := parsed.Hostname()

	if strings.HasPrefix(parsed.Host, "[") {
		// url.Parse takes only an IPv6 address between brackets.
		ip := netip.MustParseAddr(name)

		return "[" + ip.String() + "]", ip.Zone() == ""
	}

	// The check comes first, because some other letters have an ASCII letter as
	// their lowercase.
	return strings.ToLower(name), len(name) <= maxHost && hostPattern.MatchString(name)
}

// canonicalPort returns the port with its colon, or nothing for that of https.
func canonicalPort(port string) (string, bool) {
	if port == "" {
		return "", true
	}

	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > maxPort {
		return "", false
	}

	if number == httpsPort {
		return "", true
	}

	return ":" + strconv.Itoa(number), true
}
