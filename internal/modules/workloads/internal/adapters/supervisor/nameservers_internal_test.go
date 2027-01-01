// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	api "go.tbhb.dev/afakt/sdk/go/workloadproxy"
)

func TestHostNameServers(t *testing.T) {
	t.Parallel()

	got := new(Supervisor).nameServers(t.Context())
	// Every system has one, or Go's resolver takes the one on loopback.
	if len(got) == 0 || len(got) > maxServers {
		t.Fatalf("got %v", got)
	}

	for _, server := range got {
		if !server.IsValid() || server.Port() != 53 || server.Addr().Zone() != "" {
			t.Errorf("got %v", got)
		}
	}
}

// hearing is a proxy that refuses the first name servers that it gets, and takes the others. Heard has each order.
func hearing(t *testing.T) (*orders, <-chan []string) {
	t.Helper()

	ours, theirs := net.Pipe()
	heard := make(chan []string, 16)
	refuse := true

	routes := http.NewServeMux()
	routes.HandleFunc("/v1/name-servers", func(writer http.ResponseWriter, request *http.Request) {
		var order api.NameServers

		err := json.UnmarshalRead(request.Body, &order)
		if err != nil {
			t.Error(err)
		}

		heard <- order.Servers

		if refuse {
			refuse = false

			writer.WriteHeader(http.StatusBadGateway)
			_, _ = writer.Write([]byte(`{"kind":"internal","reason":"","message":""}`))

			return
		}

		writer.WriteHeader(http.StatusNoContent)
	})

	go serveOneUntilGone(theirs, routes)

	proxy, err := openOrders(t.Context(), ours)
	if err != nil || proxy == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	t.Cleanup(func() {
		proxy.close()

		_ = ours.Close()
	})

	return proxy, heard
}

// The proxy gets the host's name servers each time that they change, and once: not for a new order of the same ones,
// and again after an order that it didn't take.
func TestTellNameServers(t *testing.T) {
	t.Parallel()

	first := netip.MustParseAddrPort("192.0.2.1:53")
	second := netip.MustParseAddrPort("[2001:db8::2]:53")
	third := netip.MustParseAddrPort("127.0.0.1:53")
	scoped := netip.MustParseAddrPort("[fe80::1%eth0]:53")

	proxy, heard := hearing(t)
	// What the host says at each look, and the last one from then on.
	looks := make(chan []netip.AddrPort, 8)
	for _, look := range [][]netip.AddrPort{
		{first, scoped, second}, {second, first, scoped}, {scoped, third}, {third}, {third}, {scoped},
	} {
		looks <- look
	}

	supervisor := Supervisor{
		Proxy: "", Stderr: nil, LookEvery: time.Millisecond,
		NameServers: func(context.Context) []netip.AddrPort {
			select {
			case look := <-looks:
				return look
			default:
				return nil
			}
		},
	}

	initial := supervisor.nameServers(t.Context())
	if !slices.Equal(initial, []netip.AddrPort{first, second}) {
		t.Fatalf("got initial name servers %v", initial)
	}

	ctx, cancel := context.WithCancel(t.Context())
	told := make(chan struct{})

	go func() {
		defer close(told)

		supervisor.tellNameServers(ctx, proxy, initial)
	}()

	for _, want := range []string{"127.0.0.1:53", "127.0.0.1:53", ""} {
		select {
		case got := <-heard:
			if strings.Join(got, ",") != want {
				t.Errorf("got %q, want %q", got, want)
			}
		case <-time.After(time.Minute):
			t.Fatalf("no order for %q", want)
		}
	}

	cancel()
	<-told

	if len(heard) != 0 {
		t.Errorf("an order without a change: %q", <-heard)
	}
}

func TestSortedKeepsTheOrderOfItsInput(t *testing.T) {
	t.Parallel()

	given := []netip.AddrPort{
		netip.MustParseAddrPort("192.0.2.2:53"), netip.MustParseAddrPort("192.0.2.1:53"),
	}
	before := slices.Clone(given)

	if sorted(given)[0] != before[1] || !slices.Equal(given, before) {
		t.Errorf("got %v from %v", sorted(given), given)
	}
}

// The programs of the test guest look nothing up.
func (*testGuest) NextLookup(ctx context.Context) ([]byte, error) {
	<-ctx.Done()

	return nil, fmt.Errorf("wait for a query: %w", context.Cause(ctx))
}
