// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package control has both ends of a workload supervisor's private socket. The
// supervisor's end refuses a request that doesn't start with the workload's key.
package control

import (
	"context"
	"crypto/subtle"
	"fmt"
	"io"
	"net"
	"time"
)

const (
	// KeySize is the number of bytes in a workload's key.
	KeySize = 32

	retryDelay = 20 * time.Millisecond
)

// Accept takes connections from listener until ctx ends, and logs failures to
// log. handle gets each connection that presents key, and the opcode after it.
func Accept(ctx context.Context, listener net.Listener, key []byte, log io.Writer,
	handle func(net.Conn, byte),
) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return
			}

			_, _ = fmt.Fprintln(log, "accept control:", err)

			select {
			case <-ctx.Done():
				return
			case <-time.After(retryDelay):
				continue
			}
		}

		go Authenticate(conn, key, handle)
	}
}

// Authenticate checks the key and opcode at the start of conn, calls handle only
// if the key matches, and then closes conn.
func Authenticate(conn net.Conn, key []byte, handle func(net.Conn, byte)) {
	defer func() { _ = conn.Close() }()

	err := conn.SetReadDeadline(time.Now().Add(time.Second))
	if err != nil {
		return
	}

	var request [KeySize + 1]byte

	_, err = io.ReadFull(conn, request[:])
	if err != nil || subtle.ConstantTimeCompare(request[:KeySize], key) != 1 {
		return
	}

	if conn.SetReadDeadline(time.Time{}) == nil {
		handle(conn, request[KeySize])
	}
}
