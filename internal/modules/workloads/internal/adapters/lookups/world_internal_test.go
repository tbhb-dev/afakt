// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package lookups

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"log/slog"
	"math"
	"net"
	"net/netip"
	"strings"
	"sync"
	"testing"

	"codeberg.org/miekg/dns"

	"go.tbhb.dev/afakt/internal/platform/egress"
)

const (
	typeA    = dns.TypeA
	typeAAAA = dns.TypeAAAA
)

// Addresses that the workload may and may not connect to.
func public4() netip.Addr  { return netip.MustParseAddr("93.184.216.34") }
func other4() netip.Addr   { return netip.MustParseAddr("93.184.216.35") }
func public6() netip.Addr  { return netip.MustParseAddr("2606:2800:220:1::1") }
func private4() netip.Addr { return netip.MustParseAddr("10.1.2.3") }

// check is the egress policy of a host without networks of its own.
func check(address netip.Addr) error {
	policy := egress.NewPolicy(func() ([]netip.Prefix, error) { return nil, nil })

	return policy.Check(netip.AddrPortFrom(address, 0))
}

// nameServer is a name server on loopback, over UDP and TCP on one port.
type nameServer struct {
	address netip.AddrPort

	mu    sync.Mutex
	asked []string // "name type transport"
	// zone says what a question gets. Nil, or a nil reply, is silence.
	zone func(question *dns.Msg, name string, kind uint16, tcp bool) []byte
}

func (s *nameServer) set(zone func(*dns.Msg, string, uint16, bool) []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.zone = zone
}

func (s *nameServer) questions() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]string(nil), s.asked...)
}

// reply records a question and returns what it gets.
func (s *nameServer) reply(data []byte, tcp bool) []byte {
	question := new(dns.Msg)

	question.Data = append(make([]byte, dns.MsgPrefixSize), data...)

	if question.Unpack() != nil || len(question.Question) != 1 {
		return nil
	}

	name := strings.ToLower(strings.TrimSuffix(question.Question[0].Header().Name, "."))
	kind := dns.RRToType(question.Question[0])
	transport := map[bool]string{false: "udp", true: "tcp"}[tcp]

	s.mu.Lock()
	s.asked = append(s.asked, name+" "+dns.TypeToString[kind]+" "+transport)
	zone := s.zone
	s.mu.Unlock()

	if zone == nil {
		return nil
	}

	return zone(question, name, kind, tcp)
}

func startServer(tb testing.TB) *nameServer {
	tb.Helper()

	var (
		config   net.ListenConfig
		packets  net.PacketConn
		listener net.Listener
		err      error
	)

	for range 100 { // The TCP port of the number that UDP got can be taken.
		packets, err = config.ListenPacket(tb.Context(), "udp", "127.0.0.1:0")
		if err != nil {
			continue
		}

		listener, err = config.Listen(tb.Context(), "tcp", packets.LocalAddr().String())
		if err == nil {
			break
		}

		_ = packets.Close()
	}

	if err != nil || packets == nil || listener == nil {
		panic(err) // nilaway doesn't see that tb.Fatal ends the test
	}

	server := &nameServer{
		address: netip.MustParseAddrPort(packets.LocalAddr().String()),
		mu:      sync.Mutex{}, asked: nil, zone: nil,
	}

	var serving sync.WaitGroup

	serving.Go(func() { server.serveUDP(packets) })
	serving.Go(func() { server.serveTCP(listener) })
	tb.Cleanup(func() {
		_ = packets.Close()
		_ = listener.Close()

		serving.Wait()
	})

	return server
}

func (s *nameServer) serveUDP(packets net.PacketConn) {
	data := make([]byte, 4096)

	for {
		count, from, err := packets.ReadFrom(data)
		if err != nil {
			return
		}

		if reply := s.reply(bytes.Clone(data[:count]), false); reply != nil {
			_, _ = packets.WriteTo(reply, from)
		}
	}
}

func (s *nameServer) serveTCP(listener net.Listener) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}

		s.serveConn(conn)
	}
}

// serveConn answers the one question of a connection, and closes it.
func (s *nameServer) serveConn(conn net.Conn) {
	defer func() { _ = conn.Close() }()

	var head [2]byte

	_, err := io.ReadFull(conn, head[:])
	if err != nil {
		return
	}

	query := make([]byte, binary.BigEndian.Uint16(head[:]))

	_, err = io.ReadFull(conn, query)
	if err != nil {
		return
	}

	reply := s.reply(query, true)
	if reply == nil {
		return
	}

	size := []byte{0, 0}
	if length := len(reply); length >= 0 && length <= math.MaxUint16 {
		binary.BigEndian.PutUint16(size, uint16(length))
	}

	_, _ = conn.Write(append(size, reply...))
}

// message packs a reply to a question.
func message(question *dns.Msg, rcode uint16, records ...dns.RR) []byte {
	reply := new(dns.Msg)
	reply.ID, reply.Response, reply.Rcode = question.ID, true, rcode
	reply.Question, reply.Answer = question.Question, records

	if reply.Pack() != nil {
		return nil
	}

	return reply.Data[dns.MsgPrefixSize:]
}

func header(name string, seconds uint32) dns.Header {
	return dns.Header{Name: name + ".", Class: dns.ClassINET, TTL: seconds}
}

// record is an A or an AAAA record, after its address.
func record(name string, seconds uint32, address netip.Addr) []dns.RR {
	if address.Is4() {
		return []dns.RR{&dns.A{Hdr: header(name, seconds), Addr: address}}
	}

	return []dns.RR{&dns.AAAA{Hdr: header(name, seconds), Addr: address}}
}

func alias(from, to string, seconds uint32) *dns.CNAME {
	return &dns.CNAME{Hdr: header(from, seconds), Target: to + "."}
}

// hosts is a zone of names with their addresses. Every other name doesn't exist.
func hosts(names map[string][]netip.Addr) func(*dns.Msg, string, uint16, bool) []byte {
	return func(question *dns.Msg, name string, kind uint16, _ bool) []byte {
		addresses, known := names[name]
		if !known {
			return message(question, dns.RcodeNameError)
		}

		var records []dns.RR

		for _, address := range addresses {
			if address.Is4() == (kind == typeA) {
				records = append(records, record(name, 300, address)...)
			}
		}

		return message(question, dns.RcodeSuccess, records...)
	}
}

func newLookups(tb testing.TB, servers ...netip.AddrPort) *Lookups {
	tb.Helper()

	return New(Config{Servers: servers, Check: check, Log: slog.New(slog.DiscardHandler)})
}

// query packs a query of the guest.
func query(tb testing.TB, name string, kind uint16) []byte {
	tb.Helper()

	made := dns.NewMsg(name, kind)
	if made == nil {
		panic("no such type") // nilaway doesn't see that tb.Fatal ends the test
	}

	made.ID, made.RecursionDesired = 7, true

	err := made.Pack()
	if err != nil {
		tb.Fatal(err)
	}

	return made.Data[dns.MsgPrefixSize:]
}

// said is what the guest gets for a query: the code, and each address.
func said(
	ctx context.Context,
	tb testing.TB,
	lookups *Lookups,
	name string,
	kind uint16,
) (uint16, []netip.Addr) {
	tb.Helper()

	got := lookups.Answer(ctx, query(tb, name, kind))

	reply := new(dns.Msg)

	reply.Data = append(make([]byte, dns.MsgPrefixSize), got...)

	err := reply.Unpack()
	if err != nil {
		tb.Fatal(err)
	}

	if reply.ID != 7 || !reply.Response {
		tb.Fatalf("got the reply %v", reply)
	}

	var addresses []netip.Addr

	for _, answer := range reply.Answer {
		switch typed := answer.(type) {
		case *dns.A:
			addresses = append(addresses, typed.Addr)
		case *dns.AAAA:
			addresses = append(addresses, typed.Addr)
		default:
			tb.Fatalf("got the record %v", answer)
		}
	}

	return reply.Rcode, addresses
}
