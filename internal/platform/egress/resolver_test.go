// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package egress_test

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/egress"
)

// answerTo is a name server's answer to a query for an IPv4 address: 192.0.2.7. Any other question has no answer.
func answerTo(query []byte) []byte {
	const header, typeAndClass = 12, 4

	end := header
	for end < len(query) && query[end] != 0 {
		end += int(query[end]) + 1
	}

	end += 1 + typeAndClass
	if end > len(query) {
		return nil
	}

	answer := slices.Clone(query[:end])
	answer[2] |= 0x80 // A response.
	clear(answer[6:header])

	if answer[end-typeAndClass+1] == 1 { // The type A.
		answer[7] = 1 // One answer: the question's name, A, IN, one second, four bytes.
		answer = append(answer, 0xc0, header, 0, 1, 0, 1, 0, 0, 0, 1, 0, 4, 192, 0, 2, 7)
	}

	return answer
}

// nameServer is a name server on loopback.
func nameServer(t *testing.T) netip.AddrPort {
	t.Helper()

	conn, err := new(net.ListenConfig).ListenPacket(t.Context(), "udp", "127.0.0.1:0")
	if err != nil || conn == nil {
		t.Fatal(err)

		return netip.AddrPort{}
	}

	t.Cleanup(func() { _ = conn.Close() })

	go func() {
		buffer := make([]byte, 512)

		for {
			size, from, err := conn.ReadFrom(buffer)
			if err != nil {
				return
			}

			_, _ = conn.WriteTo(answerTo(buffer[:size]), from)
		}
	}()

	address, err := netip.ParseAddrPort(conn.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}

	return address
}

func lookup(t *testing.T, servers ...netip.AddrPort) ([]netip.Addr, error) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	found, err := egress.NewResolver(servers).LookupNetIP(ctx, "ip4", "name.example.test.")
	if err != nil {
		return nil, fmt.Errorf("look up: %w", err)
	}

	return found, nil
}

// A name is looked up at the given name server, whatever this computer's own settings say.
func TestResolverAsksTheGivenServer(t *testing.T) {
	t.Parallel()

	got, err := lookup(t, nameServer(t))
	if err != nil || !slices.Equal(got, []netip.Addr{netip.MustParseAddr("192.0.2.7")}) {
		t.Errorf("got %v and %v", got, err)
	}
}

// Safety: a server with a zone, or none at all, is never dialed, and the lookup says why.
func TestResolverWithoutAUsableServer(t *testing.T) {
	t.Parallel()

	for name, servers := range map[string][]netip.AddrPort{
		"none":        nil,
		"with a zone": {netip.AddrPortFrom(netip.MustParseAddr("fe80::1%eth0"), 53)},
	} {
		_, err := lookup(t, servers...)
		if err == nil {
			t.Errorf("%s: got an answer", name)
		}
	}
}

// An answer that's too long for UDP is asked for over TCP, and a server that refuses is named in the error.
func TestResolverDialsOverTCP(t *testing.T) {
	t.Parallel()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil || listener == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _ = listener.Close() })

	address, err := netip.ParseAddrPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	resolver := egress.NewResolver([]netip.AddrPort{address})

	conn, err := resolver.Dial(t.Context(), "tcp", "")
	if err != nil || conn == nil {
		t.Fatal(err)

		return
	}

	if conn.RemoteAddr().String() != address.String() {
		t.Errorf("dialed %s", conn.RemoteAddr())
	}

	_ = conn.Close()
	_ = listener.Close()

	_, err = resolver.Dial(t.Context(), "tcp", "")
	if err == nil || !strings.Contains(err.Error(), address.String()) {
		t.Errorf("a server that's gone: got %v", err)
	}
}
