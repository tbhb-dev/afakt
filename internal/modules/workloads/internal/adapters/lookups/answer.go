// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package lookups

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"sync"
	"time"

	"codeberg.org/miekg/dns"

	"go.tbhb.dev/afakt/internal/platform/egress"
)

const (
	// headerSize is the fixed part of a DNS message.
	headerSize = 12
	// responseBit is set in the third byte of a DNS response.
	responseBit = 0x80
	// maxQuery is the most bytes of a query of the guest.
	maxQuery = 4096
	// answerTTL is the most seconds for which a program may keep an answer.
	answerTTL = 60
	// maxAnswering is the most queries of the guest that are answered at once.
	maxAnswering = 256
)

// Stream has the name lookups of the guest's programs.
type Stream interface {
	// Next waits for the next query. An error means that there are no more.
	Next() ([]byte, error)
	// Answer passes an answer back. It's safe for concurrent use.
	Answer(answer []byte) error
}

// Serve answers the queries of stream until it ends, and returns once each answer is on its way. It returns the
// error that ended the stream, or nil once ctx has ended.
func (l *Lookups) Serve(ctx context.Context, stream Stream) error {
	var answering sync.WaitGroup

	defer answering.Wait()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	slots := make(chan struct{}, maxAnswering)

	for {
		query, err := stream.Next()

		if ctx.Err() != nil {
			return nil
		}

		if err != nil {
			return fmt.Errorf("take the guest's lookups: %w", err)
		}

		select {
		case slots <- struct{}{}:
			answering.Go(func() {
				defer func() { <-slots }()

				if answer := l.Answer(ctx, query); answer != nil {
					_ = stream.Answer(answer) // A broken stream ends Next too.
				}
			})
		default:
			if len(query) >= headerSize && len(query) <= maxQuery && query[2]&responseBit == 0 {
				_ = stream.Answer(bare(query, dns.RcodeServerFailure))
			}
		}
	}
}

// Answer returns the answer to a query of the guest, or nil if the query has none. It returns within 4 seconds.
func (l *Lookups) Answer(ctx context.Context, query []byte) []byte {
	asked, refusal := parse(query)
	if asked == nil {
		return refusal
	}

	question := asked.Question[0]

	name := normalize(question.Header().Name)
	if !askable(name) {
		return reply(query, asked, dns.RcodeNameError, nil)
	}

	got, err := l.lookup(ctx, name)

	switch {
	case errors.Is(err, errNoName), errors.Is(err, egress.ErrDenied):
		return reply(query, asked, dns.RcodeNameError, nil)
	case err != nil:
		return reply(query, asked, dns.RcodeServerFailure, nil)
	}

	return reply(
		query,
		asked,
		dns.RcodeSuccess,
		records(question.Header().Name, dns.RRToType(question), got),
	)
}

// parse reads a query of the guest with one question, and nothing after it. For any other one it returns the answer
// that it gets, which can be none.
func parse(query []byte) (*dns.Msg, []byte) {
	if len(query) < headerSize || len(query) > maxQuery {
		return nil, nil
	}

	asked := new(dns.Msg)

	asked.Data = append(make([]byte, dns.MsgPrefixSize), query...)
	asked.Options = dns.MsgOptionUnpackQuestion

	err := asked.Unpack()

	switch {
	case err != nil:
		return nil, bare(query, dns.RcodeFormatError)
	case asked.Response:
		return nil, nil
	case asked.Opcode != dns.OpcodeQuery:
		return nil, bare(query, dns.RcodeNotImplemented)
	case len(asked.Question) != 1 || asked.Question[0].Header().Class != dns.ClassINET:
		return nil, bare(query, dns.RcodeFormatError)
	}

	return asked, nil
}

// records has the virtual address of the asked type, if the name has a real one of it. Other types have none.
func records(name string, kind uint16, got found) []dns.RR {
	four, sixteen := virtualAddresses(got.number)
	header := dns.Header{
		Name:  name,
		Class: dns.ClassINET,
		TTL:   uint32(max(min(got.left/time.Second, answerTTL), 1)),
	}

	switch {
	case kind == dns.TypeA && slices.ContainsFunc(got.addresses, netip.Addr.Is4):
		return []dns.RR{&dns.A{Hdr: header, Addr: four}}
	case kind == dns.TypeAAAA && slices.ContainsFunc(got.addresses, netip.Addr.Is6):
		return []dns.RR{&dns.AAAA{Hdr: header, Addr: sixteen}}
	}

	return nil
}

// reply is an answer with the question of the query.
func reply(query []byte, asked *dns.Msg, rcode uint16, answers []dns.RR) []byte {
	made := new(dns.Msg)
	made.ID, made.Response, made.Rcode = asked.ID, true, rcode
	made.RecursionDesired, made.RecursionAvailable = asked.RecursionDesired, true
	made.Question, made.Answer = asked.Question, answers

	err := made.Pack()
	if err != nil {
		return bare(query, dns.RcodeServerFailure)
	}

	return made.Data[dns.MsgPrefixSize:]
}

// bare is an answer of a header only, for a query of at least that.
func bare(query []byte, rcode uint16) []byte {
	const response, recursionAvailable = 0x8000, 0x0080

	made := make([]byte, headerSize)
	copy(made, query[:2]) // the ID
	binary.BigEndian.PutUint16(made[2:], response|recursionAvailable|rcode)

	return made
}
