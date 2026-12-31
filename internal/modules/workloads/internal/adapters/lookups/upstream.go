// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package lookups

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"

	"codeberg.org/miekg/dns"
)

const (
	// udpSize is the most bytes of an answer over UDP that a query allows.
	udpSize = 1232
	// maxMessage is the most bytes of an answer over TCP.
	maxMessage = 16 << 10
	// maxRecords is the most records in the answer section.
	maxRecords = 100
	// maxAliases is the most names that lead from one to the next.
	maxAliases = 16
	// minAttempts is how often a question is asked at least, while there's time.
	minAttempts = 2
	// minShare is the least time of one attempt, while that much is left.
	minShare = time.Second
)

var (
	errLarge  = errors.New("the name server sent too much")
	errBroken = errors.New("the name server sent a broken message")
	errAlias  = errors.New("the name server sent a loop of names, or too long a chain")
	errStatus = errors.New("the name server didn't answer the question")
)

// answer is what a name server says about a name.
type answer struct {
	addresses []netip.Addr // those of the name, at the end of its aliases
	all       []netip.Addr // every address in the answer, each of which gets checked
	ttl       time.Duration
}

// ask asks for both kinds of address. It returns errNoName for a name that doesn't exist, and errServers if no
// server says what's there.
func ask(ctx context.Context, servers []netip.AddrPort, name string) (answer, error) {
	var (
		four, sixteen    answer
		failed4, failed6 error
		asking           sync.WaitGroup
		none, joined     answer
	)

	asking.Go(func() { four, failed4 = askOne(ctx, servers, name, dns.TypeA) })
	asking.Go(func() { sixteen, failed6 = askOne(ctx, servers, name, dns.TypeAAAA) })
	asking.Wait()

	for _, got := range []answer{four, sixteen} { // IPv4 first: more hosts reach it.
		joined.all = append(joined.all, got.all...)

		if len(got.addresses) > 0 {
			if len(joined.addresses) == 0 || got.ttl < joined.ttl {
				joined.ttl = got.ttl
			}

			joined.addresses = append(joined.addresses, got.addresses...)
		}
	}

	switch {
	case len(joined.all) > 0:
		return joined, nil
	case errors.Is(failed4, errNoName) || errors.Is(failed6, errNoName):
		return none, errNoName
	case failed4 != nil:
		return none, fmt.Errorf("%w: %w", errServers, failed4)
	case failed6 != nil:
		return none, fmt.Errorf("%w: %w", errServers, failed6)
	}

	return joined, nil // The name exists, and has no address.
}

// askOne asks one server after the other for one type, and each again while time is left. Each attempt has a share
// of that time.
func askOne(
	ctx context.Context, servers []netip.AddrPort, name string, kind uint16,
) (answer, error) {
	if len(servers) == 0 {
		return answer{}, errServers
	}

	deadline, _ := ctx.Deadline()
	attempts := max(len(servers), minAttempts)
	failure := errServers

	for attempt := range attempts {
		left := time.Until(deadline)
		share := max(left/time.Duration(attempts-attempt), min(left, minShare))

		within, cancel := context.WithTimeout(ctx, share)
		got, err := exchange(within, servers[attempt%len(servers)], name, kind)

		cancel()

		if err == nil || errors.Is(err, errNoName) {
			return got, err
		}

		failure = err

		if ctx.Err() != nil {
			break
		}
	}

	return answer{}, failure
}

// exchange asks one server over UDP, and over TCP if the answer doesn't fit.
func exchange(
	ctx context.Context, server netip.AddrPort, name string, kind uint16,
) (answer, error) {
	query := dns.NewMsg(name+".", kind)
	if query == nil {
		return answer{}, errStatus
	}

	query.ID, query.RecursionDesired, query.UDPSize = dns.ID(), true, udpSize

	err := query.Pack()
	if err != nil {
		return answer{}, fmt.Errorf("pack the query: %w", err)
	}

	sent := query.Data[dns.MsgPrefixSize:]

	got, err := overUDP(ctx, server, sent)
	if err == nil && truncated(got) {
		got, err = overTCP(ctx, server, sent)
	}

	if err != nil {
		return answer{}, err
	}

	return read(got, sent, name, kind)
}

// truncated reports whether an answer has the flag that says to ask over TCP.
func truncated(message []byte) bool {
	const flag = 0x02

	return message[2]&flag != 0
}

// dial connects to a name server. The end of ctx closes the connection, which ends what waits on it.
func dial(ctx context.Context, network string, server netip.AddrPort) (net.Conn, func(), error) {
	//nolint:forbidigo // A workload's own lookups, which have no faults to report.
	conn, err := new(net.Dialer).DialContext(ctx, network, server.String())
	if err != nil {
		return nil, nil, fmt.Errorf("connect to the name server: %w", err)
	}

	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })

	return conn, func() {
		stop()

		_ = conn.Close()
	}, nil
}

// overUDP returns the answer with the query's ID, of at least a header's length.
func overUDP(ctx context.Context, server netip.AddrPort, query []byte) ([]byte, error) {
	conn, done, err := dial(ctx, "udp", server)
	if err != nil {
		return nil, err
	}

	defer done()

	_, err = conn.Write(query)
	if err != nil {
		return nil, fmt.Errorf("ask the name server: %w", err)
	}

	data := make([]byte, udpSize+1)

	for {
		count, err := conn.Read(data)
		if err != nil {
			return nil, fmt.Errorf("hear from the name server: %w", err)
		}

		// Anybody can send a datagram, so one with another ID doesn't end the wait.
		if count < headerSize || [2]byte(data) != [2]byte(query) {
			continue
		}

		if count > udpSize {
			return nil, errLarge
		}

		return data[:count], nil
	}
}

func overTCP(ctx context.Context, server netip.AddrPort, query []byte) ([]byte, error) {
	conn, done, err := dial(ctx, "tcp", server)
	if err != nil {
		return nil, err
	}

	defer done()

	size := len(query)
	if size < 0 || size > maxMessage {
		return nil, errLarge
	}

	framed := binary.BigEndian.AppendUint16(nil, uint16(size))

	_, err = conn.Write(append(framed, query...))
	if err != nil {
		return nil, fmt.Errorf("ask the name server: %w", err)
	}

	return readFrame(conn)
}

// readFrame reads one message with its length, and takes none that's too long or too short.
func readFrame(from io.Reader) ([]byte, error) {
	var head [2]byte

	_, err := io.ReadFull(from, head[:])
	if err != nil {
		return nil, fmt.Errorf("hear from the name server: %w", err)
	}

	size := int(binary.BigEndian.Uint16(head[:]))

	switch {
	case size > maxMessage:
		return nil, errLarge
	case size < headerSize:
		return nil, errBroken
	}

	data := make([]byte, size)

	_, err = io.ReadFull(from, data)
	if err != nil {
		return nil, fmt.Errorf("hear from the name server: %w", err)
	}

	return data, nil
}

// read reads the answer section of a name server's message, and nothing after it.
func read(message, query []byte, name string, kind uint16) (answer, error) {
	got := new(dns.Msg)

	got.Data = append(make([]byte, dns.MsgPrefixSize), message...)
	got.Options = dns.MsgOptionUnpackAnswer

	err := got.Unpack()
	if err != nil {
		return answer{}, fmt.Errorf("%w: %w", errBroken, err)
	}

	switch {
	case !got.Response || got.ID != binary.BigEndian.Uint16(query) || len(got.Question) != 1 ||
		dns.RRToType(got.Question[0]) != kind || normalize(got.Question[0].Header().Name) != name:
		return answer{}, errBroken
	case got.Rcode == dns.RcodeNameError:
		return answer{}, errNoName
	case got.Rcode != dns.RcodeSuccess:
		return answer{}, errStatus
	case len(got.Answer) > maxRecords:
		return answer{}, errLarge
	}

	return addresses(got.Answer, name, kind)
}

// addresses follows the aliases from name, and collects what's there.
func addresses(records []dns.RR, name string, kind uint16) (answer, error) {
	end, seconds, err := follow(records, name+".")
	if err != nil {
		return answer{}, err
	}

	var got answer

	for _, record := range records {
		address, found := addressOf(record)
		if !found {
			continue
		}

		if !address.IsValid() {
			return answer{}, errBroken
		}

		got.all = append(got.all, address)

		if dns.RRToType(record) == kind && strings.ToLower(record.Header().Name) == end {
			got.addresses = append(got.addresses, address)
			seconds = min(seconds, record.Header().TTL)
		}
	}

	got.ttl = time.Duration(seconds) * time.Second

	return got, nil
}

// follow returns the name at the end of the aliases from start, and the seconds for which that holds.
func follow(records []dns.RR, start string) (string, uint32, error) {
	aliases := map[string]*dns.CNAME{}

	for _, record := range records {
		if alias, ok := record.(*dns.CNAME); ok {
			aliases[strings.ToLower(alias.Header().Name)] = alias
		}
	}

	end := start
	seen := map[string]bool{end: true}
	seconds := uint32(maxKept / time.Second)

	for alias := aliases[end]; alias != nil; alias = aliases[end] {
		end = strings.ToLower(alias.Target)
		if seen[end] || len(seen) > maxAliases {
			return "", 0, errAlias
		}

		seen[end] = true
		seconds = min(seconds, alias.Header().TTL)
	}

	return end, seconds, nil
}

func addressOf(record dns.RR) (netip.Addr, bool) {
	switch typed := record.(type) {
	case *dns.A:
		return typed.Addr, true
	case *dns.AAAA:
		return typed.Addr, true
	}

	return netip.Addr{}, false
}
