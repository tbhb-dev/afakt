// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package sockets opens network sockets for the guest.
package sockets

import (
	"context"
	"fmt"
	"net"
)

// ListenPair binds address over UDP and TCP. With port 0, both use the port that
// UDP gets.
func ListenPair(ctx context.Context, address string) (net.PacketConn, net.Listener, error) {
	var config net.ListenConfig

	packets, err := config.ListenPacket(ctx, "udp", address)
	if err != nil {
		return nil, nil, fmt.Errorf("listen for DNS over UDP: %w", err)
	}

	listener, err := config.Listen(ctx, "tcp", packets.LocalAddr().String())
	if err != nil {
		_ = packets.Close()

		return nil, nil, fmt.Errorf("listen for DNS over TCP: %w", err)
	}

	return packets, listener, nil
}
