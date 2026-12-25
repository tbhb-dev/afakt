// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package dns

import (
	"context"
	"fmt"
	"io"
	"net"
	"sync"

	"codeberg.org/miekg/dns"
	"codeberg.org/miekg/dns/dnsutil"
)

// Address is where the guest's resolv.conf sends queries.
const Address = "127.0.0.53:53"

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

// Listen binds address over UDP and TCP and answers until Close. With port 0,
// both use the port that UDP gets. It serves at most 64 TCP connections at a
// time, and closes any more at once.
func Listen(ctx context.Context, address string, table *Table) (*Server, error) {
	var config net.ListenConfig

	packets, err := config.ListenPacket(ctx, "udp", address)
	if err != nil {
		return nil, fmt.Errorf("listen for DNS over UDP: %w", err)
	}

	listener, err := config.Listen(ctx, "tcp", packets.LocalAddr().String())
	if err != nil {
		_ = packets.Close()

		return nil, fmt.Errorf("listen for DNS over TCP: %w", err)
	}

	server := &Server{address: packets.LocalAddr(), udp: dns.NewServer(), tcp: dns.NewServer()}
	server.udp.PacketConn = packets
	slots := make(chan struct{}, maxTCPConns)
	server.tcp.Listener = &limitListener{Listener: listener, slots: slots}

	for _, transport := range []*dns.Server{server.udp, server.tcp} {
		started := make(chan struct{})
		transport.Handler = handler(table)
		transport.NotifyStartedFunc = func(context.Context) { close(started) }

		// With a socket already set, ListenAndServe returns only after Shutdown.
		go func() { _ = transport.ListenAndServe() }()

		<-started
	}

	return server, nil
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
			return nil, err //nolint:wrapcheck // the server looks for net.ErrClosed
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

	return c.Conn.Close() //nolint:wrapcheck // a Conn passes its errors through unchanged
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

func handler(table *Table) dns.HandlerFunc {
	return func(_ context.Context, writer dns.ResponseWriter, query *dns.Msg) {
		err := query.Unpack()
		if err != nil {
			return
		}

		reply := answer(table, query)

		err = reply.Pack()
		if err != nil {
			return
		}

		// A client that went away has nothing to be told.
		_, _ = io.Copy(writer, reply)
	}
}

// answer assigns an address pair on the first address query for a public name.
func answer(table *Table, query *dns.Msg) *dns.Msg {
	reply := dnsutil.SetReply(query)
	reply.RecursionAvailable = true

	if len(reply.Question) != 1 {
		reply.Rcode = dns.RcodeFormatError

		return reply
	}

	question := reply.Question[0]
	name := question.Header().Name

	canonical := normalize(name)
	if !table.queryable(canonical) {
		reply.Rcode = dns.RcodeNameError

		return reply
	}

	kind := dns.RRToType(question)
	if kind != dns.TypeA && kind != dns.TypeAAAA {
		return reply
	}

	addresses, err := table.assign(canonical)
	if err != nil {
		reply.Rcode = dns.RcodeServerFailure

		return reply
	}

	header := dns.Header{Name: name, Class: dns.ClassINET, TTL: ttl}

	switch kind {
	case dns.TypeA:
		reply.Answer = []dns.RR{&dns.A{Hdr: header, Addr: addresses.IPv4}}
	case dns.TypeAAAA:
		reply.Answer = []dns.RR{&dns.AAAA{Hdr: header, Addr: addresses.IPv6}}
	}

	return reply
}
