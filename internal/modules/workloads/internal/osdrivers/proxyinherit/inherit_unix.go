// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package proxyinherit

import (
	"errors"
	"fmt"
	"net"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// Inherit opens the guest's connection and the supervisor's socket, which the proxy got on the descriptors of
// package handover. The handover says nothing about them here.
func Inherit([]byte) (net.Conn, net.Conn, error) {
	guest, err := sockets.Inherited(handover.GuestDescriptor, "guest")
	if err != nil {
		return nil, nil, fmt.Errorf("the guest's connection: %w", err)
	}

	control, err := sockets.Inherited(handover.ControlDescriptor, "supervisor")
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("the supervisor's socket: %w", err), guest.Close())
	}

	return guest, control, nil
}
