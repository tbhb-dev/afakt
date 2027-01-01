// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package egress

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode"
)

var errNoAddress = errors.New("the name has no address")

const (
	// defaultTimeout is for the resolution and all attempts together.
	defaultTimeout = 10 * time.Second
	// minAttempt is the shortest share of one attempt, while that much is left.
	minAttempt = 2 * time.Second
)

// Resolver looks up the addresses of a name, as a *net.Resolver does.
type Resolver interface {
	LookupNetIP(ctx context.Context, family, host string) ([]netip.Addr, error)
}

// Config has the parts of a Dialer. The zero value of each one is safe.
type Config struct {
	// Policy checks each address. nil means NewPolicy(nil).
	Policy *Policy
	// Resolver resolves the names outside afakt.internal. nil means net.DefaultResolver.
	Resolver Resolver
	// Timeout is for the resolution and all attempts together. Zero means 10 seconds.
	Timeout time.Duration
}

// Dialer connects the tunnels of a workload to the addresses that its policy
// allows.
type Dialer struct {
	config Config
	// check and connect are fields, so that a test of this package can connect
	// to loopback, or stop before a packet leaves the host.
	check   func(netip.AddrPort) error
	connect func(context.Context, netip.AddrPort) (*net.TCPConn, error)
}

// New returns a Dialer.
func New(config Config) *Dialer {
	if config.Policy == nil {
		config.Policy = NewPolicy(nil)
	}

	if config.Resolver == nil {
		config.Resolver = net.DefaultResolver
	}

	config.Timeout = cmp.Or(config.Timeout, defaultTimeout)
	dialer := &Dialer{config: config, check: config.Policy.Check, connect: nil}
	dialer.connect = dialer.dialTCP

	return dialer
}

// Dial connects to a port of a name or an IP address. It returns
// [ErrInvalidTarget], wrapped, for a target without a clear form, and
// [ErrDenied] for one that a workload may not connect to. A name is
// resolved once, and one refused address in the answer refuses the name. The
// connection is a *net.TCPConn.
func (d *Dialer) Dial(ctx context.Context, name string, port uint16) (interface {
	net.Conn
	CloseWrite() error
}, error,
) {
	host, ok := canonical(name)
	if !ok || port == 0 {
		return nil, fmt.Errorf("%w: %q port %d", ErrInvalidTarget, name, port)
	}

	if host == Zone || strings.HasSuffix(host, "."+Zone) {
		return nil, fmt.Errorf("%w: %s port %d is an internal name", ErrDenied, host, port)
	}

	ctx, cancel := context.WithTimeout(ctx, d.config.Timeout)
	defer cancel()

	addrs, err := d.resolve(ctx, host, port)
	if err != nil {
		return nil, err
	}

	conn, err := d.connectAny(ctx, addrs, port)
	if err != nil {
		return nil, err
	}

	return conn, nil
}

// canonical returns name in lower case without one final dot, and reports
// whether it has the form of a name or an IP address without a zone.
func canonical(name string) (string, bool) {
	name = strings.TrimSuffix(strings.ToLower(name), ".")
	bad := strings.ContainsFunc(name, func(r rune) bool { return r == '%' || unicode.IsSpace(r) })

	return name, !bad && !slices.Contains(strings.Split(name, "."), "")
}

// resolve returns the addresses of host, only if the policy allows every one.
func (d *Dialer) resolve(ctx context.Context, host string, port uint16) ([]netip.Addr, error) {
	literal, err := netip.ParseAddr(host)
	addrs := []netip.Addr{literal}

	if err != nil {
		addrs, err = d.config.Resolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return nil, fmt.Errorf("resolve %s: %w", host, err)
		}
	}

	for _, addr := range addrs {
		err := d.check(netip.AddrPortFrom(addr, port))
		if err != nil {
			return nil, fmt.Errorf("connect to %s: %w", host, err)
		}
	}

	return addrs, nil
}

// connectAny tries one address after the other. Each attempt has a share of the
// time that's left, as in net.Dialer, so that an address that never answers
// leaves time for the next one.
func (d *Dialer) connectAny(
	ctx context.Context, addrs []netip.Addr, port uint16,
) (*net.TCPConn, error) {
	deadline, _ := ctx.Deadline()

	failure := errNoAddress // the result for an empty list

	for i, addr := range addrs {
		left := time.Until(deadline)
		share := max(left/time.Duration(len(addrs)-i), min(left, minAttempt))

		attempt, cancel := context.WithTimeout(ctx, share)
		conn, err := d.connect(attempt, netip.AddrPortFrom(addr, port))

		cancel()

		if err == nil {
			return conn, nil
		}

		failure = err
		// An attempt's deadline can fire before the one of ctx, at the same instant.
		if errors.Is(err, ErrDenied) || ctx.Err() != nil || time.Until(deadline) <= 0 {
			break
		}
	}

	return nil, failure
}

func (d *Dialer) dialTCP(ctx context.Context, addr netip.AddrPort) (*net.TCPConn, error) {
	dialer := newDialer()
	dialer.ControlContext = d.control

	conn, err := dialer.DialTCP(ctx, "tcp", netip.AddrPort{}, addr)
	if err != nil {
		return nil, fmt.Errorf("connect to %s: %w", addr, err)
	}

	return conn, nil
}

// newDialer returns the dialer of what a workload's connections need.
//
//nolint:forbidigo // A workload's own traffic, which has no faults to report.
func newDialer() *net.Dialer { return new(net.Dialer) }

// control checks the address that a socket is about to connect to.
func (d *Dialer) control(_ context.Context, family, address string, _ syscall.RawConn) error {
	if family != "tcp4" && family != "tcp6" {
		return fmt.Errorf("%w: network %s", ErrDenied, family)
	}

	target, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrDenied, err)
	}

	return d.check(target)
}
