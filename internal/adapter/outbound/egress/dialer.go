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

// ErrInvalidTarget reports a name or a port that no connection can have.
var ErrInvalidTarget = errors.New("invalid egress target")

var errNoAddress = errors.New("the name has no address")

const (
	// The names in internalZone belong to afakt, and are never resolved.
	internalZone = "afakt.internal"
	modelName    = "llm." + internalZone
	modelPort    = 443
	// defaultTimeout is for the resolution and all attempts together.
	defaultTimeout = 10 * time.Second
	// minAttempt is the shortest share of one attempt, while that much is left.
	minAttempt = 2 * time.Second
)

// Conn is a connection for a tunnel. CloseWrite ends what it sends.
type Conn interface {
	net.Conn
	CloseWrite() error
}

// ModelDial connects to the model proxy.
type ModelDial func(ctx context.Context, name string, port uint16) (Conn, error)

// Resolver looks up the addresses of a name, as a *net.Resolver does.
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// Config has the parts of a Dialer. The zero value of each one is safe.
type Config struct {
	// Policy checks each address. nil means NewPolicy(nil).
	Policy *Policy
	// Model connects llm.afakt.internal. Without it, that name is refused.
	Model ModelDial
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
	connect func(context.Context, netip.AddrPort) (Conn, error)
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
// ErrInvalidTarget, wrapped, for a target without a clear form, and ErrDenied
// for one that a workload may not connect to. A name is resolved once, and one
// refused address in the answer refuses the name. The connection is a
// *net.TCPConn, except for the one that Config.Model returns.
//
//nolint:ireturn // Config.Model returns its own type.
func (d *Dialer) Dial(ctx context.Context, name string, port uint16) (Conn, error) {
	host, ok := canonical(name)
	if !ok || port == 0 {
		return nil, fmt.Errorf("%w: %q port %d", ErrInvalidTarget, name, port)
	}

	if host == internalZone || strings.HasSuffix(host, "."+internalZone) {
		return d.internal(ctx, host, port)
	}

	ctx, cancel := context.WithTimeout(ctx, d.config.Timeout)
	defer cancel()

	addrs, err := d.resolve(ctx, host, port)
	if err != nil {
		return nil, err
	}

	return d.connectAny(ctx, addrs, port)
}

// canonical returns name in lower case without one final dot, and reports
// whether it has the form of a name or an IP address without a zone.
func canonical(name string) (string, bool) {
	name = strings.TrimSuffix(strings.ToLower(name), ".")
	bad := strings.ContainsFunc(name, func(r rune) bool { return r == '%' || unicode.IsSpace(r) })

	return name, !bad && !slices.Contains(strings.Split(name, "."), "")
}

//nolint:ireturn // The result of Config.Model.
func (d *Dialer) internal(ctx context.Context, host string, port uint16) (Conn, error) {
	if host != modelName || port != modelPort || d.config.Model == nil {
		return nil, fmt.Errorf("%w: %s port %d is an internal name", ErrDenied, host, port)
	}

	return d.config.Model(ctx, host, port)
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
//
//nolint:ireturn // As Dial.
func (d *Dialer) connectAny(ctx context.Context, addrs []netip.Addr, port uint16) (Conn, error) {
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

//nolint:ireturn // The type of the connect field.
func (d *Dialer) dialTCP(ctx context.Context, addr netip.AddrPort) (Conn, error) {
	//nolint:forbidigo // A workload's own traffic, which has no faults to report.
	dialer := new(net.Dialer)
	dialer.ControlContext = d.control

	conn, err := dialer.DialTCP(ctx, "tcp", netip.AddrPort{}, addr)
	if err != nil {
		return nil, fmt.Errorf("connect to %s: %w", addr, err)
	}

	return conn, nil
}

// control checks the address that a socket is about to connect to.
func (d *Dialer) control(_ context.Context, network, address string, _ syscall.RawConn) error {
	if network != "tcp4" && network != "tcp6" {
		return fmt.Errorf("%w: network %s", ErrDenied, network)
	}

	target, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrDenied, err)
	}

	return d.check(target)
}
