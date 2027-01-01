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
	"sync/atomic"
	"testing"
	"time"

	"codeberg.org/miekg/dns"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/egress"
	api "go.tbhb.dev/afakt/sdk/go/workloadproxy"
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
		Handover: &sent, Log: slog.New(slog.DiscardHandler), Link: nil,
		Guests: nil, Control: nil, Servers: nil, Outside: nil, Roots: nil, Shield: nil,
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

// countLookups counts each time the proxy opens the guest's lookup stream.
func countLookups(next http.Handler, count *atomic.Int32) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodPost && request.URL.Path == "/v1/dns" {
			count.Add(1)
		}

		next.ServeHTTP(writer, request)
	})
}

// Safety: a broken lookup stream ends the guest's session, and the proxy never opens it again in a loop.
func TestBrokenLookupStreamEndsTheSession(t *testing.T) {
	t.Parallel()

	around := start(t, nil)
	if got := around.lookupOpens.Load(); got != 1 {
		t.Fatalf("the lookup stream opened %d times, want 1", got)
	}

	close(around.queries)

	said := around.message()
	if said.Type != api.MessageTypeDisconnected {
		t.Fatalf("the proxy said %+v, want disconnected", said)
	}

	around.stays(t)

	if got := around.lookupOpens.Load(); got != 1 {
		t.Errorf("the lookup stream opened %d times after breaking, want 1", got)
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

// nameServer is a name server on loopback over UDP, with the A record of each name that it knows.
type nameServer struct {
	address netip.AddrPort
	asked   chan string
}

func startNameServer(t *testing.T, names map[string]netip.Addr) *nameServer {
	t.Helper()

	var config net.ListenConfig

	packets, err := config.ListenPacket(t.Context(), "udp", "127.0.0.1:0")
	if err != nil || packets == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	server := &nameServer{
		address: netip.MustParseAddrPort(packets.LocalAddr().String()),
		asked:   make(chan string, 64),
	}
	done := make(chan struct{})

	go func() {
		defer close(done)

		data := make([]byte, 512)

		for {
			count, from, err := packets.ReadFrom(data)
			if err != nil {
				return
			}

			if reply := server.reply(data[:count], names); reply != nil {
				_, _ = packets.WriteTo(reply, from)
			}
		}
	}()

	t.Cleanup(func() {
		_ = packets.Close()

		<-done
	})

	return server
}

func (s *nameServer) reply(data []byte, names map[string]netip.Addr) []byte {
	message := new(dns.Msg)

	message.Data = append(make([]byte, dns.MsgPrefixSize), data...)

	if message.Unpack() != nil || len(message.Question) != 1 {
		return nil
	}

	asked := message.Question[0].Header().Name
	kind := dns.RRToType(message.Question[0])
	address, known := names[strings.TrimSuffix(asked, ".")]

	select {
	case s.asked <- asked:
	default:
	}

	reply := new(dns.Msg)
	reply.ID, reply.Response, reply.Question = message.ID, true, message.Question

	if !known {
		reply.Rcode = dns.RcodeNameError
	} else if kind == dns.TypeA {
		reply.Answer = []dns.RR{&dns.A{
			Hdr: dns.Header{Name: asked, Class: dns.ClassINET, TTL: 60}, Addr: address,
		}}
	}

	if reply.Pack() != nil {
		return nil
	}

	return reply.Data[dns.MsgPrefixSize:]
}

// lookUp is a program's lookup in the guest: the code of the proxy's answer, and its address.
func (w *world) lookUp(t *testing.T, name string) (uint16, string) {
	t.Helper()

	query := dns.NewMsg(name+".", dns.TypeA)
	if query == nil {
		panic("no such type") // nilaway doesn't see that t.Fatal ends the test
	}

	query.ID = 7

	err := query.Pack()
	if err != nil {
		t.Fatal(err)
	}

	w.queries <- query.Data[dns.MsgPrefixSize:]

	reply := new(dns.Msg)

	select {
	case answer := <-w.answers:
		reply.Data = append(make([]byte, dns.MsgPrefixSize), answer...)
	case <-time.After(time.Minute):
		t.Fatal("no answer to the lookup")
	}

	err = reply.Unpack()
	if err != nil {
		t.Fatal(err)
	}

	if len(reply.Answer) != 1 {
		return reply.Rcode, ""
	}

	record, ok := reply.Answer[0].(*dns.A)
	if !ok {
		t.Fatalf("got %v", reply.Answer[0])

		return 0, ""
	}

	return reply.Rcode, record.Addr.String()
}
