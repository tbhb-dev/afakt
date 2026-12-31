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
	// serversDescriptor is the socket that the sockets connected to the server come over, one at a time.
	serversDescriptor = 5
)

// DisableCoreDumps does nothing here: the proxy inherits its supervisor's limit, which allows no core dump.
func DisableCoreDumps() error { return nil }

// Inherit opens the guest's connections, the supervisor's socket, and the server's connections, which the proxy got on
// its first three descriptors after standard error. The handover says nothing about them here.
func Inherit([]byte) (net.Listener, net.Conn, net.Listener, error) {
	return open(guestsDescriptor, controlDescriptor, serversDescriptor)
}

// open takes over the sockets at the three descriptors. If it can't take all three, it keeps none.
func open(guestsAt, controlAt, serversAt uintptr) (net.Listener, net.Conn, net.Listener, error) {
	guests, err := passed(guestsAt, "guests")
	if err != nil {
		return nil, nil, nil, fmt.Errorf("the guest's connections: %w", err)
	}

	control, err := sockets.Inherited(controlAt, "supervisor")
	if err != nil {
		return nil, nil, nil, errors.Join(
			fmt.Errorf("the supervisor's socket: %w", err), guests.Close(),
		)
	}

	servers, err := passed(serversAt, "servers")
	if err != nil {
		return nil, nil, nil, errors.Join(
			fmt.Errorf("the server's connections: %w", err), guests.Close(), control.Close(),
		)
	}

	return guests, control, servers, nil
}

// passed returns the connections that the supervisor passes on over the socket that it left as descriptor.
func passed(descriptor uintptr, name string) (net.Listener, error) {
	from, err := sockets.Inherited(descriptor, name)
	if err != nil {
		return nil, err
	}

	connections, err := sockets.Passed(from)
	if err != nil {
		return nil, errors.Join(err, from.Close())
	}

	return connections, nil
}
