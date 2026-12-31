// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package dns

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"math"
	"net"
	"sync"

	"codeberg.org/miekg/dns"
	"codeberg.org/miekg/dns/dnsutil"
)

// Address is where the guest's resolv.conf sends queries.
const Address = "127.0.0.53:53"

// Ask has the host answer a query. It returns a whole DNS message with the query's ID.
type Ask func(ctx context.Context, query []byte) ([]byte, error)

// The addresses don't change while the guest runs.
const ttl = 60

// maxTCPConns keeps programs from using up the file descriptors of the process
// that serves the names.
const maxTCPConns = 64

// Server answers queries over UDP and TCP from a Table.
type Server struct {
	address  net.Addr
	udp, tcp *dns.Server
}

// Serve answers queries on packets and listener until Close: for the names of
// table itself, and for every other name with what ask returns. It serves at
// most 64 TCP connections at a time, and closes any more at once.
func Serve(packets net.PacketConn, listener net.Listener, table *Table, ask Ask) *Server {
	server := &Server{address: packets.LocalAddr(), udp: dns.NewServer(), tcp: dns.NewServer()}
	server.udp.PacketConn = packets
	slots := make(chan struct{}, maxTCPConns)
	server.tcp.Listener = &limitListener{Listener: listener, slots: slots}

	for _, transport := range []*dns.Server{server.udp, server.tcp} {
		started := make(chan struct{})
		transport.Handler = handler(table, ask)
		transport.NotifyStartedFunc = func(context.Context) { close(started) }

		// With a socket already set, ListenAndServe returns only after Shutdown.
		go func() { _ = transport.ListenAndServe() }()

		<-started
	}

	return server
}

// limitListener closes each connection that has no free slot.
type limitListener struct {
	net.Listener

	slots chan struct{}
}

// Accept returns the next connection that gets a slot.
func (l *limitListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}

		select {
		case l.slots <- struct{}{}:
			return &slotConn{Conn: conn, free: sync.OnceFunc(func() { <-l.slots })}, nil
		default:
			_ = conn.Close()
		}
	}
}

// slotConn is a connection that has its slot until its first Close.
type slotConn struct {
	net.Conn

	free func()
}

// Close closes the connection and frees its slot.
func (c *slotConn) Close() error {
	defer c.free()

	return c.Conn.Close()
}

// Addr returns the address that the server listens on.
func (s *Server) Addr() net.Addr {
	return s.address
}

// Close stops the server and closes its sockets.
func (s *Server) Close() {
	s.udp.Shutdown(context.Background())
	s.tcp.Shutdown(context.Background())
}

func handler(table *Table, ask Ask) dns.HandlerFunc {
	return func(ctx context.Context, writer dns.ResponseWriter, query *dns.Msg) {
		err := query.Unpack()
		if err != nil {
			return
		}

		reply := respond(ctx, table, ask, query)
		if reply == nil {
			return
		}

		// A client that went away has nothing to be told.
		_, _ = io.Copy(writer, reply)
	}
}

// respond answers a query from the table, or passes the whole of it to the host.
func respond(ctx context.Context, table *Table, ask Ask, query *dns.Msg) *dns.Msg {
	if len(query.Question) != 1 {
		return packed(failed(query, dns.RcodeFormatError))
	}

	name := normalize(query.Question[0].Header().Name)
	if table.own(name) {
		return packed(answer(table, query))
	}

	// The reply takes the query's place in its buffer, so the host gets a copy.
	answered, err := ask(ctx, bytes.Clone(query.Data[dns.MsgPrefixSize:]))
	if err != nil {
		return packed(failed(query, dns.RcodeServerFailure))
	}

	size := len(answered)
	if size < 0 || size > math.MaxUint16 {
		return packed(failed(query, dns.RcodeServerFailure))
	}

	reply := new(dns.Msg)
	reply.Data = binary.BigEndian.AppendUint16(nil, uint16(size))
	reply.Data = append(reply.Data, answered...)

	return reply
}

func packed(reply *dns.Msg) *dns.Msg {
	err := reply.Pack()
	if err != nil {
		return nil
	}

	return reply
}

func failed(query *dns.Msg, rcode uint16) *dns.Msg {
	reply := dnsutil.SetReply(query)
	reply.RecursionAvailable = true
	reply.Rcode = rcode

	return reply
}

// answer gives a name of the table its addresses, and says that no other name
// of the guest's own exists.
func answer(table *Table, query *dns.Msg) *dns.Msg {
	reply := failed(query, dns.RcodeSuccess)
	question := reply.Question[0]
	name := question.Header().Name

	addresses, known := table.Addresses(name)
	if !known {
		reply.Rcode = dns.RcodeNameError

		return reply
	}

	header := dns.Header{Name: name, Class: dns.ClassINET, TTL: ttl}

	switch dns.RRToType(question) {
	case dns.TypeA:
		reply.Answer = []dns.RR{&dns.A{Hdr: header, Addr: addresses.IPv4}}
	case dns.TypeAAAA:
		reply.Answer = []dns.RR{&dns.AAAA{Hdr: header, Addr: addresses.IPv6}}
	}

	return reply
}
