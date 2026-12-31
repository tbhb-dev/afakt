// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"sync"
	"time"
)

// lookEvery is how often the supervisor looks at the host's name servers.
const lookEvery = 5 * time.Second

var errAsked = errors.New("the name server isn't asked, only noted")

// hostNameServers returns the name servers that the host is set to use. The proxy can't look for them once it can't
// open files, so the supervisor does. Go's resolver knows where each system keeps them: it gets a question that it
// may not send, and each server that it would have sent it to gets noted.
func hostNameServers(ctx context.Context) []netip.AddrPort {
	var (
		guard sync.Mutex
		found []netip.AddrPort
	)

	note := func(_ context.Context, _, address string) (net.Conn, error) {
		server, err := netip.ParseAddrPort(address)

		guard.Lock()
		defer guard.Unlock()

		if err == nil && !slices.Contains(found, server) {
			found = append(found, server)
		}

		return nil, errAsked
	}

	//nolint:exhaustruct_v5 // Only these two matter, and nothing leaves the host.
	resolver := &net.Resolver{
		PreferGo: true,
		Dial:     note, //nolint:forbidigo // It dials nothing, so no fault can apply.
	}
	// The name is reserved, so no hosts file has it, and it's whole, so no search domain follows.
	_, _ = resolver.LookupNetIP(ctx, "ip4", "name-servers.invalid.")

	guard.Lock()
	defer guard.Unlock()

	return found[:min(len(found), maxServers)]
}

// maxServers is the most name servers that the proxy takes.
const maxServers = 8

// nameServers gives the host's, or what stands in for them.
func (s Supervisor) nameServers(ctx context.Context) []netip.AddrPort {
	if s.NameServers != nil {
		return s.NameServers(ctx)
	}

	return hostNameServers(ctx)
}

// tellNameServers gives the proxy the host's name servers each time that they change, until ctx ends. The proxy has
// told from the handover on.
func (s Supervisor) tellNameServers(ctx context.Context, proxy *orders, told []netip.AddrPort) {
	every := s.LookEvery
	if every == 0 {
		every = lookEvery
	}

	ticker := time.NewTicker(every)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		servers := s.nameServers(ctx)
		// A system can turn the order of equal servers, which changes nothing.
		if ctx.Err() != nil || slices.Equal(sorted(servers), sorted(told)) {
			continue
		}

		if proxy.nameServers(ctx, servers) == nil {
			told = servers
		}
	}
}

func sorted(servers []netip.AddrPort) []netip.AddrPort {
	return slices.SortedFunc(slices.Values(servers), netip.AddrPort.Compare)
}
