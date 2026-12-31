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
	guestDescriptor   = 3
	controlDescriptor = 4
)

// DisableCoreDumps does nothing here: the proxy inherits its supervisor's limit, which allows no core dump.
func DisableCoreDumps() error { return nil }

// Inherit opens the guest's connection and the supervisor's socket, which the proxy got on its first two
// descriptors after standard error. The handover says nothing about them here.
func Inherit([]byte) (net.Conn, net.Conn, error) {
	return open(guestDescriptor, controlDescriptor)
}

// open takes over the sockets at the two descriptors. If it can't take both, it keeps neither.
func open(guestAt, controlAt uintptr) (net.Conn, net.Conn, error) {
	guest, err := sockets.Inherited(guestAt, "guest")
	if err != nil {
		return nil, nil, fmt.Errorf("the guest's connection: %w", err)
	}

	control, err := sockets.Inherited(controlAt, "supervisor")
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("the supervisor's socket: %w", err), guest.Close())
	}

	return guest, control, nil
}
