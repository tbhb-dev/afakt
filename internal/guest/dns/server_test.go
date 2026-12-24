// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package dns_test

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	wire "codeberg.org/miekg/dns"

	"go.tbhb.dev/afakt/internal/guest/dns"
)

const (
	allowed = "llm.afakt.internal"
	second  = "git.afakt.internal"
	timeout = 10 * time.Second
)

// The errortype analyzer needs this to check errors.Is with an Errno.
var _ error = syscall.Errno(0)

func start(tb testing.TB) (*dns.Table, string) {
	tb.Helper()

	table, err := dns.NewTable([]string{allowed, second})
	if err != nil {
		tb.Fatal(err)
	}

	// The TCP port of the number that UDP got can be taken, so try again.
	server, err := dns.Listen(tb.Context(), "127.0.0.1:0", table)
	for range 100 {
		if !errors.Is(err, syscall.EADDRINUSE) {
			break
		}

		server, err = dns.Listen(tb.Context(), "127.0.0.1:0", table)
	}

	if err != nil || server == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	tb.Cleanup(server.Close)

	return table, server.Addr().String()
}

// query returns the reply's code and its answers.
func query(t *testing.T, network, address string, message *wire.Msg) (uint16, string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()

	reply, err := wire.Exchange(ctx, message, network, address)
	if err != nil || reply == nil {
		t.Fatalf("no reply: %v", err)

		return 0, ""
	}

	err = reply.Unpack()
	if err != nil {
		t.Fatal(err)
	}

	return reply.Rcode, records(reply)
}

// records returns each answer as "name TTL class type address".
func records(reply *wire.Msg) string {
	values := make([]string, 0, len(reply.Answer))
	for _, record := range reply.Answer {
		values = append(values, strings.Join(strings.Fields(record.String()), " "))
	}

	return strings.Join(values, ",")
}

func TestAnswers(t *testing.T) {
	t.Parallel()

	_, address := start(t)

	tests := []struct {
		name  string
		kind  uint16
		rcode uint16
		want  string
	}{
		{allowed + ".", wire.TypeA, wire.RcodeSuccess, allowed + ". 60 IN A 100.127.0.1"},
		{
			allowed + ".", wire.TypeAAAA, wire.RcodeSuccess,
			allowed + ". 60 IN AAAA fd61:6661:6b74::1",
		},
		{
			"GIT.Afakt.Internal.", wire.TypeA, wire.RcodeSuccess,
			"GIT.Afakt.Internal. 60 IN A 100.127.0.2",
		},
		{allowed + ".", wire.TypeHTTPS, wire.RcodeSuccess, ""},
		{allowed + ".", wire.TypeTXT, wire.RcodeSuccess, ""},
		{"example.com.", wire.TypeA, wire.RcodeNameError, ""},
		{"example.com.", wire.TypeTXT, wire.RcodeNameError, ""},
		{"sub." + allowed + ".", wire.TypeA, wire.RcodeNameError, ""},
		{"afakt.internal.", wire.TypeAAAA, wire.RcodeNameError, ""},
		{".", wire.TypeNS, wire.RcodeNameError, ""},
	}

	for _, network := range []string{"udp", "tcp"} {
		for _, test := range tests {
			t.Run(network+" "+test.name+" "+wire.TypeToString[test.kind], func(t *testing.T) {
				t.Parallel()

				rcode, got := query(t, network, address, wire.NewMsg(test.name, test.kind))
				if rcode != test.rcode || got != test.want {
					t.Fatalf("got %s %q, want %s %q", wire.RcodeToString[rcode], got,
						wire.RcodeToString[test.rcode], test.want)
				}
			})
		}
	}
}

func TestTable(t *testing.T) {
	t.Parallel()

	table, err := dns.NewTable([]string{allowed, "LLM.afakt.internal.", second})
	if err != nil {
		t.Fatal(err)

		return
	}

	addresses, ok := table.Addresses(second)
	if !ok || addresses.IPv4 != netip.MustParseAddr("100.127.0.2") {
		t.Fatalf("got %v, %t", addresses, ok)
	}

	mapped := netip.AddrFrom16(addresses.IPv4.As16())
	for _, address := range []netip.Addr{addresses.IPv4, addresses.IPv6, mapped} {
		name, found := table.Name(address)
		if !found || name != second {
			t.Errorf("%s: got %q, %t", address, name, found)
		}
	}

	if name, found := table.Name(netip.MustParseAddr("100.127.0.3")); found {
		t.Errorf("unused address has the name %q", name)
	}
}

func TestBadNames(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("a", 63)
	for _, name := range []string{
		"", ".", "*.example.com", "a..b", "-a.example", "a b", "a.example:443",
		long + "a.example", strings.Join([]string{long, long, long, long}, "."),
	} {
		_, err := dns.NewTable([]string{name})
		if !errors.Is(err, dns.ErrName) {
			t.Errorf("%q: got %v", name, err)
		}
	}
}

func TestRanges(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, 0xffff)
	for i := range 0xfffe {
		names = append(names, fmt.Sprintf("n%d.test", i))
	}

	table, err := dns.NewTable(names)
	if err != nil {
		t.Fatal(err)

		return
	}

	last, _ := table.Addresses(names[len(names)-1])
	if last.IPv4 != netip.MustParseAddr("100.127.255.254") {
		t.Errorf("last address is %s", last.IPv4)
	}

	_, err = dns.NewTable(append(names, "over.test"))
	if !errors.Is(err, dns.ErrTooMany) {
		t.Errorf("got %v", err)
	}
}

func packed(tb testing.TB, name string, kind uint16) []byte {
	tb.Helper()

	message := wire.NewMsg(name, kind)

	err := message.Pack()
	if err != nil {
		tb.Fatal(err)
	}

	return message.Data[wire.MsgPrefixSize:]
}

func onlyAllowed(t *testing.T, table *dns.Table, reply *wire.Msg) {
	t.Helper()

	for _, record := range reply.Answer {
		if _, ok := table.Addresses(record.Header().Name); !ok {
			t.Fatalf("answer for %q", record.Header().Name)
		}
	}
}

// exchange sends a query and then a sentinel, and reads replies until the
// sentinel's. No reply may hold a record for a name that the table lacks.
func exchange(t *testing.T, table *dns.Table, conn net.Conn, data, sentinel []byte) {
	t.Helper()

	for _, message := range [][]byte{data, sentinel} {
		_, err := conn.Write(message)
		if err != nil {
			t.Fatal(err)
		}
	}

	buffer := make([]byte, 4096)

	for {
		read, err := conn.Read(buffer[wire.MsgPrefixSize:])
		if err != nil {
			t.Fatal(err)
		}

		reply := new(wire.Msg)
		reply.Data = buffer[:wire.MsgPrefixSize+read]

		err = reply.Unpack()
		if err != nil {
			continue // A reply may echo a question that only the server can read.
		}

		onlyAllowed(t, table, reply)

		if reply.ID == binary.BigEndian.Uint16(sentinel) && len(reply.Answer) == 1 {
			return
		}
	}
}

// ask sends a query on a TCP connection and reads its answer.
func ask(conn net.Conn, message []byte) error {
	_ = conn.SetDeadline(time.Now().Add(timeout))

	_, err := conn.Write(message)
	if err != nil {
		return fmt.Errorf("write: %w", err)
	}

	length := make([]byte, wire.MsgPrefixSize)

	_, err = io.ReadFull(conn, length)
	if err != nil {
		return fmt.Errorf("read: %w", err)
	}

	_, err = io.CopyN(io.Discard, conn, int64(binary.BigEndian.Uint16(length)))
	if err != nil {
		return fmt.Errorf("read: %w", err)
	}

	return nil
}

func dialTCP(t *testing.T, address string) net.Conn {
	t.Helper()

	conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", address)
	if err != nil || conn == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

func TestTCPLimit(t *testing.T) {
	t.Parallel()

	_, address := start(t)
	message := wire.NewMsg(allowed+".", wire.TypeA)

	err := message.Pack()
	if err != nil {
		t.Fatal(err)
	}

	// An answer shows that the server has admitted the connection, which then
	// stays idle for longer than one that never sent a query.
	admitted := make([]net.Conn, 64)
	for i := range admitted {
		admitted[i] = dialTCP(t, address)

		err = ask(admitted[i], message.Data)
		if err != nil {
			t.Fatalf("connection %d: %v", i, err)
		}
	}

	// A query keeps the idle timeout out of it: a server that had admitted this
	// one would answer.
	err = ask(dialTCP(t, address), message.Data)
	if err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("over the limit: got %v, want a closed connection", err)
	}

	rcode, _ := query(t, "udp", address, wire.NewMsg(allowed+".", wire.TypeA))
	if rcode != wire.RcodeSuccess {
		t.Errorf("UDP: %s", wire.RcodeToString[rcode])
	}

	_ = admitted[0].Close()

	// The server sees the close a little later.
	deadline := time.Now().Add(timeout)
	for ask(dialTCP(t, address), message.Data) != nil {
		if time.Now().After(deadline) {
			t.Fatal("no answer after a connection closed")
		}

		<-time.After(10 * time.Millisecond)
	}

	// The free slot wasn't one that the idle timeout made.
	err = ask(admitted[1], message.Data)
	if err != nil {
		t.Errorf("an admitted connection: %v", err)
	}
}

// FuzzQuestion sends any bytes to the server and then a good query. The server
// must survive, and give an address only for an allowed name.
func FuzzQuestion(f *testing.F) {
	valid := packed(f, allowed+".", wire.TypeA)
	two := append(append([]byte(nil), valid...), valid[12:]...)
	binary.BigEndian.PutUint16(two[4:], 2)

	f.Add(valid)
	f.Add(packed(f, "example.com.", wire.TypeAAAA))
	f.Add(valid[:len(valid)-3])
	f.Add(two)
	f.Add([]byte{0, 1, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0xc0, 0x0c, 0, 1, 0, 1})

	table, address := start(f)
	last := packed(f, second+".", wire.TypeA)

	// One socket for all inputs: a new one each time fills the host's
	// connection tracking table, and then sending fails.
	conn, err := new(net.Dialer).DialContext(f.Context(), "udp", address)
	if err != nil {
		f.Fatal(err)

		return
	}

	f.Cleanup(func() { _ = conn.Close() })

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1024 {
			return
		}

		_ = conn.SetDeadline(time.Now().Add(timeout))

		sentinel := append([]byte(nil), last...)
		if len(data) >= 2 {
			// The two replies need different IDs.
			binary.BigEndian.PutUint16(sentinel, ^binary.BigEndian.Uint16(data))
		}

		exchange(t, table, conn, data, sentinel)
	})
}
