// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package egress

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"sync/atomic"
)

var errNoNameServer = errors.New("this computer lists no name server that can be used")

// NewResolver returns a resolver that asks the given name servers, each in turn, over sockets that it connects
// itself. It's for a process that can't read the host's files: Go's resolver goes on without them. A server with a
// zone is left out, because Go would open a netlink socket for it.
func NewResolver(servers []netip.AddrPort) *net.Resolver {
	usable := slices.DeleteFunc(slices.Clone(servers), func(server netip.AddrPort) bool {
		return !server.IsValid() || server.Addr().Zone() != ""
	})

	var asked atomic.Uint64

	resolver := new(net.Resolver)
	resolver.PreferGo = true
	// Go names the server that it read, which this leaves aside.
	resolver.Dial = func(ctx context.Context, network, _ string) (net.Conn, error) {
		if len(usable) == 0 {
			return nil, errNoNameServer
		}

		server := usable[(asked.Add(1)-1)%uint64(len(usable))]

		//nolint:forbidigo // A name server of the host, whose failure the lookup reports.
		dialer := new(net.Dialer)

		var (
			conn net.Conn
			err  error
		)

		if network == "udp" {
			conn, err = dialer.DialUDP(ctx, network, netip.AddrPort{}, server)
		} else {
			conn, err = dialer.DialTCP(ctx, "tcp", netip.AddrPort{}, server)
		}

		if err != nil {
			return nil, fmt.Errorf("connect to the name server %s: %w", server, err)
		}

		return conn, nil
	}

	return resolver
}
