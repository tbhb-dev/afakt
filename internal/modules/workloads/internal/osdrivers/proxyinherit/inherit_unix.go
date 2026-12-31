// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package proxyinherit

import (
	"errors"
	"fmt"
	"net"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// The descriptors that the proxy inherits, in the order of package proxyproc.
const (
	// guestsDescriptor is the socket that the connections of the guest come over, one at a time.
	guestsDescriptor  = 3
	controlDescriptor = 4
)

// DisableCoreDumps does nothing here: the proxy inherits its supervisor's limit, which allows no core dump.
func DisableCoreDumps() error { return nil }

// Inherit opens the guest's connections and the supervisor's socket, which the proxy got on its first two
// descriptors after standard error. The handover says nothing about them here.
func Inherit([]byte) (net.Listener, net.Conn, error) {
	return open(guestsDescriptor, controlDescriptor)
}

// open takes over the sockets at the two descriptors. If it can't take both, it keeps neither.
func open(guestsAt, controlAt uintptr) (net.Listener, net.Conn, error) {
	from, err := sockets.Inherited(guestsAt, "guests")
	if err != nil {
		return nil, nil, fmt.Errorf("the guest's connections: %w", err)
	}

	guests, err := sockets.Passed(from)
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("the guest's connections: %w", err), from.Close())
	}

	control, err := sockets.Inherited(controlAt, "supervisor")
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("the supervisor's socket: %w", err), guests.Close())
	}

	return guests, control, nil
}
