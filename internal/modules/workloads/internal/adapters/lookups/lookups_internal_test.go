// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package lookups

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"codeberg.org/miekg/dns"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/platform/egress"
)

const (
	site = "example.test"
	// first4 is the IPv4 address of the first name of a boot.
	first4 = "100.127.1.0"
	// first6 is its IPv6 address.
	first6 = "fd61:6661:6b74::100"
)

// lookedUp is a name with both kinds of address, among others, after the guest has looked it up.
func lookedUp(t *testing.T) (*nameServer, *Lookups) {
	t.Helper()

	server := startServer(t)
	server.set(hosts(map[string][]netip.Addr{
		site: {public4(), public6()}, "four.test": {other4()}, "empty.test": {},
	}))
	lookups := newLookups(t, server.address)

	for kind, want := range map[uint16]string{typeA: first4, typeAAAA: first6} {
		rcode, got := said(t.Context(), t, lookups, "Example.TEST.", kind)
		if rcode != dns.RcodeSuccess ||
			!slices.Equal(got, []netip.Addr{netip.MustParseAddr(want)}) {
			t.Fatalf("%d: %d %v", kind, rcode, got)
		}
	}

	return server, lookups
}

// A name gets virtual addresses of the kinds that it has, the proxy keeps the real ones, and a connection gets those
// without a second question.
func TestLookUpAName(t *testing.T) {
	t.Parallel()

	server, lookups := lookedUp(t)
	asked := len(server.questions())

	got, err := lookups.LookupNetIP(t.Context(), "ip", "example.test.")
	if err != nil || !slices.Equal(got, []netip.Addr{public4(), public6()}) ||
		len(server.questions()) != asked {
		t.Fatalf("%v, %v, after %q", got, err, server.questions()[asked:])
	}

	// A name without an address of the asked kind, one without any, and a type that isn't an address's.
	for name, kind := range map[string]uint16{
		"four.test.": typeAAAA, "empty.test.": typeA, site + ".": dns.TypeMX,
	} {
		rcode, none := said(t.Context(), t, lookups, name, kind)
		if rcode != dns.RcodeSuccess || len(none) != 0 {
			t.Errorf("%s: %d %v", name, rcode, none)
		}
	}

	_, err = lookups.LookupNetIP(t.Context(), "ip", "empty.test")
	if !errors.Is(err, errNoName) {
		t.Errorf("a name without an address: %v", err)
	}
}

// Both virtual addresses lead back to the name, and no other address does.
func TestNameOfAVirtualAddress(t *testing.T) {
	t.Parallel()

	_, lookups := lookedUp(t)

	for _, virtual := range []string{first4, "::ffff:" + first4, first6} {
		name, found := lookups.Name(netip.MustParseAddr(virtual))
		if !found || name != site {
			t.Errorf("%s: %q, %t", virtual, name, found)
		}
	}

	for _, unknown := range []string{
		"100.127.0.1", "100.127.1.1", "100.126.1.0", "fd61:6661:6b75::100",
	} {
		if name, found := lookups.Name(netip.MustParseAddr(unknown)); found {
			t.Errorf("%s has the name %q", unknown, name)
		}
	}
}

// A name that doesn't exist fails at the lookup, whatever the type.
func TestNoSuchName(t *testing.T) {
	t.Parallel()

	server := startServer(t)
	server.set(hosts(nil))
	lookups := newLookups(t, server.address)

	for _, kind := range []uint16{typeA, typeAAAA, dns.TypeTXT} {
		rcode, got := said(t.Context(), t, lookups, "missing.test.", kind)
		if rcode != dns.RcodeNameError || len(got) != 0 {
			t.Errorf("%d: %d %v", kind, rcode, got)
		}
	}

	_, err := lookups.LookupNetIP(t.Context(), "ip", "missing.test")
	if !errors.Is(err, errNoName) {
		t.Errorf("a connection: %v", err)
	}
}

// Names of afakt, of the computer, of its link, and what isn't a name never leave the host.
func TestLocalNamesStay(t *testing.T) {
	t.Parallel()

	server := startServer(t)
	server.set(hosts(nil))
	lookups := newLookups(t, server.address)

	for _, name := range []string{
		"afakt.internal", "secret.afakt.internal", "localhost", "a.localhost", "printer.local", "local",
		"a b.test", strings.Repeat("a.", 127) + "test",
	} {
		_, err := lookups.LookupNetIP(t.Context(), "ip", name)
		if !errors.Is(err, errNoName) {
			t.Errorf("%q: %v", name, err)
		}
	}

	for _, name := range []string{"secret.afakt.internal.", "printer.local.", "."} {
		rcode, _ := said(t.Context(), t, lookups, name, typeA)
		if rcode != dns.RcodeNameError {
			t.Errorf("%q: %d", name, rcode)
		}
	}

	if asked := server.questions(); len(asked) != 0 {
		t.Errorf("the name server heard %q", asked)
	}
}

// refusedAddresses are one of each kind that a workload may not connect to.
func refusedAddresses() []netip.Addr {
	given := []string{
		"10.0.0.1", "127.0.0.1", "169.254.169.254", "192.168.1.1", first4, "0.0.0.0",
		"::1", "fe80::1", "fd00::1", first6, "::ffff:10.0.0.1", "64:ff9b::a00:1",
	}
	made := make([]netip.Addr, 0, len(given))

	for _, address := range given {
		made = append(made, netip.MustParseAddr(address))
	}

	return made
}

// poisoned is a zone whose answers have the good addresses, and the bad one at place among them, under owner.
func poisoned(
	good []netip.Addr, bad netip.Addr, owner string, place int,
) func(*dns.Msg, string, uint16, bool) []byte {
	return func(question *dns.Msg, name string, kind uint16, _ bool) []byte {
		var records []dns.RR

		for index := range len(good) + 1 {
			if index == place && bad.Is4() == (kind == typeA) {
				records = append(records, record(owner, 300, bad)...)
			}

			if index < len(good) && good[index].Is4() == (kind == typeA) {
				records = append(records, record(name, 300, good[index])...)
			}
		}

		return message(question, dns.RcodeSuccess, records...)
	}
}

// One refused address anywhere in an answer refuses the name: among good ones, in either type, or in a record of
// another name. No connection gets any address of it.
func TestOneRefusedAddressRefusesTheName(t *testing.T) {
	t.Parallel()

	server := startServer(t)

	rapid.Check(t, func(run *rapid.T) {
		bad := rapid.SampledFrom(refusedAddresses()).Draw(run, "refused address")
		good := rapid.SliceOfN(rapid.SampledFrom([]netip.Addr{public4(), other4(), public6()}), 0, 3).
			Draw(run, "good ones")
		owner := rapid.SampledFrom([]string{site, "elsewhere.test"}).Draw(run, "owner")
		kind := rapid.SampledFrom([]uint16{typeA, typeAAAA, dns.TypeHTTPS}).Draw(run, "type")

		server.set(poisoned(good, bad, owner, rapid.IntRange(0, len(good)).Draw(run, "place")))
		assertRefused(t, run, newLookups(t, server.address), kind)
	})
}

// assertRefused fails if the guest or a connection gets anything of the site.
func assertRefused(t *testing.T, run *rapid.T, lookups *Lookups, kind uint16) {
	t.Helper()

	rcode, got := said(t.Context(), t, lookups, site+".", kind)
	if rcode != dns.RcodeNameError || len(got) != 0 {
		run.Fatalf("got %d %v", rcode, got)
	}

	kept, err := lookups.LookupNetIP(t.Context(), "ip", site)
	if !errors.Is(err, egress.ErrDenied) || len(kept) != 0 {
		run.Fatalf("a connection got %v, %v", kept, err)
	}

	if name, found := lookups.Name(netip.MustParseAddr(first4)); found {
		run.Fatalf("%q got virtual addresses", name)
	}
}

// The guest never gets a real address, and each name's virtual ones are its own.
func TestOnlyVirtualAddresses(t *testing.T) {
	t.Parallel()

	server := startServer(t)
	server.set(func(question *dns.Msg, name string, kind uint16, _ bool) []byte {
		address := public4()
		if kind == typeAAAA {
			address = public6()
		}

		return message(question, dns.RcodeSuccess, record(name, 300, address)...)
	})
	lookups := newLookups(t, server.address)
	seen := map[netip.Addr]string{}

	rapid.Check(t, func(run *rapid.T) {
		name := rapid.StringMatching(`[a-c]{1,3}\.test`).Draw(run, "name")
		kind := rapid.SampledFrom([]uint16{typeA, typeAAAA}).Draw(run, "type")

		rcode, got := said(t.Context(), t, lookups, name+".", kind)
		if rcode != dns.RcodeSuccess || len(got) != 1 || got[0] == public4() ||
			got[0] == public6() {
			run.Fatalf("%s: %d %v", name, rcode, got)
		}

		if other, taken := seen[got[0]]; taken && other != name {
			run.Fatalf("%s is %q and %q", got[0], other, name)
		}

		seen[got[0]] = name

		if back, _ := lookups.Name(got[0]); back != name {
			run.Fatalf("%s: %q, want %q", got[0], back, name)
		}
	})
}

// clock is a time that a test moves.
type clock struct {
	guard sync.Mutex
	now   time.Time
}

func (c *clock) read() time.Time {
	c.guard.Lock()
	defer c.guard.Unlock()

	return c.now
}

func (c *clock) pass(by time.Duration) {
	c.guard.Lock()
	defer c.guard.Unlock()

	c.now = c.now.Add(by)
}

// A kept answer is good for its time to live, between 30 s and an hour. After that, the name servers are asked again,
// with the same check: a name that has turned private gets nothing, and keeps its virtual addresses.
func TestKeptAnswersEnd(t *testing.T) {
	t.Parallel()

	for seconds, kept := range map[uint32]time.Duration{
		0: 30 * time.Second, 90: 90 * time.Second, 1 << 30: time.Hour,
	} {
		t.Run(kept.String(), func(t *testing.T) {
			t.Parallel()

			server := startServer(t)
			lookups := newLookups(t, server.address)
			passing := &clock{guard: sync.Mutex{}, now: time.Unix(1000, 0)}
			lookups.now = passing.read

			got := keptFor(t, server, lookups, passing, seconds, kept)
			turns(t, server, lookups, got)

			// A name that's gone has no real address anymore.
			passing.pass(2 * time.Hour)
			server.set(hosts(nil))

			_, err := lookups.LookupNetIP(t.Context(), "ip", site)
			if !errors.Is(err, errNoName) {
				t.Fatalf("gone: %v", err)
			}
		})
	}
}

// keptFor looks the site up, and checks that its answer is kept for just so long. It returns the virtual address.
func keptFor(
	t *testing.T, server *nameServer, lookups *Lookups, passing *clock,
	seconds uint32, kept time.Duration,
) []netip.Addr {
	t.Helper()

	server.set(func(question *dns.Msg, name string, kind uint16, _ bool) []byte {
		if kind != typeA {
			return message(question, dns.RcodeSuccess)
		}

		return message(question, dns.RcodeSuccess, record(name, seconds, public4())...)
	})

	_, virtual := said(t.Context(), t, lookups, site+".", typeA)
	before := len(server.questions())

	passing.pass(kept - time.Second)

	got, err := lookups.LookupNetIP(t.Context(), "ip", site)
	if err != nil || !slices.Equal(got, []netip.Addr{public4()}) ||
		len(server.questions()) != before {
		t.Fatalf("before its end: %v, %v", got, err)
	}

	passing.pass(time.Second)

	return virtual
}

// turns has the site's address turn private, which gets nothing, and then public again.
func turns(t *testing.T, server *nameServer, lookups *Lookups, virtual []netip.Addr) {
	t.Helper()

	server.set(hosts(map[string][]netip.Addr{site: {private4()}}))

	got, err := lookups.LookupNetIP(t.Context(), "ip", site)
	if !errors.Is(err, egress.ErrDenied) || len(got) != 0 {
		t.Fatalf("turned private: %v, %v", got, err)
	}

	server.set(hosts(map[string][]netip.Addr{site: {other4()}}))

	_, again := said(t.Context(), t, lookups, site+".", typeA)
	got, err = lookups.LookupNetIP(t.Context(), "ip", site)

	if err != nil || !slices.Equal(got, []netip.Addr{other4()}) || !slices.Equal(again, virtual) {
		t.Fatalf("turned public: %v, %v, %v", got, again, err)
	}
}

// somebody is a zone in which each name that starts with "no" doesn't exist, and every other one has an address.
func somebody(question *dns.Msg, name string, kind uint16, _ bool) []byte {
	switch {
	case strings.HasPrefix(name, "no"):
		return message(question, dns.RcodeNameError)
	case kind != typeA:
		return message(question, dns.RcodeSuccess)
	}

	return message(question, dns.RcodeSuccess, record(name, 300, public4())...)
}

// A boot has at most so many names. A new one over that gets SERVFAIL, and the known ones go on working. A name that
// doesn't exist takes no place.
func TestNameLimit(t *testing.T) {
	t.Parallel()

	server := startServer(t)
	server.set(somebody)

	rapid.Check(t, func(run *rapid.T) {
		lookups := newLookups(t, server.address)
		lookups.maxNames = rapid.IntRange(1, 4).Draw(run, "limit")
		known := map[string]bool{}

		for _, name := range rapid.SliceOfN(rapid.StringMatching(`(no|)[a-h]\.test`), 1, 16).
			Draw(run, "names") {
			rcode, got := said(t.Context(), t, lookups, name+".", typeA)
			want, addresses := limited(name, known, lookups.maxNames)

			if rcode != want || len(got) != addresses {
				run.Fatalf("%s: got %d %v, want %d", name, rcode, got, want)
			}
		}
	})
}

// limited is the code and the count of addresses that a name gets, after those of known.
func limited(name string, known map[string]bool, limit int) (uint16, int) {
	switch {
	case strings.HasPrefix(name, "no"):
		return dns.RcodeNameError, 0
	case known[name] || len(known) < limit:
		known[name] = true

		return dns.RcodeSuccess, 1
	}

	return dns.RcodeServerFailure, 0
}

// A silent name server gets the program SERVFAIL within 4 seconds, and so does a host without one.
func TestSilentNameServer(t *testing.T) {
	t.Parallel()

	server := startServer(t)

	for name, servers := range map[string][]netip.AddrPort{
		"one": {server.address}, "none": nil, "a closed port": {netip.MustParseAddrPort("127.0.0.1:1")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			lookups := newLookups(t, servers...)
			began := time.Now()

			rcode, got := said(t.Context(), t, lookups, name[:1]+".test.", typeA)
			if rcode != dns.RcodeServerFailure || len(got) != 0 ||
				time.Since(began) >= 4*time.Second {
				t.Errorf("%d %v after %s", rcode, got, time.Since(began))
			}
		})
	}
}

// The next server answers for one that's silent or fails, and new servers count from then on.
func TestTheNextServer(t *testing.T) {
	t.Parallel()

	silent, failing, good := startServer(t), startServer(t), startServer(t)
	failing.set(func(question *dns.Msg, _ string, _ uint16, _ bool) []byte {
		return message(question, dns.RcodeServerFailure)
	})
	good.set(hosts(map[string][]netip.Addr{site: {public4()}, "new.test": {public4()}}))

	lookups := newLookups(t, silent.address, failing.address, good.address)
	lookups.limit = 3 * time.Second

	rcode, got := said(t.Context(), t, lookups, site+".", typeA)
	if rcode != dns.RcodeSuccess || len(got) != 1 {
		t.Fatalf("%d %v", rcode, got)
	}

	lookups.SetServers([]netip.AddrPort{good.address})

	before := len(silent.questions())

	rcode, _ = said(t.Context(), t, lookups, "new.test.", typeA)
	if rcode != dns.RcodeSuccess || len(silent.questions()) != before {
		t.Errorf(
			"after new servers: %d, and the old one heard %q",
			rcode,
			silent.questions()[before:],
		)
	}

	lookups.SetServers(slices.Repeat([]netip.AddrPort{good.address}, maxServers+1))

	if len(lookups.servers) != maxServers {
		t.Errorf("kept %d servers", len(lookups.servers))
	}
}

// One type of address is enough, if the server gives no answer for the other.
func TestOneTypeFails(t *testing.T) {
	t.Parallel()

	server := startServer(t)
	server.set(func(question *dns.Msg, name string, kind uint16, _ bool) []byte {
		switch {
		case kind == typeAAAA:
			return message(question, dns.RcodeServerFailure)
		case name == site:
			return message(question, dns.RcodeSuccess, record(name, 300, public4())...)
		}

		return message(question, dns.RcodeSuccess)
	})
	lookups := newLookups(t, server.address)

	rcode, got := said(t.Context(), t, lookups, site+".", typeA)
	if rcode != dns.RcodeSuccess || len(got) != 1 {
		t.Errorf("%d %v", rcode, got)
	}

	// Nothing says that this one has no address.
	rcode, _ = said(t.Context(), t, lookups, "unsure.test.", typeA)
	if rcode != dns.RcodeServerFailure {
		t.Errorf("unsure: %d", rcode)
	}
}

// Everyone who asks for a name while it waits gets the one answer, from one pair of questions.
func TestOneQuestionForAName(t *testing.T) {
	t.Parallel()

	server := startServer(t)
	release := make(chan struct{})

	server.set(func(question *dns.Msg, name string, kind uint16, _ bool) []byte {
		<-release

		if kind != typeA {
			return message(question, dns.RcodeSuccess)
		}

		return message(question, dns.RcodeSuccess, record(name, 300, public4())...)
	})
	lookups := newLookups(t, server.address)

	var asking sync.WaitGroup

	for range 8 {
		asking.Go(func() {
			addresses, err := lookups.LookupNetIP(context.Background(), "ip", site)
			if err != nil || len(addresses) != 1 {
				t.Errorf("%v, %v", addresses, err)
			}
		})
	}

	for len(server.questions()) == 0 {
		time.Sleep(time.Millisecond)
	}

	// One who gives up doesn't end it for the others.
	gone, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := lookups.LookupNetIP(gone, "ip", site)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("the one who gave up: %v", err)
	}

	time.Sleep(20 * time.Millisecond)
	close(release)
	asking.Wait()

	if asked := server.questions(); len(asked) > 2 {
		t.Errorf("the name server heard %q", asked)
	}
}

// At most 256 names wait for the name servers at once.
func TestTooManyNamesWait(t *testing.T) {
	t.Parallel()

	var none found

	lookups := newLookups(t)

	for i := range maxFlights {
		lookups.flights[fmt.Sprintf("n%d.test", i)] = &flight{done: nil, found: none, err: nil}
	}

	_, err := lookups.LookupNetIP(t.Context(), "ip", site)
	if !errors.Is(err, errBusy) {
		t.Errorf("got %v", err)
	}
}

// compressionLoop is an answer whose record's name points at itself.
func compressionLoop(question *dns.Msg) []byte {
	made := message(question, dns.RcodeSuccess)
	if made == nil {
		return nil
	}

	made[7] = 1                 // one answer
	at := byte(len(made) % 256) // A question is short.

	return append(made, 0xc0, at, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 93, 184, 216, 34)
}

// truncated says to ask over TCP.
func askOverTCP(question *dns.Msg) []byte {
	made := message(question, dns.RcodeSuccess)
	if made != nil {
		made[2] |= 0x02
	}

	return made
}

// tooMuch are name servers that send more than the proxy takes.
func tooMuch() map[string]func(*dns.Msg, string, uint16, bool) []byte {
	many := func(name string, count int) []dns.RR {
		records := make([]dns.RR, 0, count)
		for range count {
			records = append(records, record(name, 300, public4())...)
		}

		return records
	}

	return map[string]func(*dns.Msg, string, uint16, bool) []byte{
		"a datagram over its size": func(question *dns.Msg, name string, _ uint16, _ bool) []byte {
			return message(question, dns.RcodeSuccess, many(name, 90)...)
		},
		"a message over TCP over its size": func(question *dns.Msg, _ string, _ uint16, tcp bool) []byte {
			if !tcp {
				return askOverTCP(question)
			}

			return append(message(question, dns.RcodeSuccess), make([]byte, maxMessage)...)
		},
		"too many records": func(question *dns.Msg, name string, _ uint16, tcp bool) []byte {
			if !tcp {
				return askOverTCP(question)
			}

			return message(question, dns.RcodeSuccess, many(name, maxRecords+1)...)
		},
	}
}

// loops are name servers whose names lead back, or don't end.
func loops() map[string]func(*dns.Msg, string, uint16, bool) []byte {
	return map[string]func(*dns.Msg, string, uint16, bool) []byte{
		"a loop of aliases": func(question *dns.Msg, name string, _ uint16, _ bool) []byte {
			return message(question, dns.RcodeSuccess,
				alias(name, "other.test", 60), alias("other.test", name, 60))
		},
		"an alias of itself": func(question *dns.Msg, name string, _ uint16, _ bool) []byte {
			return message(question, dns.RcodeSuccess, alias(name, name, 60))
		},
		"a chain of aliases that doesn't end": func(question *dns.Msg, name string, _ uint16, _ bool) []byte {
			records := make([]dns.RR, 0, maxAliases+2)
			records = append(records, alias(name, "a0.test", 60))

			for i := range maxAliases + 1 {
				records = append(
					records,
					alias(fmt.Sprintf("a%d.test", i), fmt.Sprintf("a%d.test", i+1), 60),
				)
			}

			return message(question, dns.RcodeSuccess, records...)
		},
		"a loop of compressed names": func(question *dns.Msg, _ string, _ uint16, _ bool) []byte {
			return compressionLoop(question)
		},
	}
}

// broken are name servers whose messages aren't what they have to be.
func broken() map[string]func(*dns.Msg, string, uint16, bool) []byte {
	return map[string]func(*dns.Msg, string, uint16, bool) []byte{
		"a record that's cut off": func(question *dns.Msg, name string, _ uint16, _ bool) []byte {
			made := message(question, dns.RcodeSuccess, record(name, 300, public4())...)

			return made[:len(made)-2]
		},
		"a record without its data": func(question *dns.Msg, name string, _ uint16, _ bool) []byte {
			made := message(question, dns.RcodeSuccess, record(name, 300, public4())...)
			made[len(made)-5] = 0 // the data's length

			return made[:len(made)-4]
		},
		"the answer to another question": func(question *dns.Msg, _ string, _ uint16, _ bool) []byte {
			other := dns.NewMsg("other.test.", typeA)
			other.ID = question.ID

			return message(other, dns.RcodeSuccess, record("other.test", 300, public4())...)
		},
		"a question instead of an answer": func(question *dns.Msg, _ string, _ uint16, _ bool) []byte {
			made := message(question, dns.RcodeSuccess)
			made[2] &^= 0x80

			return made
		},
		"a short message over TCP": func(question *dns.Msg, _ string, _ uint16, tcp bool) []byte {
			if !tcp {
				return askOverTCP(question)
			}

			return []byte{1, 2, 3}
		},
		"only another ID": func(question *dns.Msg, name string, _ uint16, _ bool) []byte {
			made := message(question, dns.RcodeSuccess, record(name, 300, public4())...)
			made[0] ^= 0xff

			return made
		},
	}
}

// Attack 15 of the confused deputy: a name server that sends too much, a loop of names, or a broken message. The
// guest gets SERVFAIL each time.
func TestHostileNameServer(t *testing.T) {
	t.Parallel()

	zones := tooMuch()
	maps.Copy(zones, loops())
	maps.Copy(zones, broken())

	for name, zone := range zones {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := startServer(t)
			server.set(zone)

			lookups := newLookups(t, server.address)
			lookups.limit = time.Second

			rcode, got := said(t.Context(), t, lookups, site+".", typeA)
			if rcode != dns.RcodeServerFailure || len(got) != 0 {
				t.Errorf("%d %v", rcode, got)
			}
		})
	}
}

// Aliases lead to the addresses, also over TCP, with the shortest time to live of the chain.
func TestAliasesOverTCP(t *testing.T) {
	t.Parallel()

	server := startServer(t)
	server.set(func(question *dns.Msg, name string, kind uint16, tcp bool) []byte {
		if !tcp {
			made := message(question, dns.RcodeSuccess)
			made[2] |= 0x02

			return made
		}

		if kind != typeA {
			return message(question, dns.RcodeSuccess, alias(name, "cdn.test", 40))
		}

		records := []dns.RR{alias(name, "CDN.test", 40)}
		records = append(records, record("cdn.test", 300, public4())...)

		return message(question, dns.RcodeSuccess,
			append(records, record("unrelated.test", 300, other4())...)...)
	})
	lookups := newLookups(t, server.address)

	addresses, err := lookups.LookupNetIP(t.Context(), "ip", site)
	if err != nil || !slices.Equal(addresses, []netip.Addr{public4()}) {
		t.Fatalf("%v, %v", addresses, err)
	}

	kept := lookups.names[site]
	if kept == nil {
		t.Fatal("the name isn't kept")

		return
	}

	left := time.Until(kept.expires)
	if left > 40*time.Second || left < 30*time.Second {
		t.Errorf("kept for %s", left)
	}
}

// Only so many lines of the log are about names, which the guest chooses.
func TestLogLines(t *testing.T) {
	t.Parallel()

	var (
		guard sync.Mutex
		lines strings.Builder
	)

	lookups := New(Config{
		Servers: nil, Check: check,
		Log: slog.New(slog.NewTextHandler(writer(func(data []byte) (int, error) {
			guard.Lock()
			defer guard.Unlock()

			return lines.Write(data)
		}), nil)),
	})

	for i := range maxLines + 20 {
		said(t.Context(), t, lookups, fmt.Sprintf("n%d.test.", i), typeA)
	}

	if count := strings.Count(lines.String(), "\n"); count != maxLines {
		t.Errorf("got %d lines", count)
	}
}

type writer func([]byte) (int, error)

func (w writer) Write(data []byte) (int, error) { return w(data) }

// Queries that get an answer of a header, or none.
func TestOddQueries(t *testing.T) {
	t.Parallel()

	lookups := newLookups(t)
	good := query(t, site+".", typeA)
	changed := func(at int, value byte) []byte {
		made := slices.Clone(good)
		made[at] = value

		return made
	}

	for name, test := range map[string]struct {
		query []byte
		rcode int // -1 for no answer
	}{
		"short":             {good[:headerSize-1], -1},
		"long":              {make([]byte, maxQuery+1), -1},
		"a response":        {changed(2, 0x80), -1},
		"another opcode":    {changed(2, 0x20), int(dns.RcodeNotImplemented)},
		"no question":       {changed(5, 0), int(dns.RcodeFormatError)},
		"two questions":     {append(changed(5, 2), good[headerSize:]...), int(dns.RcodeFormatError)},
		"another class":     {changed(len(good)-1, 3), int(dns.RcodeFormatError)},
		"a broken question": {good[:len(good)-3], int(dns.RcodeFormatError)},
	} {
		got := lookups.Answer(t.Context(), test.query)

		switch {
		case test.rcode < 0 && got != nil:
			t.Errorf("%s: got %x", name, got)
		case test.rcode >= 0 && (len(got) < headerSize || int(got[3]&0x0f) != test.rcode || got[0] != good[0] ||
			got[1] != good[1] || got[2]&0x80 == 0):
			t.Errorf("%s: got %x, want the code %d", name, got, test.rcode)
		}
	}
}

// stream is the guest's lookups, as a test feeds them.
type stream struct {
	queries chan []byte
	answers chan []byte
}

func (s stream) Next() ([]byte, error) {
	next, open := <-s.queries
	if !open {
		return nil, io.EOF
	}

	return next, nil
}

func (s stream) Answer(answer []byte) error {
	s.answers <- answer

	return nil
}

// Serve answers each query as it can, refuses those over the 256 that it answers at once, and returns once each
// answer is out.
func TestServe(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var none found

		lookups := newLookups(t)
		// Every answer waits for this name, which never arrives.
		waiting := &flight{done: make(chan struct{}), found: none, err: errServers}
		lookups.flights[site] = waiting

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		guest := stream{queries: make(chan []byte), answers: make(chan []byte, maxAnswering+8)}
		served := make(chan error, 1)

		go func() { served <- lookups.Serve(ctx, guest) }()

		for range maxAnswering {
			guest.queries <- query(t, site+".", typeA)
		}

		guest.queries <- query(t, site+".", typeA)

		guest.queries <- []byte{1} // Too short for an answer.

		guest.queries <- make([]byte, maxQuery+1) // Over the query size limit.

		response := query(t, site+".", typeA)
		response[2] |= responseBit

		guest.queries <- response // Response bit set.

		synctest.Wait()

		if len(guest.answers) != 1 {
			t.Fatalf("%d answers while all wait", len(guest.answers))
		}

		if over := <-guest.answers; uint16(over[3]&0x0f) != dns.RcodeServerFailure {
			t.Errorf("the query over the limit got %x", over)
		}

		close(waiting.done)
		synctest.Wait()

		if len(guest.answers) != maxAnswering {
			t.Errorf("%d answers", len(guest.answers))
		}

		close(guest.queries)

		err := <-served
		if !errors.Is(err, io.EOF) {
			t.Errorf("Serve returned %v", err)
		}
	})
}

// Serve returns without an error once ctx has ended, which also ends its stream.
func TestServeEnds(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	queries := make(chan []byte)
	close(queries)

	err := newLookups(t).Serve(ctx, stream{queries: queries, answers: nil})
	if err != nil {
		t.Errorf("got %v", err)
	}
}

// FuzzQuery gives the reader of the guest's queries any bytes. It answers with a whole message or not at all, and
// never with an address that it made up for nothing.
func FuzzQuery(f *testing.F) {
	f.Add(query(f, site+".", typeA))
	f.Add(query(f, "printer.local.", typeAAAA))
	f.Add([]byte{0, 1, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0xc0, 0x0c, 0, 1, 0, 1})
	f.Add([]byte{0, 1, 1, 0, 0xff, 0xff, 0, 0, 0, 0, 0, 0})

	lookups := newLookups(f) // Without a name server, so that nothing leaves the test.

	f.Fuzz(func(t *testing.T, data []byte) {
		got := lookups.Answer(t.Context(), data)
		if got == nil {
			return
		}

		if len(got) < headerSize || got[0] != data[0] || got[1] != data[1] || got[2]&0x80 == 0 {
			t.Fatalf("got %x for %x", got, data)
		}

		reply := new(dns.Msg)

		reply.Data = append(make([]byte, dns.MsgPrefixSize), got...)

		if reply.Unpack() == nil && len(reply.Answer) != 0 {
			t.Fatalf("got addresses %v for %x", reply.Answer, data)
		}
	})
}

// FuzzAnswer gives the reader of a name server's answers any bytes. It reads them or refuses them, within its limits.
func FuzzAnswer(f *testing.F) {
	asked := dns.NewMsg(site+".", typeA)
	asked.ID = 7

	err := asked.Pack()
	if err != nil {
		f.Fatal(err)
	}

	sent := asked.Data[dns.MsgPrefixSize:]

	f.Add(message(asked, dns.RcodeSuccess, record(site, 300, public4())...))
	f.Add(message(asked, dns.RcodeSuccess, alias(site, "a.test", 1), alias("a.test", site, 1)))
	f.Add(message(asked, dns.RcodeNameError))
	f.Add(compressionLoop(asked))

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) < headerSize || len(data) > maxMessage {
			return // The transports take no other.
		}

		got, err := read(data, sent, site, typeA)
		if err != nil && (len(got.all) != 0 || len(got.addresses) != 0) {
			t.Fatalf("an error with addresses: %v", got)
		}

		if len(got.all) > maxRecords || len(got.addresses) > len(got.all) {
			t.Fatalf("got %v", got)
		}
	})
}
