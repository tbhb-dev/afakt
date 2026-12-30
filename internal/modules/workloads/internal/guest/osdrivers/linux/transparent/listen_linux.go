// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package transparent opens Linux listening sockets that accept connections to any address.
package transparent

import (
	"context"
	"errors"
	"fmt"
	"net"
	"syscall"

	"golang.org/x/sys/unix"
)

// ErrNetwork reports a network other than tcp4 or tcp6.
var ErrNetwork = errors.New("unsupported network for transparent listener")

// Listen opens a transparent TCP listener for network at address.
func Listen(ctx context.Context, network, address string) (net.Listener, error) {
	var level, option int

	switch network {
	case "tcp4":
		level, option = unix.SOL_IP, unix.IP_TRANSPARENT
	case "tcp6":
		level, option = unix.SOL_IPV6, unix.IPV6_TRANSPARENT
	default:
		return nil, fmt.Errorf("%w: %s", ErrNetwork, network)
	}

	var config net.ListenConfig

	config.Control = func(_, _ string, raw syscall.RawConn) error {
		var optionErr error

		err := raw.Control(func(fd uintptr) {
			optionErr = unix.SetsockoptInt(int(fd), level, option, 1)
		})

		err = errors.Join(err, optionErr)
		if err != nil {
			return fmt.Errorf("make the socket transparent: %w", err)
		}

		return nil
	}

	listener, err := config.Listen(ctx, network, address)
	if err != nil {
		return nil, fmt.Errorf("listen for captured connections: %w", err)
	}

	return listener, nil
}
