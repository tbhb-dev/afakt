// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package proxyproc

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/netip"
	"os"
	"strings"
)

// NameServers returns the addresses that the host's resolver asks, as /etc/resolv.conf lists them. One with a zone,
// such as fe80::1%eth0, is left out: Go needs a netlink socket for it, which the proxy's sandbox refuses.
func NameServers() ([]netip.Addr, error) {
	file, err := os.Open("/etc/resolv.conf")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read the host's name servers: %w", err)
	}

	defer func() { _ = file.Close() }()

	return parseNameServers(file)
}

func parseNameServers(from io.Reader) ([]netip.Addr, error) {
	text, err := io.ReadAll(from)
	if err != nil {
		return nil, fmt.Errorf("read the host's name servers: %w", err)
	}

	var servers []netip.Addr

	for line := range strings.Lines(string(text)) {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "nameserver" {
			continue
		}

		server, err := netip.ParseAddr(fields[1])
		if err == nil && server.Zone() == "" {
			servers = append(servers, server)
		}
	}

	return servers, nil
}
