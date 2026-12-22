// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"crypto/subtle"
	"fmt"
	"io"
	"net"
	"time"
)

const keySize = 32

func acceptControl(ctx context.Context, listener net.Listener, key []byte, log io.Writer,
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

		go authenticate(conn, key, handle)
	}
}

func authenticate(conn net.Conn, key []byte, handle func(net.Conn, byte)) {
	defer func() { _ = conn.Close() }()

	err := conn.SetReadDeadline(time.Now().Add(time.Second))
	if err != nil {
		return
	}

	var request [keySize + 1]byte

	_, err = io.ReadFull(conn, request[:])
	if err != nil || subtle.ConstantTimeCompare(request[:keySize], key) != 1 {
		return
	}

	if conn.SetReadDeadline(time.Time{}) == nil {
		handle(conn, request[keySize])
	}
}
