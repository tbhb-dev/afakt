// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package proxyproc

import (
	"errors"
	"io"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

// Safety: a name server with a zone never gets to the proxy, which would need a netlink socket for it.
func TestParseNameServers(t *testing.T) {
	t.Parallel()

	const file = `# nameserver 9.9.9.9
; nameserver 9.9.9.8
search example.test
nameserver 198.51.100.1
nameserver fe80::1%eth0
nameserver not-an-address
  nameserver	2001:db8::53
nameserver
options rotate
`

	got, err := parseNameServers(strings.NewReader(file))
	want := []netip.Addr{netip.MustParseAddr("198.51.100.1"), netip.MustParseAddr("2001:db8::53")}

	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %v and %v", got, err)
	}
}

// A list that can't be read fails, so that the proxy doesn't start with half of it.
func TestUnreadableNameServers(t *testing.T) {
	t.Parallel()

	got, err := parseNameServers(iotest.ErrReader(io.ErrUnexpectedEOF))
	if got != nil || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("got %v and %v", got, err)
	}
}

func TestHostNameServers(t *testing.T) {
	t.Parallel()

	servers, err := NameServers()
	if err != nil {
		t.Fatal(err)
	}

	for _, server := range servers {
		if !server.IsValid() || server.Zone() != "" {
			t.Errorf("got %v", server)
		}
	}
}
