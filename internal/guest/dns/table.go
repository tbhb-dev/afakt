// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package dns

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strings"
)

// Names get host numbers in 100.127.0.0/16 and fd61:6661:6b74::/64, from 1. The
// last IPv4 host number is the broadcast address, so no name gets it.
const (
	maxNames   = 0xfffe
	maxNameLen = 253
)

var (
	// ErrName means that a name isn't an exact host name.
	ErrName = errors.New("not an exact DNS name")
	// ErrTooMany means that the ranges have no address for every name.
	ErrTooMany = errors.New("too many DNS names")
)

// Labels of 1 to 63 characters that don't start or end with a hyphen.
var namePattern = regexp.MustCompile(
	`^[a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9_])?(\.[a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9_])?)*$`,
)

// Addresses are the synthetic addresses of one name.
type Addresses struct {
	IPv4, IPv6 netip.Addr
}

// Table maps each allowed name to its synthetic addresses, and each of those
// back to the name. It doesn't change, so any goroutine may read it.
type Table struct {
	addresses map[string]Addresses
	names     map[netip.Addr]string
}

// NewTable gives each name its addresses, in the order of the list. It ignores
// case, a final dot and repeats.
func NewTable(names []string) (*Table, error) {
	table := &Table{addresses: map[string]Addresses{}, names: map[netip.Addr]string{}}

	for _, given := range names {
		name := normalize(given)
		if len(name) > maxNameLen || !namePattern.MatchString(name) {
			return nil, fmt.Errorf("%q: %w", given, ErrName)
		}

		if _, ok := table.addresses[name]; ok {
			continue
		}

		host := len(table.addresses) + 1
		if host > maxNames {
			return nil, fmt.Errorf("more than %d: %w", maxNames, ErrTooMany)
		}

		addresses := synthetic(uint16(host))
		table.addresses[name] = addresses
		table.names[addresses.IPv4] = name
		table.names[addresses.IPv6] = name
	}

	return table, nil
}

// Addresses returns the addresses of a name, if the name is allowed.
func (t *Table) Addresses(name string) (Addresses, bool) {
	addresses, ok := t.addresses[normalize(name)]

	return addresses, ok
}

// Name returns the name that has this address, in lower case and without a final
// dot. An IPv4 address may be in its IPv6-mapped form.
func (t *Table) Name(address netip.Addr) (string, bool) {
	name, ok := t.names[address.Unmap()]

	return name, ok
}

func normalize(name string) string {
	return strings.ToLower(strings.TrimSuffix(name, "."))
}

func synthetic(host uint16) Addresses {
	four := [4]byte{100, 127}
	sixteen := [16]byte{0xfd, 0x61, 0x66, 0x61, 0x6b, 0x74}

	binary.BigEndian.PutUint16(four[2:], host)
	binary.BigEndian.PutUint16(sixteen[14:], host)

	return Addresses{IPv4: netip.AddrFrom4(four), IPv6: netip.AddrFrom16(sixteen)}
}
