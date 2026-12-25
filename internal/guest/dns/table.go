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
	"sync"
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

// Table maps names to stable synthetic addresses and back. It is safe for
// concurrent use.
type Table struct {
	mutex     sync.RWMutex
	addresses map[string]Addresses
	names     map[netip.Addr]string
}

// NewTable gives each name its addresses, in the order of the list. It ignores
// case, a final dot and repeats.
func NewTable(names []string) (*Table, error) {
	//nolint:exhaustruct_v5 // The mutex starts unlocked.
	table := &Table{addresses: map[string]Addresses{}, names: map[netip.Addr]string{}}

	for _, given := range names {
		name := normalize(given)
		if !valid(name) {
			return nil, fmt.Errorf("%q: %w", given, ErrName)
		}

		if _, err := table.assign(name); err != nil {
			return nil, err
		}
	}

	return table, nil
}

// Lookup returns or assigns the synthetic addresses of a queryable name.
func (t *Table) Lookup(name string) (Addresses, error) {
	name = normalize(name)
	if !t.queryable(name) {
		return Addresses{}, ErrName
	}

	return t.assign(name)
}

// queryable checks a normalized name without assigning it an address.
func (t *Table) queryable(name string) bool {
	if !valid(name) || inZone(name, "localhost") {
		return false
	}
	if inZone(name, "afakt.internal") {
		_, known := t.Addresses(name)

		return known
	}

	return true
}

func (t *Table) assign(name string) (Addresses, error) {
	t.mutex.Lock()
	defer t.mutex.Unlock()

	if addresses, ok := t.addresses[name]; ok {
		return addresses, nil
	}

	host := len(t.addresses) + 1
	if host > maxNames {
		return Addresses{}, ErrTooMany
	}

	addresses := synthetic(uint16(host))
	t.addresses[name] = addresses
	t.names[addresses.IPv4] = name
	t.names[addresses.IPv6] = name

	return addresses, nil
}

// Addresses returns the addresses of an assigned name.
func (t *Table) Addresses(name string) (Addresses, bool) {
	t.mutex.RLock()
	defer t.mutex.RUnlock()

	addresses, ok := t.addresses[normalize(name)]

	return addresses, ok
}

// Name returns the name that has this address, in lower case and without a final
// dot. An IPv4 address may be in its IPv6-mapped form.
func (t *Table) Name(address netip.Addr) (string, bool) {
	t.mutex.RLock()
	defer t.mutex.RUnlock()

	name, ok := t.names[address.Unmap()]

	return name, ok
}

func normalize(name string) string {
	return strings.ToLower(strings.TrimSuffix(name, "."))
}

func valid(name string) bool {
	return len(name) <= maxNameLen && namePattern.MatchString(name)
}

func inZone(name, zone string) bool {
	return name == zone || strings.HasSuffix(name, "."+zone)
}

func synthetic(host uint16) Addresses {
	four := [4]byte{100, 127}
	sixteen := [16]byte{0xfd, 0x61, 0x66, 0x61, 0x6b, 0x74}

	binary.BigEndian.PutUint16(four[2:], host)
	binary.BigEndian.PutUint16(sixteen[14:], host)

	return Addresses{IPv4: netip.AddrFrom4(four), IPv6: netip.AddrFrom16(sixteen)}
}
