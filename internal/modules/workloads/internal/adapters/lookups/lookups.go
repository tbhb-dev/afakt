// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package lookups

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/platform/egress"
)

const (
	// timeLimit is the most time that a query waits for the name servers, so that its program has SERVFAIL within
	// 4 seconds.
	timeLimit = 3500 * time.Millisecond
	// maxNames is the most different names with addresses in one boot.
	maxNames = 16384
	// firstNumber is the host number of the first name's virtual addresses. The guest's own names have those below.
	firstNumber = 256
	// maxFlights is the most names that wait for a name server at once.
	maxFlights = 256
	// The real addresses of a name are used for as long as the answer's time to live, between these.
	minKept = 30 * time.Second
	maxKept = time.Hour
	// maxLines is the most lines about refused names and silent name servers in the log of one boot.
	maxLines = 100
	// maxServers is the most name servers that are asked.
	maxServers = 8
)

var (
	errNoName  = errors.New("the name doesn't exist")
	errServers = errors.New("no name server answered")
	errFull    = errors.New("too many different names were looked up")
	errBusy    = errors.New("too many names wait for a name server")
)

// Labels of 1 to 63 characters, as hosts have them.
var namePattern = regexp.MustCompile(`^[a-z0-9_-]{1,63}(\.[a-z0-9_-]{1,63})*$`)

// Config is what a [Lookups] needs.
type Config struct {
	// Servers are the host's name servers. Without one, every name gets SERVFAIL.
	Servers []netip.AddrPort
	// Check returns nil for an address that the workload may connect to, with the rules of a connection.
	Check func(netip.Addr) error
	Log   *slog.Logger
}

// Lookups has the names of one boot of one workload. It's safe for concurrent use.
type Lookups struct {
	check func(netip.Addr) error
	log   *slog.Logger
	// Tests shorten these.
	limit    time.Duration
	maxNames int
	now      func() time.Time

	mu      sync.Mutex // guards everything below
	servers []netip.AddrPort
	names   map[string]*entry
	ordered []string // the names with virtual addresses, by their number from firstNumber on
	flights map[string]*flight
	lines   int
}

// entry is a name with virtual addresses, which it keeps until the boot ends.
type entry struct {
	number    uint16
	addresses []netip.Addr // the real ones, checked, or none after a refusal
	expires   time.Time    // of addresses
}

// found is what a lookup found: the real addresses, if the name has any, and the number of its virtual ones.
type found struct {
	number    uint16
	addresses []netip.Addr  // the real ones
	left      time.Duration // for which addresses are good
}

// flight is one name that waits for the name servers, however many ask for it.
type flight struct {
	done  chan struct{}
	found found
	err   error
}

// New returns a Lookups.
func New(config Config) *Lookups {
	lookups := &Lookups{
		check: config.Check, log: config.Log,
		limit: timeLimit, maxNames: maxNames, now: time.Now,
		mu: sync.Mutex{}, servers: nil, lines: 0,
		names: map[string]*entry{}, ordered: nil, flights: map[string]*flight{},
	}
	lookups.SetServers(config.Servers)

	return lookups
}

// SetServers replaces the name servers.
func (l *Lookups) SetServers(servers []netip.AddrPort) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.servers = slices.Clone(servers[:min(len(servers), maxServers)])
}

// Name returns the name that has this virtual address.
func (l *Lookups) Name(address netip.Addr) (string, bool) {
	number, ok := numberOf(address.Unmap())
	if !ok || number < firstNumber {
		return "", false
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	index := int(number) - firstNumber
	if index >= len(l.ordered) {
		return "", false
	}

	return l.ordered[index], true
}

// LookupNetIP returns the real addresses of a name, for a connection: the ones that the proxy keeps, or new ones,
// checked, if it has none that are still good. A guest can connect by a name that it never looked up.
func (l *Lookups) LookupNetIP(ctx context.Context, _, host string) ([]netip.Addr, error) {
	name := normalize(host)
	if !askable(name) {
		return nil, fmt.Errorf("%q: %w", name, errNoName)
	}

	got, err := l.lookup(ctx, name)
	if err != nil {
		return nil, err
	}

	if len(got.addresses) == 0 {
		return nil, fmt.Errorf("%q has no address: %w", name, errNoName)
	}

	return got.addresses, nil
}

// lookup finds a normalized name among the kept ones, or asks the name servers.
func (l *Lookups) lookup(ctx context.Context, name string) (found, error) {
	var none found

	l.mu.Lock()

	now := l.now()
	if known := l.names[name]; known != nil && now.Before(known.expires) {
		defer l.mu.Unlock()

		return found{
			number:    known.number,
			addresses: slices.Clone(known.addresses),
			left:      known.expires.Sub(now),
		}, nil
	}

	running := l.flights[name]
	if running != nil {
		l.mu.Unlock()

		return running.wait(ctx)
	}

	if len(l.flights) >= maxFlights {
		l.mu.Unlock()

		return none, errBusy
	}

	running = &flight{done: make(chan struct{}), found: none, err: errServers}
	l.flights[name] = running
	servers := slices.Clone(l.servers)
	l.mu.Unlock()

	defer func() {
		l.mu.Lock()
		delete(l.flights, name)
		l.mu.Unlock()
		close(running.done)
	}()

	// Others wait for it too, so the end of the first caller's ctx doesn't end it.
	within, cancel := context.WithTimeout(context.WithoutCancel(ctx), l.limit)
	defer cancel()

	running.found, running.err = l.resolve(within, servers, name)

	return running.found, running.err
}

// wait waits for the answer to the question of another caller.
func (f *flight) wait(ctx context.Context) (found, error) {
	select {
	case <-f.done:
		return f.found, f.err
	case <-ctx.Done():
		var none found

		return none, fmt.Errorf("wait for the name servers: %w", context.Cause(ctx))
	}
}

// resolve asks the name servers, and keeps what they say if every address may be connected to.
func (l *Lookups) resolve(
	ctx context.Context,
	servers []netip.AddrPort,
	name string,
) (found, error) {
	var none found

	got, err := ask(ctx, servers, name)
	if err != nil {
		if errors.Is(err, errNoName) {
			l.forget(name)
		} else {
			l.line(ctx, "no name server answered for the guest", name, err)
		}

		return none, err
	}

	// One refused address refuses the name, also one that no connection would go to.
	for _, address := range got.all {
		err := l.check(address)
		if err != nil {
			l.forget(name)
			l.line(ctx, "refused a name of the guest", name, err)

			return none, fmt.Errorf("look up %q: %w", name, err)
		}
	}

	if len(got.addresses) == 0 {
		l.forget(name)

		return none, nil
	}

	return l.keep(name, got.addresses, min(max(got.ttl, minKept), maxKept))
}

// keep remembers the real addresses of a name, and gives a new name its virtual ones.
func (l *Lookups) keep(name string, addresses []netip.Addr, kept time.Duration) (found, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	known := l.names[name]
	if known == nil {
		number := firstNumber + len(l.ordered)
		if len(l.ordered) >= l.maxNames || number < 0 || number > math.MaxUint16 {
			var none found

			return none, errFull
		}

		known = &entry{
			number:    uint16(number),
			addresses: nil,
			expires:   time.Time{},
		}
		l.names[name] = known
		l.ordered = append(l.ordered, name)
	}

	known.addresses, known.expires = addresses, l.now().Add(kept)

	return found{number: known.number, addresses: slices.Clone(addresses), left: kept}, nil
}

// forget drops the real addresses of a name. Its virtual ones stay its own.
func (l *Lookups) forget(name string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if known := l.names[name]; known != nil {
		known.addresses, known.expires = nil, time.Time{}
	}
}

// line logs what happened to a name. The guest chooses the names, so there's a last line.
func (l *Lookups) line(ctx context.Context, what, name string, why error) {
	l.mu.Lock()
	l.lines++
	count := l.lines
	l.mu.Unlock()

	if count <= maxLines {
		l.log.LogAttrs(ctx, slog.LevelWarn, what,
			slog.String("name", name), slog.Any("reason", why))
	}
}

func normalize(name string) string {
	return strings.ToLower(strings.TrimSuffix(name, "."))
}

// askable reports whether a name server may hear of a normalized name. Names of afakt and of one computer or its
// link never leave the host.
func askable(name string) bool {
	const maxName = 253

	return len(name) <= maxName && namePattern.MatchString(name) &&
		!inZone(name, egress.Zone) && !inZone(name, "localhost") && !inZone(name, "local")
}

func inZone(name, zone string) bool {
	return name == zone || strings.HasSuffix(name, "."+zone)
}

// virtualAddresses are the two of one number, in blocks that nobody routes, which every connection refuses as real
// addresses.
func virtualAddresses(number uint16) (netip.Addr, netip.Addr) {
	four := [4]byte{100, 127}
	sixteen := [16]byte{0xfd, 0x61, 0x66, 0x61, 0x6b, 0x74}

	binary.BigEndian.PutUint16(four[2:], number)
	binary.BigEndian.PutUint16(sixteen[14:], number)

	return netip.AddrFrom4(four), netip.AddrFrom16(sixteen)
}

// numberOf returns the number of a virtual address.
func numberOf(address netip.Addr) (uint16, bool) {
	var number uint16

	switch {
	case address.Is4():
		four := address.As4()
		number = binary.BigEndian.Uint16(four[2:])
	case address.Is6():
		sixteen := address.As16()
		number = binary.BigEndian.Uint16(sixteen[14:])
	}

	four, sixteen := virtualAddresses(number)

	return number, address == four || address == sixteen
}
