// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkloadproxy

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"codeberg.org/miekg/dns"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/egress"
)

func publicAddress() netip.Addr { return netip.MustParseAddr("93.184.216.34") }

// lookedUp is a proxy whose guest has looked up api.github.com and echo.test, with the addresses that it got.
func lookedUp(t *testing.T) (*world, string, string) {
	t.Helper()

	names := startNameServer(t, map[string]netip.Addr{
		github: publicAddress(), "echo.test": publicAddress(),
	})
	around := start(t, func(document *handover.Document) {
		document.NameServers = []netip.AddrPort{names.address}
	})

	rcode, forGitHub := around.lookUp(t, github)
	if rcode != dns.RcodeSuccess || forGitHub != "100.127.1.0" {
		t.Fatalf("%s: %d %q", github, rcode, forGitHub)
	}

	rcode, forEcho := around.lookUp(t, "echo.test")
	if rcode != dns.RcodeSuccess || forEcho != "100.127.1.1" {
		t.Fatalf("echo.test: %d %q", rcode, forEcho)
	}

	return around, forGitHub, forEcho
}

// A program looks a name up, and connects to the address that it got. api.github.com gets the token.
func TestAVirtualAddressGetsTheToken(t *testing.T) {
	t.Parallel()

	around, forGitHub, _ := lookedUp(t)
	client := around.client()

	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatal("not a transport")

		return
	}

	// The guest knows only the address that it connects to.
	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		conn, _ := around.programs.connect(ctx, t, forGitHub, 443)

		return conn, nil
	}

	var said strings.Builder

	status, body := around.answered(client, &said, "https://api.github.com/user", "")
	_, headers := around.github.all()

	if status != http.StatusOK || body != `{"login":"octo"}` || len(headers) != 1 ||
		!slices.Equal(headers[0].Values("Authorization"), []string{"Bearer " + madeUp}) {
		t.Errorf("got %d %q with %v", status, body, headers)
	}

	around.unsaid(said.String())

	// The request with the token goes on to GitHub by its name, never to the virtual address.
	if dialed := around.outside.targets(); !slices.Equal(dialed, []string{github + ":443"}) {
		t.Errorf("the proxy dialed %q", dialed)
	}
}

// Another site gets its bytes as they are, by the name of the virtual address. A name that doesn't exist fails at the
// lookup, and a virtual address that no lookup gave stays an address, which the dialer refuses.
func TestAVirtualAddressLeadsToItsName(t *testing.T) {
	t.Parallel()

	around, _, forEcho := lookedUp(t)

	if rcode, got := around.lookUp(t, "missing.test"); rcode != dns.RcodeNameError || got != "" {
		t.Errorf("missing.test: %d %q", rcode, got)
	}

	conn, _ := around.programs.connect(t.Context(), t, forEcho, 7)

	_, err := io.WriteString(conn, "as it is")
	if err == nil {
		err = conn.CloseWrite()
	}

	if err != nil {
		t.Fatal(err)
	}

	back, err := io.ReadAll(conn)
	if err != nil || string(back) != "as it is" {
		t.Errorf("got %q and %v", back, err)
	}

	_, made := around.programs.connect(t.Context(), t, "100.127.1.9", 7)

	select {
	case <-made.refused:
	case <-time.After(time.Minute):
		t.Error("an address that no lookup gave wasn't refused")
	}

	want := []string{"echo.test:7", "100.127.1.9:7"}
	if dialed := around.outside.targets(); !slices.Equal(dialed, want) {
		t.Errorf("the proxy dialed %q, want %q", dialed, want)
	}
}

// The proxy's own dialer asks the handover's name servers, not the host's resolver, and refuses what they say is
// private: the address of a connection by name gets the same check as a lookup.
func TestTheDialerAsksTheNameServers(t *testing.T) {
	t.Parallel()

	names := startNameServer(
		t,
		map[string]netip.Addr{"inner.test": netip.MustParseAddr("10.1.2.3")},
	)
	document, _ := linkKeys(t)
	document.ServerSocket = "/nowhere"
	document.NameServers = []netip.AddrPort{names.address}

	var sent bytes.Buffer

	err := document.Encode(&sent)
	if err != nil {
		t.Fatal(err)
	}

	module, err := New(Deps{
		Handover: &sent, Log: slog.New(slog.DiscardHandler),
		Guests: nil, Control: nil, Outside: nil, Roots: nil,
	})
	if err != nil || module == nil {
		t.Fatal(err)

		return
	}

	_, err = module.outside.Dial(t.Context(), "inner.test", 443)
	if !errors.Is(err, egress.ErrDenied) {
		t.Errorf("got %v", err)
	}

	select {
	case asked := <-names.asked:
		if asked != "inner.test." {
			t.Errorf("the name server was asked for %q", asked)
		}
	default:
		t.Error("the name server wasn't asked")
	}
}

// An address of an answer gets the check of a connection. A private one that the workload may reach on a port
// passes it, and the dialer then checks the port.
func TestCheckAnswer(t *testing.T) {
	t.Parallel()

	allowed := netip.MustParseAddrPort("10.200.1.1:5432")
	policy := egress.NewPolicy(
		func() ([]netip.Prefix, error) { return nil, nil },
		allowed,
	)
	check := checkAnswer(policy, []netip.AddrPort{allowed})

	for address, passes := range map[string]bool{
		"10.200.1.1": true, "10.200.1.2": false, "93.184.216.34": true, "127.0.0.9": false,
	} {
		err := check(netip.MustParseAddr(address))
		if (err == nil) != passes {
			t.Errorf("%s: %v", address, err)
		}
	}
}
