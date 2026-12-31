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
	// GuestsDescriptor is the socket that the guest's connections come over, one at a time.
	GuestsDescriptor = 3
	// ControlDescriptor is the socket to the supervisor.
	ControlDescriptor = 4
)

// Inherit opens what gives the guest's connections and the supervisor's socket, which the proxy got on its first two
// descriptors after standard error. The handover says nothing about them here.
func Inherit([]byte) (net.Listener, net.Conn, error) {
	from, err := sockets.Inherited(GuestsDescriptor, "guests")
	if err != nil {
		return nil, nil, fmt.Errorf("the guest's connections: %w", err)
	}

	guests, err := sockets.Passed(from)
	if err != nil {
		return nil, nil, errors.Join(err, from.Close())
	}

	control, err := sockets.Inherited(ControlDescriptor, "supervisor")
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("the supervisor's socket: %w", err), guests.Close())
	}

	return guests, control, nil
}
