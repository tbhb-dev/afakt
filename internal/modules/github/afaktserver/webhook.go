// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver

import (
	"context"
	"errors"
	"fmt"
	"net"
	"syscall"
	"time"
)

// listenUnanswered listens on address unless something answers there within a second.
// macOS lets a server listen on 127.0.0.1 beside a program that listens on all addresses,
// and then gives the server that program's requests.
func listenUnanswered(ctx context.Context, network, address string) (net.Listener, error) {
	//nolint:forbidigo // Check for a competing listener before binding on macOS.
	dialer := new(net.Dialer)
	dialer.Timeout = time.Second

	conn, err := dialer.DialContext(ctx, network, address)
	if err == nil {
		err = fmt.Errorf("something answers there already: %w", syscall.EADDRINUSE)

		return nil, errors.Join(err, conn.Close())
	}

	return new(net.ListenConfig).Listen(ctx, network, address)
}
